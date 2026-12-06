// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"fmt"
	"strings"
)

// A NativeFunc implements a Java native method in Go.
//
// args holds one Value per argument, with the receiver first for instance
// methods; long and double arguments take one Value each. The function
// returns the method's result (ignored for void methods) or an error. An
// *Exception error, such as one made by Thread.Throw, is thrown into the
// Java caller. Any other error stops the thread: Java handlers do not run
// and the error is returned to the Go code that called into Java.
//
// A native method that blocks should return when t.Done() is closed, so
// that cancelling the call and closing the VM can stop it; the VM cannot
// interrupt a native method that does not.
type NativeFunc func(t *Thread, args []Value) (Value, error)

func nativeKey(class, name, desc string) string { return class + "." + name + desc }

// RegisterNative makes fn the implementation of the native method
// class.name with the given descriptor in this VM, replacing any earlier
// one, including the VM's own. class is a binary name in internal form,
// such as "java/lang/Object". Methods already linked to an implementation
// keep it, so register natives before running code that calls them.
func (vm *VM) RegisterNative(class, name, desc string, fn NativeFunc) error {
	if _, err := ParseMethodDescriptor(desc); err != nil {
		return fmt.Errorf("decaf: RegisterNative %s.%s: %w", class, name, err)
	}
	if !validBinaryName(class) || !validMethodName(name) {
		return fmt.Errorf("decaf: RegisterNative: invalid name %s.%s", class, name)
	}
	if fn == nil {
		return errors.New("decaf: RegisterNative: nil function")
	}
	vm.nativeMu.Lock()
	defer vm.nativeMu.Unlock()
	vm.natives[nativeKey(class, name, desc)] = fn
	return nil
}

func (vm *VM) lookupNative(m *Method) NativeFunc {
	vm.nativeMu.RLock()
	defer vm.nativeMu.RUnlock()
	return vm.natives[nativeKey(m.class.name, m.name, m.desc)]
}

// Done returns a channel that is closed when the thread is asked to stop:
// its call was cancelled or the VM was closed. Native methods that block
// should watch it.
func (t *Thread) Done() <-chan struct{} { return t.stopCh }

// Err returns why the thread was asked to stop, or nil.
func (t *Thread) Err() error { return t.stopped() }

// Throw returns an exception of the named class, made with a (String)
// constructor if msg is not "", for a native method to return. class is a
// binary name in internal form, loaded by the bootstrap loader. If the
// exception cannot be made, the error says why.
func (t *Thread) Throw(class, msg string) error { return t.newThrowable(class, msg) }

// Call calls m with the given arguments, receiver first for an instance
// method, without virtual dispatch. It initializes the class of a static
// method. A Java exception is returned as *Exception.
func (t *Thread) Call(m *Method, args ...Value) (Value, error) {
	if m.IsStatic() {
		if err := m.class.initialize(t); err != nil {
			return Value{}, t.vm.toJava(t, err)
		}
	}
	v, err := t.invoke(m, args)
	if err != nil {
		return Value{}, t.vm.toJava(t, err)
	}
	return v, nil
}

// CallVirtual calls the instance method name with descriptor desc on obj,
// selecting the method by the object's class as invokevirtual does.
func (t *Thread) CallVirtual(obj *Object, name, desc string, args ...Value) (Value, error) {
	if obj == nil {
		return Value{}, t.newThrowable("java/lang/NullPointerException", "")
	}
	m := obj.class.LookupMethod(name, desc)
	if m == nil && obj.class.elem != nil {
		m = t.vm.objectClass.DeclaredMethod(name, desc)
	}
	if m == nil || m.IsStatic() {
		return Value{}, t.vm.toJava(t, linkErrorf("java/lang/NoSuchMethodError", "%s.%s%s", obj.class.JavaName(), name, desc))
	}
	sel := obj.class.selectVirtual(m)
	if sel == nil {
		return Value{}, t.vm.toJava(t, linkErrorf("java/lang/AbstractMethodError", "%s", m))
	}
	return t.Call(sel, append([]Value{Ref(obj)}, args...)...)
}

// CallStatic calls the static method name with descriptor desc declared by
// class or a superclass, initializing it first.
func (t *Thread) CallStatic(class *Class, name, desc string, args ...Value) (Value, error) {
	m := class.LookupMethod(name, desc)
	if m == nil || !m.IsStatic() {
		return Value{}, t.vm.toJava(t, linkErrorf("java/lang/NoSuchMethodError", "%s.%s%s", class.JavaName(), name, desc))
	}
	return t.Call(m, args...)
}

