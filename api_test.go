// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// nativeMethod adds "static native <name><desc>" to T.
func nativeMethod(name, desc string) func(b *classBuilder) {
	return func(b *classBuilder) { b.method(AccStatic|AccNative, name, desc) }
}

func TestNatives(t *testing.T) {
	callNative := func(b *classBuilder) []byte {
		return bc(Iload0, Invokestatic, w(int(b.methodRef("T", "nat", "(I)I"))), Ireturn)
	}
	// A native that calls back into Java: T.add(arg, 100).
	v, _, err := method{desc: "(I)I", args: ints(5), code: callNative, extra: nativeMethod("nat", "(I)I"),
		setup: func(t *testing.T, vm *VM) {
			err := vm.RegisterNative("T", "nat", "(I)I", func(th *Thread, a []Value) (Value, error) {
				c, err := th.LoadClass("T")
				if err != nil {
					return Value{}, err
				}
				return th.CallStatic(c, "add", "(II)I", a[0], Int(100))
			})
			if err != nil {
				t.Fatal(err)
			}
		}}.run(t)
	if err != nil || v.Int() != 105 {
		t.Errorf("reentrant native: %d %v", v.Int(), err)
	}

	// An unregistered native throws UnsatisfiedLinkError when called.
	_, _, err = method{desc: "(I)I", args: ints(5), code: callNative, extra: nativeMethod("nat", "(I)I")}.run(t)
	wantException(t, err, "java/lang/UnsatisfiedLinkError")

	// An exception from a native can be caught by Java code.
	thrower := func(t *testing.T, vm *VM) {
		if err := vm.RegisterNative("T", "nat", "(I)I", func(th *Thread, a []Value) (Value, error) {
			return Value{}, th.Throw("java/lang/IllegalArgumentException", "from Go")
		}); err != nil {
			t.Fatal(err)
		}
	}
	m := method{desc: "(I)I", args: ints(5), extra: nativeMethod("nat", "(I)I"), setup: thrower,
		code:     func(b *classBuilder) []byte { return append(callNative(b), bc(Pop, Bipush, 3, Ireturn)...) },
		handlers: []handler{{0, 4, 5, "java/lang/IllegalArgumentException"}}}
	if v, _, err := m.run(t); err != nil || v.Int() != 3 {
		t.Errorf("catching a native's exception: %d %v", v.Int(), err)
	}
	m.handlers = nil
	_, _, err = m.run(t)
	wantException(t, err, "java/lang/IllegalArgumentException")
	var ex *Exception
	if errors.As(err, &ex) {
		if ex.Message() != "from Go" {
			t.Errorf("message %q", ex.Message())
		}
		st := ex.StackTrace()
		if len(st) < 2 || st[0].Method != "nat" || !st[0].Native || st[1].Method != "m" {
			t.Errorf("stack trace %v", st)
		}
	}

	// A Go error from a native stops the call: Java handlers do not run.
	errGo := errors.New("go failure")
	m.handlers = []handler{{0, 4, 5, ""}}
	m.setup = func(t *testing.T, vm *VM) {
		if err := vm.RegisterNative("T", "nat", "(I)I", func(*Thread, []Value) (Value, error) { return Value{}, errGo }); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := m.run(t); !errors.Is(err, errGo) {
		t.Errorf("Go error from native: %v", err)
	}

	// Bad registrations are refused.
	vm := newTestVM(t, Options{})
	for _, c := range [][3]string{{"T", "nat", "(I"}, {"a..b", "nat", "()V"}, {"T", "", "()V"}} {
		if err := vm.RegisterNative(c[0], c[1], c[2], func(*Thread, []Value) (Value, error) { return Value{}, nil }); err == nil {
			t.Errorf("RegisterNative%q accepted", c)
		}
	}
	if err := vm.RegisterNative("T", "nat", "()V", nil); err == nil {
		t.Error("nil native accepted")
	}
}

// loop is a method that never returns.
var loop = method{desc: "()V", code: code(Goto, w(0))}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	m := loop
	m.ctx = ctx
	_, _, err := m.run(t)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want deadline exceeded", err)
	}

	// Run stops every thread of the program.
	vm := newTestVM(t, Options{}, os.DirFS("testdata/classes"))
	ctx, cancel = context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- vm.Run(ctx, "run.Threads", nil) }()
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Run: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestLimits(t *testing.T) {
	m := loop
	m.opts.Limits.MaxInstructions = 100000
	if _, _, err := m.run(t); !errors.Is(err, ErrInstructionLimit) {
		t.Errorf("instruction limit: %v", err)
	}

	// Unbounded recursion is a StackOverflowError, which Java code can
	// catch; MaxStackDepth bounds it.
	recurse := func(b *classBuilder) []byte {
		return bc(Invokestatic, w(int(b.methodRef("T", "m", "()V"))), Return)
	}
	for _, depth := range []int{0, 50} {
		m := method{desc: "()V", code: recurse}
		m.opts.Limits.MaxStackDepth = depth
		_, _, err := m.run(t)
		wantException(t, err, "java/lang/StackOverflowError")
	}
	m = method{desc: "()I", code: func(b *classBuilder) []byte {
		return bc(Invokestatic, w(int(b.methodRef("T", "m", "()I"))), Ireturn, Pop, Bipush, 8, Ireturn)
	}, handlers: []handler{{0, 4, 4, "java/lang/StackOverflowError"}}}
	if v, _, err := m.run(t); err != nil || v.Int() != 8 {
		t.Errorf("catching StackOverflowError: %d %v", v.Int(), err)
	}

	// Allocation limits are OutOfMemoryErrors.
	m = method{desc: "()V", code: func(b *classBuilder) []byte { return bc(Ldc, int(b.integer(1<<20)), Newarray, 8, Pop, Return) }}
	m.opts.Limits.MaxArrayLength = 1000
	_, _, err := m.run(t)
	wantException(t, err, "java/lang/OutOfMemoryError")
	m.opts.Limits = Limits{MaxAllocation: 4 << 20}
	m.code = func(b *classBuilder) []byte {
		// Allocate 1 MiB arrays forever.
		return bc(Ldc, int(b.integer(1<<20)), Newarray, 8, Pop, Goto, w(-5))
	}
	_, _, err = m.run(t)
	wantException(t, err, "java/lang/OutOfMemoryError")
}

