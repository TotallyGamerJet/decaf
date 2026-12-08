// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"strings"
	"sync"
	"sync/atomic"
)

// Class states, in the order a class passes through them (JVMS §2.17,
// §5). A class that fails verification or initialization becomes erroneous.
const (
	stateLoaded int32 = iota
	stateLinked
	stateInitializing
	stateInitialized
	stateErroneous
)

// A Class is a class, interface, array class or primitive type loaded into
// a VM. Its identity is its name together with the loader that defined it.
type Class struct {
	vm     *VM
	name   string  // binary name in internal form, array descriptor or primitive name
	loader *Loader // defining loader
	file   *ClassFile
	flags  AccessFlags
	pkg    string // package name in internal form

	super      *Class
	interfaces []*Class
	fields     []*Field
	methods    []*Method

	elem  *Class    // component type of an array class
	prim  byte      // descriptor character of a primitive type, 'V' for void
	desc  FieldType // descriptor of the type
	depth int       // number of superclasses

	numFields  int     // instance field slots, superclass fields first
	refFields  []bool  // whether each instance slot holds a reference
	statics    []Value // static field values
	staticVols []bool  // whether each static slot is volatile

	// sourceFile is the SourceFile attribute, for stack traces.
	sourceFile string

	// Linking and initialization.
	state      atomic.Int32
	linkMu     sync.Mutex
	linkErr    *linkError
	initMu     sync.Mutex
	initThread *Thread    // thread running <clinit>, while initializing
	initWait   []*Thread  // threads waiting for initialization to finish
	rcp        []rcpEntry // resolved constant pool
	mirror     atomic.Pointer[Object]
	selected   sync.Map        // *Method to *Method: invokevirtual selections
	iselected  sync.Map        // *Method to *Method: invokeinterface selections that passed its checks
	ifaceSet   map[*Class]bool // all superinterfaces, for subtype checks
	stringSlot struct{ value, offset, count, hash int }
	volMu      sync.Mutex // guards volatile static fields
}

// Name returns the binary name of the class in internal form, such as
// "java/lang/String". For array classes it is the descriptor, such as "[I",
// and for primitive types the Java keyword, such as "int".
func (c *Class) Name() string { return c.name }

// JavaName returns the name as Java's Class.getName does: dots instead of
// slashes, such as "java.lang.String" or "[Ljava.lang.String;".
func (c *Class) JavaName() string { return strings.ReplaceAll(c.name, "/", ".") }

// Loader returns the loader that defined the class.
func (c *Class) Loader() *Loader { return c.loader }

// AccessFlags returns the access flags of the class.
func (c *Class) AccessFlags() AccessFlags { return c.flags }

// File returns the class file the class was defined from, or nil for array
// classes and primitive types.
func (c *Class) File() *ClassFile { return c.file }

// Super returns the superclass, or nil for java.lang.Object, interfaces and
// primitive types.
func (c *Class) Super() *Class { return c.super }

// Interfaces returns the interfaces the class directly implements, or an
// interface directly extends.
func (c *Class) Interfaces() []*Class { return c.interfaces }

// IsInterface reports whether the class is an interface.
func (c *Class) IsInterface() bool { return c.flags.Has(AccInterface) }

// IsArray reports whether the class is an array class.
func (c *Class) IsArray() bool { return c.elem != nil }

// IsPrimitive reports whether the class stands for a primitive type or void.
func (c *Class) IsPrimitive() bool { return c.prim != 0 }

// Elem returns the component type of an array class.
func (c *Class) Elem() *Class { return c.elem }

// Descriptor returns the field descriptor of the type, such as
// "Ljava/lang/String;", "[I" or "I".
func (c *Class) Descriptor() FieldType { return c.desc }

// Fields returns the fields the class declares.
func (c *Class) Fields() []*Field { return c.fields }

// Methods returns the methods the class declares.
func (c *Class) Methods() []*Method { return c.methods }

func (c *Class) String() string { return c.JavaName() }

// DeclaredField returns the field the class declares with the given name and
// descriptor, or nil.
func (c *Class) DeclaredField(name, desc string) *Field {
	for _, f := range c.fields {
		if f.name == name && f.desc == desc {
			return f
		}
	}
	return nil
}

// DeclaredMethod returns the method the class declares with the given name
// and descriptor, or nil.
func (c *Class) DeclaredMethod(name, desc string) *Method {
	for _, m := range c.methods {
		if m.name == name && m.desc == desc {
			return m
		}
	}
	return nil
}

// IsSubclassOf reports whether c is d or a subclass of it, or implements or
// extends it if d is an interface. Array types are compared as JVMS §2.6.7
// describes for assignment.
func (c *Class) IsSubclassOf(d *Class) bool { return c.assignableTo(d) }

