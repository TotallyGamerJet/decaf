// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"time"
)

// The VM's own natives: those of the core classes that need the VM's
// internals, under the names the Java 6 era class libraries (OpenJDK 6 and
// the Java ME libraries that follow it) give them. They are registered with
// RegisterNative like any other, so an embedder can replace them.

// An ExitError reports that Java code ended the program with System.exit
// or Runtime.halt. Run returns it for a non-zero status.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("decaf: exit status %d", e.Code) }

func (vm *VM) registerBuiltins() {
	reg := func(class, name, desc string, fn NativeFunc) {
		if err := vm.RegisterNative(class, name, desc, fn); err != nil {
			panic(err) // the names below are constants
		}
	}
	nothing := func(*Thread, []Value) (Value, error) { return Value{}, nil }

	// java.lang.Object
	reg("java/lang/Object", "registerNatives", "()V", nothing)
	reg("java/lang/Object", "getClass", "()Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		m, err := t.vm.mirror(t, a[0].r.class)
		return Ref(m), err
	})
	reg("java/lang/Object", "hashCode", "()I", func(t *Thread, a []Value) (Value, error) {
		return Int(a[0].r.identityHash(t.vm)), nil
	})
	reg("java/lang/Object", "clone", "()Ljava/lang/Object;", objectClone)
	reg("java/lang/Object", "notify", "()V", func(t *Thread, a []Value) (Value, error) {
		return Value{}, t.notify(a[0].r, false)
	})
	reg("java/lang/Object", "notifyAll", "()V", func(t *Thread, a []Value) (Value, error) {
		return Value{}, t.notify(a[0].r, true)
	})
	reg("java/lang/Object", "wait", "(J)V", func(t *Thread, a []Value) (Value, error) {
		ms := a[1].n
		if ms < 0 {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "timeout value is negative")
		}
		return Value{}, t.wait(a[0].r, time.Duration(min(ms, math.MaxInt64/int64(time.Millisecond)))*time.Millisecond)
	})

	// java.lang.System
	reg("java/lang/System", "registerNatives", "()V", nothing)
	reg("java/lang/System", "arraycopy", "(Ljava/lang/Object;ILjava/lang/Object;II)V", arraycopy)
	reg("java/lang/System", "identityHashCode", "(Ljava/lang/Object;)I", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil {
			return Int(0), nil
		}
		return Int(a[0].r.identityHash(t.vm)), nil
	})
	reg("java/lang/System", "currentTimeMillis", "()J", func(t *Thread, a []Value) (Value, error) {
		return Long(time.Now().UnixMilli()), nil
	})
	reg("java/lang/System", "nanoTime", "()J", func(t *Thread, a []Value) (Value, error) {
		return Long(int64(time.Since(t.vm.start))), nil
	})

	// java.lang.Class
	reg("java/lang/Class", "registerNatives", "()V", nothing)
	getName := func(t *Thread, a []Value) (Value, error) {
		s, err := t.NewString(t.vm.classOfMirror(a[0].r).JavaName())
		return Ref(s), err
	}
	reg("java/lang/Class", "getName", "()Ljava/lang/String;", getName)
	reg("java/lang/Class", "getName0", "()Ljava/lang/String;", getName)
	reg("java/lang/Class", "isInstance", "(Ljava/lang/Object;)Z", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		return Bool(a[1].r != nil && a[1].r.class.assignableTo(c)), nil
	})
	reg("java/lang/Class", "isAssignableFrom", "(Ljava/lang/Class;)Z", func(t *Thread, a []Value) (Value, error) {
		if a[1].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		return Bool(t.vm.classOfMirror(a[1].r).assignableTo(t.vm.classOfMirror(a[0].r))), nil
	})
	reg("java/lang/Class", "isInterface", "()Z", func(t *Thread, a []Value) (Value, error) {
		return Bool(t.vm.classOfMirror(a[0].r).IsInterface()), nil
	})
	reg("java/lang/Class", "isArray", "()Z", func(t *Thread, a []Value) (Value, error) {
		return Bool(t.vm.classOfMirror(a[0].r).IsArray()), nil
	})
	reg("java/lang/Class", "isPrimitive", "()Z", func(t *Thread, a []Value) (Value, error) {
		return Bool(t.vm.classOfMirror(a[0].r).IsPrimitive()), nil
	})
	reg("java/lang/Class", "getSuperclass", "()Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		if c.super == nil || c.IsInterface() {
			return Null, nil
		}
		m, err := t.vm.mirror(t, c.super)
		return Ref(m), err
	})
	reg("java/lang/Class", "getComponentType", "()Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		if c.elem == nil {
			return Null, nil
		}
		m, err := t.vm.mirror(t, c.elem)
		return Ref(m), err
	})
	reg("java/lang/Class", "getModifiers", "()I", func(t *Thread, a []Value) (Value, error) {
		return Int(int32(t.vm.classOfMirror(a[0].r).modifiers())), nil
	})
	reg("java/lang/Class", "getPrimitiveClass", "(Ljava/lang/String;)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		kinds := map[string]byte{"boolean": 'Z', "byte": 'B', "char": 'C', "short": 'S', "int": 'I',
			"long": 'J', "float": 'F', "double": 'D', "void": 'V'}
		k, ok := kinds[t.vm.GoString(a[0].r)]
		if !ok {
			return Null, nil
		}
		m, err := t.vm.mirror(t, t.vm.primitive(k))
		return Ref(m), err
	})
	reg("java/lang/Class", "desiredAssertionStatus0", "(Ljava/lang/Class;)Z", func(t *Thread, a []Value) (Value, error) {
		return Bool(false), nil
	})
	reg("java/lang/Class", "forName0", "(Ljava/lang/String;ZLjava/lang/ClassLoader;)Ljava/lang/Class;", classForName)
	reg("java/lang/Class", "getClassLoader0", "()Ljava/lang/ClassLoader;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		for c.elem != nil {
			c = c.elem
		}
		o, err := t.vm.loaderObject(t, c.loader)
		return Ref(o), err
	})

	// java.lang.Throwable
	fill := func(t *Thread, a []Value) (Value, error) {
		ex := a[0].r
		ex.data = &stackTrace{frames: t.captureStack(ex)}
		return Ref(ex), nil
	}
	reg("java/lang/Throwable", "fillInStackTrace", "()Ljava/lang/Throwable;", fill)
	reg("java/lang/Throwable", "fillInStackTrace", "(I)Ljava/lang/Throwable;", fill)
	reg("java/lang/Throwable", "getStackTraceDepth", "()I", func(t *Thread, a []Value) (Value, error) {
		return Int(int32(len((&Exception{Object: a[0].r}).StackTrace()))), nil
	})
	reg("java/lang/Throwable", "getStackTraceElement", "(I)Ljava/lang/StackTraceElement;", stackTraceElement)

	// java.lang.String, Float, Double
	reg("java/lang/String", "intern", "()Ljava/lang/String;", func(t *Thread, a []Value) (Value, error) {
		o, err := t.vm.intern(t, t.vm.GoString(a[0].r))
		return Ref(o), err
	})
	reg("java/lang/Float", "floatToRawIntBits", "(F)I", func(t *Thread, a []Value) (Value, error) {
		return Int(int32(a[0].n)), nil
	})
	reg("java/lang/Float", "intBitsToFloat", "(I)F", func(t *Thread, a []Value) (Value, error) {
		return Value{n: int64(uint32(a[0].n))}, nil
	})
	reg("java/lang/Double", "doubleToRawLongBits", "(D)J", func(t *Thread, a []Value) (Value, error) {
		return Long(a[0].n), nil
	})
	reg("java/lang/Double", "longBitsToDouble", "(J)D", func(t *Thread, a []Value) (Value, error) {
		return Long(a[0].n), nil
	})
	reg("java/lang/StrictMath", "sqrt", "(D)D", func(t *Thread, a []Value) (Value, error) {
		return Double(math.Sqrt(a[0].Double())), nil
	})

	// java.lang.Thread
	reg("java/lang/Thread", "registerNatives", "()V", nothing)
	reg("java/lang/Thread", "currentThread", "()Ljava/lang/Thread;", func(t *Thread, a []Value) (Value, error) {
		o, err := t.threadObject()
		return Ref(o), err
	})
	reg("java/lang/Thread", "start0", "()V", func(t *Thread, a []Value) (Value, error) {
		return Value{}, t.startThread(a[0].r)
	})
	reg("java/lang/Thread", "isAlive", "()Z", func(t *Thread, a []Value) (Value, error) {
		p, _ := a[0].r.data.(*Thread)
		return Bool(p != nil && p.alive.Load()), nil
	})
	reg("java/lang/Thread", "sleep", "(J)V", func(t *Thread, a []Value) (Value, error) {
		return Value{}, t.sleep(a[0].n)
	})
	reg("java/lang/Thread", "yield", "()V", func(t *Thread, a []Value) (Value, error) {
		runtime.Gosched()
		return Value{}, nil
	})
	reg("java/lang/Thread", "interrupt0", "()V", func(t *Thread, a []Value) (Value, error) {
		if p, _ := a[0].r.data.(*Thread); p != nil {
			p.interrupt()
		}
		return Value{}, nil
	})
	reg("java/lang/Thread", "isInterrupted", "(Z)Z", func(t *Thread, a []Value) (Value, error) {
		p, _ := a[0].r.data.(*Thread)
		if p == nil {
			return Bool(false), nil
		}
		if a[1].Bool() {
			return Bool(p.interrupted.Swap(false)), nil
		}
		return Bool(p.interrupted.Load()), nil
	})
	reg("java/lang/Thread", "holdsLock", "(Ljava/lang/Object;)Z", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		return Bool(t.holdsLock(a[0].r)), nil
	})
	reg("java/lang/Thread", "setPriority0", "(I)V", nothing)

	// java.lang.Runtime and Shutdown
	halt := func(t *Thread, a []Value) (Value, error) {
		err := &ExitError{Code: int(int32(a[len(a)-1].n))}
		t.group.stopAll(err)
		return Value{}, err
	}
	reg("java/lang/Shutdown", "halt0", "(I)V", halt)
	reg("java/lang/Runtime", "availableProcessors", "()I", func(t *Thread, a []Value) (Value, error) {
		return Int(int32(runtime.GOMAXPROCS(0))), nil
	})
	reg("java/lang/Runtime", "gc", "()V", func(t *Thread, a []Value) (Value, error) {
		runtime.GC()
		return Value{}, nil
	})
	memory := func(t *Thread, a []Value) (Value, error) {
		if limit := t.vm.limits.MaxAllocation; limit > 0 {
			return Long(limit), nil
		}
		return Long(math.MaxInt64), nil
	}
	reg("java/lang/Runtime", "maxMemory", "()J", memory)
	reg("java/lang/Runtime", "totalMemory", "()J", memory)
	reg("java/lang/Runtime", "freeMemory", "()J", func(t *Thread, a []Value) (Value, error) {
		if limit := t.vm.limits.MaxAllocation; limit > 0 {
			return Long(max(0, limit-t.vm.allocated.Load())), nil
		}
		return Long(math.MaxInt64), nil
	})

	vm.registerStdio(reg)
	vm.registerClassLoader(reg)
	vm.registerKernel(reg)
}