func TestClose(t *testing.T) {
	vm := newTestVM(t, Options{}, fstest.MapFS{"T.class": {Data: loop.class()}})
	done := make(chan error, 1)
	go func() {
		done <- vm.Do(context.Background(), func(th *Thread) error {
			c, err := th.LoadClass("T")
			if err != nil {
				return err
			}
			_, err = th.CallStatic(c, "m", "()V")
			return err
		})
	}()
	time.Sleep(20 * time.Millisecond)
	if err := vm.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("call into closed VM: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Close did not stop the call")
	}
	if err := vm.Run(context.Background(), "T", nil); !errors.Is(err, ErrClosed) {
		t.Errorf("Run after Close: %v", err)
	}
	if err := vm.Do(context.Background(), func(*Thread) error { return nil }); !errors.Is(err, ErrClosed) {
		t.Errorf("Do after Close: %v", err)
	}
	if err := vm.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

// TestExitAndLeftoverThreads checks that System.exit in a call from Go ends
// only that call, and that Close stops the threads a program left running.
func TestExitAndLeftoverThreads(t *testing.T) {
	vm := newTestVM(t, Options{}, os.DirFS("testdata/classes"))
	ctx := context.Background()
	sys, err := vm.LoadClass(ctx, "java.lang.System")
	if err != nil {
		t.Fatal(err)
	}
	_, err = vm.CallStatic(ctx, sys, "exit", "(I)V", Int(4))
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 4 {
		t.Fatalf("System.exit from Go: %v", err)
	}
	if _, err := vm.CallStatic(ctx, sys, "nanoTime", "()J"); err != nil {
		t.Fatalf("call after System.exit: %v", err)
	}

	// run.Threads leaves a daemon thread waiting forever.
	if err := vm.Run(ctx, "run.Threads", nil); err != nil {
		t.Fatal(err)
	}
	if n := vm.liveThreads.Load(); n != 1 {
		t.Errorf("%d threads left after Run, want the daemon", n)
	}
	if err := vm.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for vm.liveThreads.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d threads left after Close", vm.liveThreads.Load())
		}
		time.Sleep(time.Millisecond)
	}
}

// TestIndependentVMs runs programs in several VMs at once and checks that
// their static state is their own.
func TestIndependentVMs(t *testing.T) {
	class := method{desc: "(I)I", code: func(b *classBuilder) []byte {
		f := b.fieldRef("T", "si", "I")
		return bc(Getstatic, w(int(f)), Iload0, Iadd, Dup, Putstatic, w(int(f)), Ireturn)
	}}.class()
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			vm := newTestVM(t, Options{}, fstest.MapFS{"T.class": {Data: class}})
			c, err := vm.LoadClass(context.Background(), "T")
			if err != nil {
				t.Error(err)
				return
			}
			var sum int32
			for range 100 {
				v, err := vm.CallStatic(context.Background(), c, "m", "(I)I", Int(int32(i+1)))
				if err != nil {
					t.Error(err)
					return
				}
				sum = v.Int()
			}
			if sum != int32(100*(i+1)) {
				t.Errorf("VM %d: static field is %d", i, sum)
			}
		}()
	}
	wg.Wait()
}

