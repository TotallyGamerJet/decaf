// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package jvm

import (
	"encoding/binary"
	"strings"
)

// Java code sees class loaders as java.lang.ClassLoader objects. A loader
// made by Java code is its own object. A loader made in Go (the application
// loader and those of VM.NewLoader) gets one the first time Java code asks
// for it, as by Class.getClassLoader: an instance of goLoaderName, a final
// subclass of java.lang.ClassLoader that the VM defines with the bootstrap
// loader and whose loadClass is a native that loads through the Go loader.
// The bootstrap loader is null to Java code, as in the JDK.

// goLoaderName is the class of the objects of loaders made in Go.
const goLoaderName = "jvm/GoClassLoader"

// goLoaderClassFile returns the class file of goLoaderName:
//
//	public final class jvm.GoClassLoader extends java.lang.ClassLoader {
//		protected native Class loadClass(String name, boolean resolve);
//		protected native URL findResource(String name);
//		protected native Enumeration findResources(String name);
//	}
func goLoaderClassFile() []byte {
	b := binary.BigEndian.AppendUint32(nil, 0xcafebabe)
	b = binary.BigEndian.AppendUint16(b, 0)  // minor
	b = binary.BigEndian.AppendUint16(b, 50) // major
	utf8 := func(s string) {
		b = append(b, byte(TagUtf8))
		b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
		b = append(b, s...)
	}
	class := func(name uint16) {
		b = append(b, byte(TagClass))
		b = binary.BigEndian.AppendUint16(b, name)
	}
	b = binary.BigEndian.AppendUint16(b, 11) // constant pool count
	utf8(goLoaderName)                       // 1
	class(1)                                 // 2
	utf8("java/lang/ClassLoader")            // 3
	class(3)                                 // 4
	utf8("loadClass")                        // 5
	utf8("(Ljava/lang/String;Z)Ljava/lang/Class;")
	utf8("findResource") // 7
	utf8("(Ljava/lang/String;)Ljava/net/URL;")
	utf8("findResources") // 9
	utf8("(Ljava/lang/String;)Ljava/util/Enumeration;")
	native := uint16(AccProtected | AccNative)
	for _, v := range []uint16{
		uint16(AccPublic | AccFinal | AccSuper), 2, 4,
		0,                   // interfaces
		0,                   // fields
		3,                   // methods
		native, 5, 6, 0,     // loadClass
		native, 7, 8, 0,     // findResource
		native, 9, 10, 0,    // findResources
		0, // attributes
	} {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return b
}

// goLoaderClass returns the class goLoaderName, defining it the first time.
func (vm *VM) goLoaderClass(t *Thread) (*Class, error) {
	lookup := func() *Class {
		vm.boot.mu.Lock()
		defer vm.boot.mu.Unlock()
		return vm.boot.classes[goLoaderName]
	}
	if c := lookup(); c != nil {
		return c, nil
	}
	c, err := vm.boot.defineRecorded(t, goLoaderName, goLoaderClassFile())
	if err != nil {
		if c := lookup(); c != nil {
			return c, nil // another thread defined it first
		}
		return nil, vm.missingCore("java/lang/ClassLoader", err)
	}
	return c, nil
}

// loaderObject returns the java.lang.ClassLoader object of l, or nil for
// the bootstrap loader.
func (vm *VM) loaderObject(t *Thread, l *Loader) (*Object, error) {
	if l == nil || l == vm.boot {
		return nil, nil
	}
	vm.loaderMu.Lock()
	o := l.javaObject()
	vm.loaderMu.Unlock()
	if o != nil {
		return o, nil
	}
	c, err := vm.goLoaderClass(t)
	if err != nil {
		return nil, err
	}
	if err := c.initialize(t); err != nil {
		return nil, err
	}
	parent, err := vm.loaderObject(t, l.parent)
	if err != nil {
		return nil, err
	}
	o, err = t.newObject(c)
	if err != nil {
		return nil, err
	}
	if f := c.lookupField("parent", "Ljava/lang/ClassLoader;"); f != nil && !f.IsStatic() {
		o.putField(f, Ref(parent))
	}
	o.data = l
	vm.loaderMu.Lock()
	defer vm.loaderMu.Unlock()
	if old := l.javaObject(); old != nil {
		return old, nil // another thread made one first
	}
	l.mirror = o
	return o, nil
}

// binaryName converts the binary name a Java method was given ("pkg.Name")
// to internal form, reporting whether it is valid. Array names are
// descriptors ("[Lpkg.Name;"). Names written with slashes are invalid.
func binaryName(s string) (string, bool) {
	if strings.Contains(s, "/") {
		return "", false
	}
	name := internalName(s)
	if strings.HasPrefix(name, "[") {
		_, err := ParseFieldType(name)
		return name, err == nil
	}
	return name, validBinaryName(name)
}

func (vm *VM) registerClassLoader(reg func(class, name, desc string, fn NativeFunc)) {
	reg("java/lang/ClassLoader", "registerNatives", "()V", func(*Thread, []Value) (Value, error) { return Value{}, nil })
	reg("java/lang/ClassLoader", "defineClass1",
		"(Ljava/lang/String;[BIILjava/security/ProtectionDomain;Ljava/lang/String;)Ljava/lang/Class;", defineClass1)
	reg("java/lang/ClassLoader", "resolveClass0", "(Ljava/lang/Class;)V", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[1].r)
		if c == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		return Value{}, c.link(t)
	})
	reg("java/lang/ClassLoader", "findBootstrapClass", "(Ljava/lang/String;)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		return findClassNamed(t, t.vm.boot, a[1].r, true)
	})
	reg("java/lang/ClassLoader", "findLoadedClass0", "(Ljava/lang/String;)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		if a[1].r == nil {
			return Null, nil
		}
		name, ok := binaryName(t.vm.GoString(a[1].r))
		if !ok {
			return Null, nil
		}
		l := t.vm.loaderFor(a[0].r)
		l.mu.Lock()
		c := l.classes[name]
		l.mu.Unlock()
		if c == nil {
			return Null, nil
		}
		m, err := t.vm.mirror(t, c)
		return Ref(m), err
	})
	reg("java/lang/ClassLoader", "getSystemClassLoader0", "()Ljava/lang/ClassLoader;", func(t *Thread, a []Value) (Value, error) {
		o, err := t.vm.loaderObject(t, t.vm.app)
		return Ref(o), err
	})
	reg(goLoaderName, "loadClass", "(Ljava/lang/String;Z)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		l, _ := a[0].r.data.(*Loader)
		if l == nil {
			return Value{}, t.Throw("java/lang/IllegalStateException", "class loader not made by the VM")
		}
		v, err := findClassNamed(t, l, a[1].r, false)
		if err != nil || !a[2].Bool() {
			return v, err
		}
		return v, t.vm.classOfMirror(v.r).link(t)
	})
	reg(goLoaderName, "findResource", "(Ljava/lang/String;)Ljava/net/URL;", func(t *Thread, a []Value) (Value, error) {
		l, _ := a[0].r.data.(*Loader)
		if l == nil || a[1].r == nil {
			return Null, nil
		}
		urls := l.resourceURLs(t.vm.GoString(a[1].r), true)
		if len(urls) == 0 {
			return Null, nil
		}
		o, err := t.newURL(urls[0])
		return Ref(o), err
	})
	reg(goLoaderName, "findResources", "(Ljava/lang/String;)Ljava/util/Enumeration;", func(t *Thread, a []Value) (Value, error) {
		l, _ := a[0].r.data.(*Loader)
		var urls []string
		if l != nil && a[1].r != nil {
			urls = l.resourceURLs(t.vm.GoString(a[1].r), false)
		}
		vc, err := t.vm.boot.load(t, "java/util/Vector")
		if err != nil {
			return Value{}, err
		}
		vec, err := t.NewObject(vc, "()V")
		if err != nil {
			return Value{}, err
		}
		for _, u := range urls {
			o, err := t.newURL(u)
			if err != nil {
				return Value{}, err
			}
			if _, err := t.CallVirtual(vec, "addElement", "(Ljava/lang/Object;)V", Ref(o)); err != nil {
				return Value{}, err
			}
		}
		return t.CallVirtual(vec, "elements", "()Ljava/util/Enumeration;")
	})
	reg("sun/reflect/Reflection", "getCallerClass", "(I)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		// Frame 0 is getCallerClass itself, the top of the stack.
		depth := int(int32(a[0].n))
		i := len(t.frames) - 1 - depth
		if depth < 0 || i < 0 {
			return Null, nil
		}
		m, err := t.vm.mirror(t, t.frames[i].m.class)
		return Ref(m), err
	})
}