// modifiers returns the flags Class.getModifiers reports.
func (c *Class) modifiers() AccessFlags {
	if c.elem != nil {
		return c.elem.modifiers()&(AccPublic|AccPrivate|AccProtected) | AccFinal | AccAbstract
	}
	f := c.flags &^ AccSuper
	// A member class's own flags are in its outer class's InnerClasses
	// attribute, which also records private, protected and static.
	if c.file != nil {
		for _, ic := range c.file.InnerClasses {
			if ic.Inner == c.name {
				return ic.AccessFlags &^ AccSuper
			}
		}
	}
	return f
}

func objectClone(t *Thread, a []Value) (Value, error) {
	o := a[0].r
	if o.class.elem != nil {
		size := arrayElemSize(o.class.elem.desc) * int64(o.Len())
		if err := t.account(objectHeaderSize + size); err != nil {
			return Value{}, err
		}
		return Ref(&Object{class: o.class, data: cloneData(o.data)}), nil
	}
	cloneable, err := t.vm.boot.load(t, "java/lang/Cloneable")
	if err != nil || !o.class.implements(cloneable) {
		return Value{}, t.Throw("java/lang/CloneNotSupportedException", o.class.JavaName())
	}
	c, err := t.newObject(o.class)
	if err != nil {
		return Value{}, err
	}
	copy(c.fields, o.fields)
	return Ref(c), nil
}