// assignableTo reports whether a value of type c can be assigned to type d
// (the rules of checkcast, JVMS §6 checkcast).
func (c *Class) assignableTo(d *Class) bool {
	if c == d {
		return true
	}
	if c.prim != 0 || d.prim != 0 {
		return false
	}
	if c.elem != nil {
		switch {
		case d.elem != nil:
			if c.elem.prim != 0 || d.elem.prim != 0 {
				return c.elem == d.elem
			}
			return c.elem.assignableTo(d.elem)
		case d.IsInterface():
			return d.name == "java/lang/Cloneable" || d.name == "java/io/Serializable"
		default:
			return d.super == nil && d.name == "java/lang/Object"
		}
	}
	if d.IsInterface() {
		return c.implements(d)
	}
	if c.IsInterface() {
		return d.super == nil && d.name == "java/lang/Object" && !d.IsInterface()
	}
	if c.depth < d.depth {
		return false
	}
	for s := c; s != nil; s = s.super {
		if s == d {
			return true
		}
	}
	return false
}

// implements reports whether c is, implements or extends interface d.
func (c *Class) implements(d *Class) bool {
	if c == d {
		return true
	}
	return c.ifaceSet[d]
}

// computeInterfaceSet records every interface c implements, directly or
// through its superclasses and superinterfaces.
func (c *Class) computeInterfaceSet() {
	set := map[*Class]bool{}
	if c.super != nil {
		for i := range c.super.ifaceSet {
			set[i] = true
		}
	}
	for _, i := range c.interfaces {
		set[i] = true
		for j := range i.ifaceSet {
			set[j] = true
		}
	}
	c.ifaceSet = set
}

// samePackage reports whether two classes are in the same runtime package
// (JVMS §5.3): the same package name and the same defining loader.
func (c *Class) samePackage(d *Class) bool {
	return c.pkg == d.pkg && c.loader == d.loader
}

// packageOf returns the package part of an internal class name.
func packageOf(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return ""
}

// isSubclassOfName reports whether c or a superclass has the given name and
// is defined by the bootstrap loader. It is used to recognize core classes
// such as java/lang/Throwable without loading them.
func (c *Class) isSubclassOfName(name string) bool {
	for s := c; s != nil; s = s.super {
		if s.name == name && s.loader == c.vm.boot {
			return true
		}
	}
	return false
}

// A Field is a field of a class.
type Field struct {
	class *Class
	name  string
	desc  string
	flags AccessFlags
	slot  int // index into the object's fields or the class's statics
	slots int // operand stack slots the value takes: 1, or 2 for long and double
	info  *FieldInfo
}

// Class returns the class that declares the field.
func (f *Field) Class() *Class { return f.class }

// Name returns the name of the field.
func (f *Field) Name() string { return f.name }

// Descriptor returns the field descriptor.
func (f *Field) Descriptor() FieldType { return FieldType(f.desc) }

// AccessFlags returns the access flags of the field.
func (f *Field) AccessFlags() AccessFlags { return f.flags }

// IsStatic reports whether the field is a static field.
func (f *Field) IsStatic() bool { return f.flags.Has(AccStatic) }

// Info returns the field as the class file declares it.
func (f *Field) Info() *FieldInfo { return f.info }

func (f *Field) String() string { return f.class.name + "." + f.name + ":" + f.desc }

// A Method is a method of a class.
type Method struct {
	class    *Class
	name     string
	desc     string
	flags    AccessFlags
	info     *MethodInfo
	code     *Code
	params   []FieldType
	ret      FieldType
	argSlots int  // local slots taken by the arguments, receiver included
	argCount int  // Values taken by the arguments, receiver included
	retSlots int  // operand stack slots the result takes
	empty    bool // the code is just return, and the method not synchronized

	native atomic.Pointer[NativeFunc]
}

// Class returns the class that declares the method.
func (m *Method) Class() *Class { return m.class }

// Name returns the name of the method.
func (m *Method) Name() string { return m.name }

// Descriptor returns the method descriptor.
func (m *Method) Descriptor() string { return m.desc }

// AccessFlags returns the access flags of the method.
func (m *Method) AccessFlags() AccessFlags { return m.flags }

// IsStatic reports whether the method is static.
func (m *Method) IsStatic() bool { return m.flags.Has(AccStatic) }

// Params returns the parameter types of the method.
func (m *Method) Params() []FieldType { return m.params }

// Return returns the return type of the method, "V" for void.
func (m *Method) Return() FieldType { return m.ret }

// Info returns the method as the class file declares it.
func (m *Method) Info() *MethodInfo { return m.info }

func (m *Method) String() string { return m.class.name + "." + m.name + m.desc }

// lineNumber returns the source line of the instruction at pc, or -1.
func (m *Method) lineNumber(pc int) int {
	if m.code == nil {
		return -1
	}
	line, best := -1, -1
	for _, ln := range m.code.LineNumbers {
		if int(ln.StartPC) <= pc && int(ln.StartPC) > best {
			best, line = int(ln.StartPC), int(ln.Line)
		}
	}
	return line
}