func TestGoAPI(t *testing.T) {
	var stdout bytes.Buffer
	vm := newTestVM(t, Options{Stdout: &stdout, Stdin: strings.NewReader("xyz")},
		fstest.MapFS{"T.class": {Data: method{desc: "()I", code: func(b *classBuilder) []byte {
			// Read a byte from System.in and print a string.
			in := b.fieldRef("java/lang/System", "in", "Ljava/io/InputStream;")
			out := b.fieldRef("java/lang/System", "out", "Ljava/io/PrintStream;")
			return bc(Getstatic, w(int(out)), Ldc, int(b.str("printed")),
				Invokevirtual, w(int(b.methodRef("java/io/PrintStream", "println", "(Ljava/lang/String;)V"))),
				Getstatic, w(int(in)), Invokevirtual, w(int(b.methodRef("java/io/InputStream", "read", "()I"))), Ireturn)
		}}.class()}})
	ctx := context.Background()
	c, err := vm.LoadClass(ctx, "T")
	if err != nil {
		t.Fatal(err)
	}
	v, err := vm.CallStatic(ctx, c, "m", "()I")
	if err != nil || v.Int() != 'x' || stdout.String() != "printed\n" {
		t.Errorf("stdio: %d %q %v", v.Int(), stdout.String(), err)
	}

	// Objects, virtual calls and fields from Go.
	sbClass, err := vm.LoadClass(ctx, "java.lang.StringBuilder")
	if err != nil {
		t.Fatal(err)
	}
	sb, err := vm.NewObject(ctx, sbClass, "()V")
	if err != nil {
		t.Fatal(err)
	}
	s, err := vm.NewString(ctx, "héllo ")
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []struct {
		desc string
		v    Value
	}{{"(Ljava/lang/String;)Ljava/lang/StringBuilder;", Ref(s)}, {"(I)Ljava/lang/StringBuilder;", Int(-42)}, {"(C)Ljava/lang/StringBuilder;", Int('!')}} {
		if _, err := vm.CallVirtual(ctx, sb, "append", arg.desc, arg.v); err != nil {
			t.Fatal(err)
		}
	}
	str, err := vm.CallVirtual(ctx, sb, "toString", "()Ljava/lang/String;")
	if err != nil || vm.GoString(str.Ref()) != "héllo -42!" {
		t.Errorf("StringBuilder: %q %v", vm.GoString(str.Ref()), err)
	}
	h, err := vm.CallVirtual(ctx, str.Ref(), "hashCode", "()I")
	if err != nil || h.Int() != javaStringHash("héllo -42!") {
		t.Errorf("hashCode: %d %v", h.Int(), err)
	}
	count := sbClass.DeclaredField("count", "I")
	if count == nil || sb.Get(count).Int() != 10 {
		t.Errorf("count field: %v", count)
	}
	sb.Set(count, Int(5))
	str, err = vm.CallVirtual(ctx, sb, "toString", "()Ljava/lang/String;")
	if err != nil || vm.GoString(str.Ref()) != "héllo" {
		t.Errorf("after Set: %q %v", vm.GoString(str.Ref()), err)
	}
	si := c.DeclaredField("si", "I")
	if err := vm.SetStatic(ctx, si, Int(9)); err != nil {
		t.Fatal(err)
	}
	if v, err := vm.GetStatic(ctx, si); err != nil || v.Int() != 9 {
		t.Errorf("static field: %d %v", v.Int(), err)
	}

	// Errors: a missing method, a null receiver, an exception.
	if _, err := vm.CallVirtual(ctx, sb, "missing", "()V"); err == nil {
		t.Error("missing method called")
	}
	_, err = vm.CallVirtual(ctx, nil, "toString", "()Ljava/lang/String;")
	wantException(t, err, "java/lang/NullPointerException")
	_, err = vm.CallVirtual(ctx, sb, "charAt", "(I)C", Int(99))
	wantException(t, err, "java/lang/StringIndexOutOfBoundsException")
	var ex *Exception
	if errors.As(err, &ex) {
		if ex.Error() != "java.lang.StringIndexOutOfBoundsException: String index out of range: 99" {
			t.Errorf("Error() = %q", ex.Error())
		}
		st := ex.StackTrace()
		if len(st) != 1 || st[0].String() != "java.lang.StringBuilder.charAt(StringBuilder.java:"+lineOf(t, "StringBuilder.java", "throw new StringIndexOutOfBoundsException(index);")+")" {
			t.Errorf("stack trace %v", st)
		}
	}
	if _, err := vm.LoadClass(ctx, "no.Such"); err == nil {
		t.Error("loaded a missing class")
	}
	if err := vm.Run(ctx, "T", nil); err == nil || !strings.Contains(err.Error(), "main") {
		t.Errorf("Run without main: %v", err)
	}
}

// javaStringHash is String.hashCode.
func javaStringHash(s string) int32 {
	var h int32
	for _, c := range stringToUTF16(s) {
		h = 31*h + int32(c)
	}
	return h
}

// lineOf returns the line of the first occurrence of text in a source file
// of the test class library.
func lineOf(t *testing.T, file, text string) string {
	b, err := os.ReadFile("testdata/rt/java/lang/" + file)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(b), "\n") {
		if strings.Contains(line, text) {
			return strconv.Itoa(i + 1)
		}
	}
	t.Fatalf("%q not in %s", text, file)
	return ""
}