func arraycopy(t *Thread, a []Value) (Value, error) {
	src, srcPos, dst, dstPos, n := a[0].r, int(int32(a[1].n)), a[2].r, int(int32(a[3].n)), int(int32(a[4].n))
	if src == nil || dst == nil {
		return Value{}, t.Throw("java/lang/NullPointerException", "")
	}
	if src.class.elem == nil || dst.class.elem == nil {
		return Value{}, t.Throw("java/lang/ArrayStoreException", "arraycopy: source or destination is not an array")
	}
	sprim, dprim := src.class.elem.prim != 0, dst.class.elem.prim != 0
	if sprim != dprim || sprim && src.class.elem != dst.class.elem {
		return Value{}, t.Throw("java/lang/ArrayStoreException", "arraycopy: type mismatch")
	}
	if srcPos < 0 || dstPos < 0 || n < 0 || srcPos > src.Len()-n || dstPos > dst.Len()-n {
		return Value{}, t.Throw("java/lang/ArrayIndexOutOfBoundsException", "arraycopy: last source index "+
			fmt.Sprint(srcPos+n)+" out of bounds for length "+fmt.Sprint(src.Len()))
	}
	switch s := src.data.(type) {
	case []int8:
		copy(dst.data.([]int8)[dstPos:], s[srcPos:srcPos+n])
	case []uint16:
		copy(dst.data.([]uint16)[dstPos:], s[srcPos:srcPos+n])
	case []int16:
		copy(dst.data.([]int16)[dstPos:], s[srcPos:srcPos+n])
	case []int32:
		copy(dst.data.([]int32)[dstPos:], s[srcPos:srcPos+n])
	case []int64:
		copy(dst.data.([]int64)[dstPos:], s[srcPos:srcPos+n])
	case []float32:
		copy(dst.data.([]float32)[dstPos:], s[srcPos:srcPos+n])
	case []float64:
		copy(dst.data.([]float64)[dstPos:], s[srcPos:srcPos+n])
	case []*Object:
		d := dst.data.([]*Object)
		if src.class.elem.assignableTo(dst.class.elem) {
			copy(d[dstPos:], s[srcPos:srcPos+n])
			break
		}
		// Copy element by element until one does not fit.
		for i := range n {
			e := s[srcPos+i]
			if e != nil && !e.class.assignableTo(dst.class.elem) {
				return Value{}, t.Throw("java/lang/ArrayStoreException", "arraycopy: element type mismatch")
			}
			d[dstPos+i] = e
		}
	}
	return Value{}, nil
}

