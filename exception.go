// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"fmt"
	"strings"
)

// An Exception is a Java exception (an instance of java.lang.Throwable)
// that was thrown and not caught by Java code. Native methods return one to
// throw it into Java.
type Exception struct {
	Object *Object
}

// Error returns the exception as Throwable.toString would without calling
// Java code: the class name and the detail message.
func (e *Exception) Error() string {
	name := e.Object.class.JavaName()
	if msg, ok := e.message(); ok {
		return name + ": " + msg
	}
	return name
}

// ClassName returns the binary name of the exception's class in internal
// form, such as "java/lang/NullPointerException".
func (e *Exception) ClassName() string { return e.Object.class.name }

// Message returns the detail message of the exception, or "".
func (e *Exception) Message() string {
	msg, _ := e.message()
	return msg
}

// message reads Throwable.detailMessage, the field every Java class library
// of the era keeps the message in.
func (e *Exception) message() (string, bool) {
	f := e.Object.class.lookupField("detailMessage", "Ljava/lang/String;")
	if f == nil || f.IsStatic() {
		return "", false
	}
	s := e.Object.getField(f).r
	if s == nil {
		return "", false
	}
	return e.Object.class.vm.GoString(s), true
}

// Cause returns the exception's cause, or nil.
func (e *Exception) Cause() *Exception {
	f := e.Object.class.lookupField("cause", "Ljava/lang/Throwable;")
	if f == nil || f.IsStatic() {
		return nil
	}
	c := e.Object.getField(f).r
	if c == nil || c == e.Object {
		return nil
	}
	return &Exception{Object: c}
}

// StackTrace returns the Java stack at the point the exception was made, as
// recorded by Throwable.fillInStackTrace, innermost call first.
func (e *Exception) StackTrace() []StackFrame {
	st, _ := e.Object.data.(*stackTrace)
	if st == nil {
		return nil
	}
	return st.frames
}

// A StackFrame is one call in a Java stack trace.
type StackFrame struct {
	Class  string // binary name in internal form
	Method string
	File   string // source file, or ""
	Line   int    // source line, or -1 if unknown
	Native bool
}

// String formats the frame as Java's StackTraceElement.toString does, such
// as "pkg.Main.run(Main.java:12)".
func (s StackFrame) String() string {
	var loc string
	switch {
	case s.Native:
		loc = "Native Method"
	case s.File != "" && s.Line >= 0:
		loc = fmt.Sprintf("%s:%d", s.File, s.Line)
	case s.File != "":
		loc = s.File
	default:
		loc = "Unknown Source"
	}
	return strings.ReplaceAll(s.Class, "/", ".") + "." + s.Method + "(" + loc + ")"
}

// stackTrace is the native data fillInStackTrace attaches to a throwable.
type stackTrace struct {
	frames []StackFrame
}

// captureStack records the thread's Java stack for the throwable ex,
// leaving out the frames that are making ex: fillInStackTrace itself and
// the constructors of ex (as HotSpot does).
func (t *Thread) captureStack(ex *Object) []StackFrame {
	frames := t.frames
	i := len(frames) - 1
	for i >= 0 && frames[i].m.name == "fillInStackTrace" {
		i--
	}
	for i >= 0 && frames[i].m.name == "<init>" && ex.class.isSuperclassChain(frames[i].m.class) {
		i--
	}
	out := make([]StackFrame, 0, i+1)
	for ; i >= 0; i-- {
		f := frames[i]
		sf := StackFrame{Class: f.m.class.name, Method: f.m.name, File: f.m.class.sourceFile, Line: -1, Native: f.native}
		if !f.native {
			sf.Line = f.m.lineNumber(f.pc)
		}
		out = append(out, sf)
	}
	return out
}