// findClassNamed loads the class with the Java binary name jname with l.
// A class that is not found is null if orNull is set, and otherwise a
// ClassNotFoundException.
func findClassNamed(t *Thread, l *Loader, jname *Object, orNull bool) (Value, error) {
	if jname == nil {
		return Value{}, t.Throw("java/lang/NullPointerException", "")
	}
	s := t.vm.GoString(jname)
	name, ok := binaryName(s)
	var c *Class
	err := error(notFound(name))
	if ok {
		c, err = l.load(t, name)
	}
	if err != nil {
		if cnfe := loaderNotFound(err); cnfe != nil {
			return Value{}, &Exception{Object: cnfe}
		}
		if !isNotFound(err) {
			return Value{}, err
		}
		if orNull {
			return Null, nil
		}
		return Value{}, t.Throw("java/lang/ClassNotFoundException", s)
	}
	m, err := t.vm.mirror(t, c)
	return Ref(m), err
}

// defineClass1 implements ClassLoader.defineClass1(String name, byte[] b,
// int off, int len, ProtectionDomain pd, String source).
func defineClass1(t *Thread, a []Value) (Value, error) {
	b, off, n := a[2].r, int(int32(a[3].n)), int(int32(a[4].n))
	if b == nil {
		return Value{}, t.Throw("java/lang/NullPointerException", "")
	}
	data := b.Bytes()
	if off < 0 || n < 0 || off > len(data) || n > len(data)-off {
		return Value{}, t.Throw("java/lang/ArrayIndexOutOfBoundsException", "")
	}
	name := ""
	if a[1].r != nil {
		var ok bool
		if name, ok = binaryName(t.vm.GoString(a[1].r)); !ok || strings.HasPrefix(name, "[") {
			return Value{}, t.Throw("java/lang/NoClassDefFoundError", "IllegalName: "+t.vm.GoString(a[1].r))
		}
	}
	buf := make([]byte, n)
	for i, v := range data[off : off+n] {
		buf[i] = byte(v)
	}
	c, err := t.vm.loaderFor(a[0].r).defineRecorded(t, name, buf)
	if err != nil {
		return Value{}, err
	}
	m, err := t.vm.mirror(t, c)
	return Ref(m), err
}