func classForName(t *Thread, a []Value) (Value, error) {
	if a[0].r == nil {
		return Value{}, t.Throw("java/lang/NullPointerException", "")
	}
	jname := t.vm.GoString(a[0].r)
	name, ok := binaryName(jname)
	if !ok {
		return Value{}, t.Throw("java/lang/ClassNotFoundException", jname)
	}
	l := t.vm.boot
	if a[2].r != nil {
		l = t.vm.loaderFor(a[2].r)
	}
	c, err := l.load(t, name)
	if err != nil {
		if cnfe := loaderNotFound(err); cnfe != nil {
			return Value{}, &Exception{Object: cnfe}
		}
		if isNotFound(err) {
			return Value{}, t.Throw("java/lang/ClassNotFoundException", jname)
		}
		return Value{}, err
	}
	if a[1].Bool() {
		if err := c.initialize(t); err != nil {
			return Value{}, err
		}
	}
	m, err := t.vm.mirror(t, c)
	return Ref(m), err
}

func stackTraceElement(t *Thread, a []Value) (Value, error) {
	frames := (&Exception{Object: a[0].r}).StackTrace()
	i := int(int32(a[1].n))
	if i < 0 || i >= len(frames) {
		return Value{}, t.Throw("java/lang/IndexOutOfBoundsException", fmt.Sprint(i))
	}
	return newStackTraceElement(t, frames[i])
}