// newThrowable makes an exception of a class loaded by the bootstrap loader
// by running its constructor, (String) if msg is not "" and () otherwise.
// It returns an *Exception, or the error that stopped it being made.
func (t *Thread) newThrowable(class, msg string) error {
	if t.reserve > 4 {
		// Making exceptions keeps throwing exceptions.
		return t.vm.missingCore(class+" (recursive failure)", nil)
	}
	// Making an exception runs Java code, its class's initializers and
	// constructor, and the thread may be out of stack or memory because of
	// what it was doing: give it some room past the limits, so that the
	// class is not left erroneous by an initializer that had no room.
	t.reserve++
	defer func() { t.reserve-- }()
	c, err := t.vm.boot.load(t, class)
	if err != nil {
		return t.vm.missingCore(class, err)
	}
	if err := c.initialize(t); err != nil {
		return t.vm.missingCore(class, err)
	}
	obj, err := t.newObject(c)
	if err != nil {
		return err
	}
	var args []Value
	desc := "()V"
	if msg != "" || c.DeclaredMethod("<init>", "()V") == nil {
		s, err := t.NewString(msg)
		if err != nil {
			return err
		}
		args = []Value{Ref(s)}
		desc = "(Ljava/lang/String;)V"
	}
	init := c.DeclaredMethod("<init>", desc)
	if init == nil {
		return t.vm.missingCore(class+".<init>"+desc, nil)
	}
	if _, err := t.invoke(init, append([]Value{Ref(obj)}, args...)); err != nil {
		return err
	}
	return &Exception{Object: obj}
}

// newThrowableCause makes an exception with the (Throwable) constructor.
func (t *Thread) newThrowableCause(class string, cause *Object) error {
	t.reserve++ // as in newThrowable
	defer func() { t.reserve-- }()
	c, err := t.vm.boot.load(t, class)
	if err != nil {
		return t.vm.missingCore(class, err)
	}
	if err := c.initialize(t); err != nil {
		return t.vm.missingCore(class, err)
	}
	init := c.DeclaredMethod("<init>", "(Ljava/lang/Throwable;)V")
	if init == nil {
		return t.vm.missingCore(class+".<init>(Ljava/lang/Throwable;)V", nil)
	}
	obj, err := t.newObject(c)
	if err != nil {
		return err
	}
	if _, err := t.invoke(init, []Value{Ref(obj), Ref(cause)}); err != nil {
		return err
	}
	return &Exception{Object: obj}
}

// toJava turns a linkError into the Java exception it describes. Errors of
// other kinds are returned as they are.
func (vm *VM) toJava(t *Thread, err error) error {
	var le *linkError
	if !errors.As(err, &le) {
		return err
	}
	if le.class == "" {
		return errors.New(le.msg)
	}
	jerr := t.newThrowable(le.class, le.msg)
	var ex *Exception
	if le.cause != nil && errors.As(jerr, &ex) {
		if m := ex.Object.class.lookupMethod("initCause", "(Ljava/lang/Throwable;)Ljava/lang/Throwable;"); m != nil {
			if _, err := t.invoke(m, []Value{Ref(ex.Object), Ref(le.cause)}); err != nil {
				return err
			}
		}
	}
	return jerr
}

// A CoreClassError reports that the class library lacks a class or method
// the VM needs, such as an exception class it must throw. It is a Go error
// and is not seen by Java code.
type CoreClassError struct {
	Name string
	Err  error
}

func (e *CoreClassError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("decaf: the class library has no usable %s: %v", e.Name, e.Err)
	}
	return fmt.Sprintf("decaf: the class library has no usable %s", e.Name)
}

func (e *CoreClassError) Unwrap() error { return e.Err }

func (vm *VM) missingCore(name string, err error) error {
	var ce *CoreClassError
	var ex *Exception
	if errors.As(err, &ce) || errors.As(err, &ex) {
		return err
	}
	if err != nil && !errors.As(err, new(*linkError)) {
		return err // cancellation and the like
	}
	return &CoreClassError{Name: strings.ReplaceAll(name, "/", "."), Err: err}
}
