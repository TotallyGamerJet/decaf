// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

// recursive returns a class T with a method r(I)I that calls itself n
// times and then takes the length of a null array.
func recursive() []byte {
	b := newClass("T", "java/lang/Object")
	b.major = 49
	r := int(b.methodRef("T", "r", "(I)I"))
	code := bc(Iload0, Ifne, w(6), AconstNull, Arraylength, Ireturn,
		Iload0, Iconst1, Isub, Invokestatic, w(r), Ireturn)
	b.method(AccPublic|AccStatic, "r", "(I)I", b.code(2, 1, code, nil))
	return b.bytes()
}

// npeWithInitializer returns a NullPointerException whose class has a
// static initializer, as those of real class libraries may.
func npeWithInitializer() []byte {
	b := newClass("java/lang/NullPointerException", "java/lang/RuntimeException")
	b.major = 49
	b.field(AccStatic, "made", "I")
	b.method(AccStatic, "<clinit>", "()V", b.code(1, 0, bc(Iconst1, Putstatic, w(int(b.fieldRef("java/lang/NullPointerException", "made", "I"))), Return), nil))
	b.method(AccPublic, "<init>", "()V", b.code(1, 1, bc(Aload0,
		Invokespecial, w(int(b.methodRef("java/lang/RuntimeException", "<init>", "()V"))), Return), nil))
	b.method(AccPublic, "<init>", "(Ljava/lang/String;)V", b.code(2, 2, bc(Aload0, Aload1,
		Invokespecial, w(int(b.methodRef("java/lang/RuntimeException", "<init>", "(Ljava/lang/String;)V"))), Return), nil))
	return b.bytes()
}

// TestExceptionAtStackLimit makes the VM throw its first
// NullPointerException at every depth up to and past the stack limit: the
// exception class must initialize and the exception be made (or a
// StackOverflowError thrown), never a Go error, and the class must stay
// usable afterwards.
func TestExceptionAtStackLimit(t *testing.T) {
	ctx := context.Background()
	const limit = 24
	for n := limit - 8; n <= limit+1; n++ {
		vm, err := NewVM(Options{
			BootClassPath: []fs.FS{
				fstest.MapFS{"java/lang/NullPointerException.class": {Data: npeWithInitializer()}},
				os.DirFS("testdata/classes-rt"),
			},
			ClassPath: []fs.FS{fstest.MapFS{"T.class": {Data: recursive()}}},
			Limits:    Limits{MaxStackDepth: limit},
		})
		if err != nil {
			t.Fatal(err)
		}
		c, err := vm.LoadClass(ctx, "T")
		if err != nil {
			t.Fatal(err)
		}
		_, err = vm.CallStatic(ctx, c, "r", "(I)I", Int(int32(n)))
		var ex *Exception
		if !errors.As(err, &ex) {
			t.Fatalf("depth %d: got %v (%T), want a Java exception", n, err, err)
		}
		if name := ex.ClassName(); name != "java/lang/NullPointerException" && name != "java/lang/StackOverflowError" {
			t.Fatalf("depth %d: got %v", n, ex)
		}
		_, err = vm.CallStatic(ctx, c, "r", "(I)I", Int(0))
		wantException(t, err, "java/lang/NullPointerException")
		if err := vm.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestExceptionAfterOutOfMemory exhausts the allocation limit and then
// throws: exceptions the VM makes have room past the limit, while
// allocations by Java code keep failing with OutOfMemoryError.
func TestExceptionAfterOutOfMemory(t *testing.T) {
	// 0: sipush 1000; 3: newarray int; 5: pop; 6: goto 0, until an
	// OutOfMemoryError reaches the handler at 9, which pops it and does
	// what then is.
	fill := func(then ...any) func(*classBuilder) []byte {
		return func(*classBuilder) []byte {
			return bc(append([]any{Sipush, w(1000), Newarray, 10, Pop, Goto, w(-6), Pop}, then...)...)
		}
	}
	handlers := []handler{{0, 9, 9, "java/lang/OutOfMemoryError"}}
	opts := Options{Limits: Limits{MaxAllocation: 1 << 20}}
	cases := []struct {
		name string
		code func(*classBuilder) []byte
		want string
	}{
		{"VM exception", fill(AconstNull, Arraylength, Ireturn), "java/lang/NullPointerException"},
		{"VM exception with message", fill(Iconst1, Iconst0, Idiv, Ireturn), "java/lang/ArithmeticException"},
		{"Java allocation", func(b *classBuilder) []byte {
			return fill(New, w(int(b.class("java/lang/RuntimeException"))), Dup,
				Invokespecial, w(int(b.methodRef("java/lang/RuntimeException", "<init>", "()V"))), Athrow)(b)
		}, "java/lang/OutOfMemoryError"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := method{major: 49, desc: "()I", stack: 2, code: tc.code, handlers: handlers, opts: opts}.run(t)
			wantException(t, err, tc.want)
		})
	}
}