func newStackTraceElement(t *Thread, sf StackFrame) (Value, error) {
	c, err := t.vm.boot.load(t, "java/lang/StackTraceElement")
	if err != nil {
		return Value{}, t.vm.missingCore("java/lang/StackTraceElement", err)
	}
	strs := make([]Value, 3)
	for i, s := range []string{internalToJava(sf.Class), sf.Method, sf.File} {
		if s == "" && i == 2 {
			continue
		}
		o, err := t.NewString(s)
		if err != nil {
			return Value{}, err
		}
		strs[i] = Ref(o)
	}
	line := sf.Line
	if sf.Native {
		line = -2
	}
	o, err := t.NewObject(c, "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;I)V", strs[0], strs[1], strs[2], Int(int32(line)))
	return Ref(o), err
}

func internalToJava(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c == '/' {
			b[i] = '.'
		}
	}
	return string(b)
}

// threadObject returns the java.lang.Thread of t, making one for a thread
// attached from Go: the object is allocated and attached first, so that
// Thread.currentThread() in its constructor returns it, and then its
// (String) constructor runs.
func (t *Thread) threadObject() (*Object, error) {
	if t.obj != nil {
		return t.obj, nil
	}
	c, err := t.vm.boot.load(t, "java/lang/Thread")
	if err != nil {
		return nil, t.vm.missingCore("java/lang/Thread", err)
	}
	if err := c.initialize(t); err != nil {
		return nil, err
	}
	init := c.DeclaredMethod("<init>", "(Ljava/lang/String;)V")
	if init == nil {
		return nil, t.vm.missingCore("java/lang/Thread.<init>(Ljava/lang/String;)V", nil)
	}
	o, err := t.newObject(c)
	if err != nil {
		return nil, err
	}
	o.data = t
	t.obj = o
	name, err := t.NewString(t.name)
	if err != nil {
		return nil, err
	}
	if _, err := t.invoke(init, []Value{Ref(o), Ref(name)}); err != nil {
		t.obj = nil
		return nil, err
	}
	return o, nil
}

// startThread is Thread.start0: run the thread's run method on a new
// goroutine.
func (t *Thread) startThread(obj *Object) error {
	if obj.data != nil {
		return t.Throw("java/lang/IllegalThreadStateException", "")
	}
	daemon := false
	if f := obj.class.lookupField("daemon", "Z"); f != nil && !f.IsStatic() {
		daemon = obj.getField(f).Bool()
	}
	nt, err := t.vm.newThread(t.group, "Thread-"+fmt.Sprint(t.vm.nextThreadID.Load()))
	if err != nil {
		return err
	}
	nt.obj = obj
	nt.daemon = daemon
	obj.data = nt
	nt.done = make(chan struct{})
	g := t.group
	if !daemon {
		g.mu.Lock()
		g.nonDaemon++
		g.mu.Unlock()
	}
	go nt.runThread(obj)
	return nil
}