// NewObject makes an instance of class by running the constructor with
// descriptor desc, initializing the class first.
func (t *Thread) NewObject(class *Class, desc string, args ...Value) (*Object, error) {
	if class.flags&(AccInterface|AccAbstract) != 0 || class.elem != nil || class.prim != 0 {
		return nil, t.vm.toJava(t, linkErrorf("java/lang/InstantiationError", "%s", class.JavaName()))
	}
	init := class.DeclaredMethod("<init>", desc)
	if init == nil {
		return nil, t.vm.toJava(t, linkErrorf("java/lang/NoSuchMethodError", "%s.<init>%s", class.JavaName(), desc))
	}
	if err := class.initialize(t); err != nil {
		return nil, t.vm.toJava(t, err)
	}
	obj, err := t.newObject(class)
	if err != nil {
		return nil, t.vm.toJava(t, err)
	}
	if _, err := t.Call(init, append([]Value{Ref(obj)}, args...)...); err != nil {
		return nil, err
	}
	return obj, nil
}

// TypeClass returns the class of a field type (such as a field's or a
// method parameter's descriptor) as class's defining loader resolves it,
// loading it if needed.
func (t *Thread) TypeClass(class *Class, ft FieldType) (*Class, error) {
	c, err := class.definingLoader().typeClass(t, ft)
	if err != nil {
		return nil, t.vm.toJava(t, err)
	}
	return c, nil
}

// AllocObject makes an instance of class without running a constructor,
// as JNI's AllocObject does, initializing the class first. The fields
// have their default values.
func (t *Thread) AllocObject(class *Class) (*Object, error) {
	if class.flags&(AccInterface|AccAbstract) != 0 || class.elem != nil || class.prim != 0 {
		return nil, t.vm.toJava(t, linkErrorf("java/lang/InstantiationException", "%s", class.JavaName()))
	}
	if err := class.initialize(t); err != nil {
		return nil, t.vm.toJava(t, err)
	}
	obj, err := t.newObject(class)
	if err != nil {
		return nil, t.vm.toJava(t, err)
	}
	return obj, nil
}

// MonitorEnter locks the monitor of obj, as a synchronized block does,
// blocking while another thread holds it.
func (t *Thread) MonitorEnter(obj *Object) error {
	if obj == nil {
		return t.newThrowable("java/lang/NullPointerException", "")
	}
	return t.monitorEnter(obj)
}

// MonitorExit unlocks the monitor of obj once. It throws
// IllegalMonitorStateException if the thread does not hold it.
func (t *Thread) MonitorExit(obj *Object) error {
	if obj == nil {
		return t.newThrowable("java/lang/NullPointerException", "")
	}
	if err := t.monitorExit(obj); err != nil {
		return t.vm.toJava(t, err)
	}
	return nil
}

// NewArray makes an array of n elements of the given component type, which
// may be a primitive type.
func (t *Thread) NewArray(elem *Class, n int) (*Object, error) {
	a, err := t.newArray(elem.arrayOf(), n)
	if err != nil {
		return nil, t.vm.toJava(t, err)
	}
	return a, nil
}

// LoadClass loads a class with the loader of the Java code that called the
// running native method, or the application loader when there is none.
// name is a binary name in internal form or an array descriptor.
func (t *Thread) LoadClass(name string) (*Class, error) {
	l := t.vm.app
	if c := t.callerClass(); c != nil {
		l = c.loader
	}
	c, err := l.load(t, name)
	if err != nil {
		return nil, t.vm.toJava(t, err)
	}
	return c, nil
}

// Initialize initializes a class (JVMS §2.17.5) if it is not yet.
func (t *Thread) Initialize(c *Class) error {
	if err := c.initialize(t); err != nil {
		return t.vm.toJava(t, err)
	}
	return nil
}

// Interrupted reports whether the thread's interrupt flag is set, and
// clears it if clear is true.
func (t *Thread) Interrupted(clear bool) bool {
	if clear {
		return t.interrupted.Swap(false)
	}
	return t.interrupted.Load()
}

// Object returns the java.lang.Thread object of the thread, making it if
// the thread does not have one yet.
func (t *Thread) Object() (*Object, error) { return t.threadObject() }

// StackTrace returns the thread's Java stack, innermost call first.
func (t *Thread) StackTrace() []StackFrame {
	frames := make([]StackFrame, 0, len(t.frames))
	for i := len(t.frames) - 1; i >= 0; i-- {
		f := t.frames[i]
		sf := StackFrame{Class: f.m.class.name, Method: f.m.name, File: f.m.class.sourceFile, Line: -1, Native: f.native}
		if !f.native {
			sf.Line = f.m.lineNumber(f.pc)
		}
		frames = append(frames, sf)
	}
	return frames
}

// javaName turns a dotted Java class name into internal form.
func internalName(s string) string { return strings.ReplaceAll(s, ".", "/") }