func (t *Thread) runThread(obj *Object) {
	defer func() {
		g := t.group
		t.exit()
		if !t.daemon {
			g.mu.Lock()
			g.nonDaemon--
			if g.nonDaemon == 0 {
				close(g.idle)
				g.idle = make(chan struct{})
			}
			g.mu.Unlock()
		}
		close(t.done)
	}()
	err := t.protect(func() error {
		_, err := t.CallVirtual(obj, "run", "()V")
		var ex *Exception
		if errors.As(err, &ex) {
			t.uncaught(ex)
		}
		return t.exitJava(obj)
	})
	if err != nil {
		t.vm.reportInternal(t, err)
	}
	// Let threads joining this one go (Thread.join waits on the object).
	t.alive.Store(false)
	if t.monitorEnter(obj) == nil {
		t.notify(obj, true) //nolint:errcheck // this thread holds the monitor
		t.monitorExit(obj)  //nolint:errcheck
	}
}

// exitJava runs the class library's Thread.exit, if it has one, which
// takes the ended thread out of its group. An exception it throws is
// reported as uncaught.
func (t *Thread) exitJava(obj *Object) error {
	m := obj.class.lookupMethod("exit", "()V")
	if m == nil || m.IsStatic() || m.class.loader != t.vm.boot || m.class.name != "java/lang/Thread" {
		return nil
	}
	_, err := t.invoke(m, []Value{Ref(obj)})
	var ex *Exception
	if errors.As(err, &ex) {
		t.uncaught(ex)
		return nil
	}
	return err
}

// uncaught handles an exception that ended a thread: the class library's
// Thread.dispatchUncaughtException if it has one, otherwise the VM prints
// it to standard error as the JDK's default handler does.
func (t *Thread) uncaught(ex *Exception) {
	if obj, err := t.threadObject(); err == nil {
		if m := obj.class.lookupMethod("dispatchUncaughtException", "(Ljava/lang/Throwable;)V"); m != nil {
			if _, err := t.invoke(m, []Value{Ref(obj), Ref(ex.Object)}); err == nil {
				return
			}
		}
	}
	fmt.Fprintf(t.vm.stderr, "Exception in thread \"%s\" ", t.name) //nolint:errcheck // best effort
	t.vm.printStackTrace(ex)
}

// printStackTrace writes an exception and its causes as Throwable's
// printStackTrace does.
func (vm *VM) printStackTrace(ex *Exception) {
	w := vm.stderr
	prefix := ""
	for depth := 0; ex != nil && depth < 32; depth++ {
		fmt.Fprintf(w, "%s%s\n", prefix, ex.Error()) //nolint:errcheck // best effort
		for _, f := range ex.StackTrace() {
			fmt.Fprintf(w, "\tat %s\n", f) //nolint:errcheck
		}
		ex = ex.Cause()
		prefix = "Caused by: "
	}
}

// reportInternal writes a VM failure on a Java thread to standard error.
func (vm *VM) reportInternal(t *Thread, err error) {
	fmt.Fprintf(vm.stderr, "decaf: thread %q: %v\n", t.name, err) //nolint:errcheck // best effort
}

// sleep is Thread.sleep.
func (t *Thread) sleep(ms int64) error {
	if ms < 0 {
		return t.Throw("java/lang/IllegalArgumentException", "timeout value is negative")
	}
	d := time.Duration(min(ms, math.MaxInt64/int64(time.Millisecond))) * time.Millisecond
	deadline := time.Now().Add(d)
	defer t.setState(stateTimedWaiting)()
	for {
		left := time.Until(deadline)
		if left <= 0 && ms > 0 {
			return nil
		}
		if ms == 0 {
			left = 0
		}
		err := t.park(max(left, time.Nanosecond))
		if errors.Is(err, errInterrupted) {
			t.interrupted.Store(false)
			return t.Throw("java/lang/InterruptedException", "sleep interrupted")
		}
		if err != nil {
			return err
		}
		if ms == 0 || !time.Now().Before(deadline) {
			return nil
		}
	}
}
