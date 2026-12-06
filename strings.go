// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

// Java strings are instances of java.lang.String from the class library.
// The VM makes them for string constants and reads them for messages and
// for Go callers, so it relies on how Java 6 era libraries (OpenJDK 6, GNU
// Classpath, phoneME) all lay String out: a char[] field named value, and
// int fields offset and count giving the part of it in use. A library
// without offset and count (such as OpenJDK 7u6 and later) also works: the
// whole array is the string.

// stringClass returns java.lang.String, loading and initializing it.
func (t *Thread) stringClass() (*Class, error) {
	vm := t.vm
	if c := vm.stringCls.Load(); c != nil {
		return c, nil
	}
	c, err := vm.boot.load(t, "java/lang/String")
	if err != nil {
		return nil, vm.missingCore("java/lang/String", err)
	}
	if c.stringSlot.value < 0 {
		return nil, vm.missingCore("java/lang/String.value", nil)
	}
	if err := c.initialize(t); err != nil {
		return nil, err
	}
	vm.stringCls.Store(c)
	return c, nil
}

// NewString makes a Java string holding s. Lone surrogates kept in s as
// WTF-8 (as this package decodes them from class files) become the
// surrogate chars they stand for.
func (t *Thread) NewString(s string) (*Object, error) {
	return t.newStringUTF16(stringToUTF16(s))
}

func (t *Thread) newStringUTF16(chars []uint16) (*Object, error) {
	c, err := t.stringClass()
	if err != nil {
		return nil, err
	}
	charArray := t.vm.primitive('C').arrayOf()
	arr, err := t.newArray(charArray, len(chars))
	if err != nil {
		return nil, err
	}
	copy(arr.data.([]uint16), chars)
	o, err := t.newObject(c)
	if err != nil {
		return nil, err
	}
	o.fields[c.stringSlot.value] = Ref(arr)
	if c.stringSlot.count >= 0 {
		o.fields[c.stringSlot.count] = Int(int32(len(chars)))
	}
	return o, nil
}

// stringChars returns the chars of a Java string, or nil if o is not one.
func (vm *VM) stringChars(o *Object) []uint16 {
	if o == nil {
		return nil
	}
	c := o.class
	if c.name != "java/lang/String" || c.loader != vm.boot || c.stringSlot.value < 0 {
		return nil
	}
	arr := o.fields[c.stringSlot.value].r
	if arr == nil {
		return nil
	}
	chars, _ := arr.data.([]uint16)
	off, n := 0, len(chars)
	if c.stringSlot.offset >= 0 {
		off = int(o.fields[c.stringSlot.offset].n)
	}
	if c.stringSlot.count >= 0 {
		n = int(o.fields[c.stringSlot.count].n)
	}
	if off < 0 || n < 0 || off+n > len(chars) {
		return nil
	}
	return chars[off : off+n]
}

// GoString returns the contents of a Java string, with lone surrogates
// kept as WTF-8. It returns "" for null and for objects that are not
// strings.
func (vm *VM) GoString(o *Object) string {
	return utf16ToString(vm.stringChars(o))
}

// intern returns the canonical string for s (String.intern and string
// constants, JVMS §5.1).
func (vm *VM) intern(t *Thread, s string) (*Object, error) {
	vm.internMu.Lock()
	o := vm.interned[s]
	vm.internMu.Unlock()
	if o != nil {
		return o, nil
	}
	o, err := t.NewString(s)
	if err != nil {
		return nil, err
	}
	vm.internMu.Lock()
	defer vm.internMu.Unlock()
	if old := vm.interned[s]; old != nil {
		return old, nil
	}
	vm.interned[s] = o
	return o, nil
}

// mirror returns the java.lang.Class object for c, making it the first time.
func (vm *VM) mirror(t *Thread, c *Class) (*Object, error) {
	if m := c.mirror.Load(); m != nil {
		return m, nil
	}
	cc := vm.classCls.Load()
	if cc == nil {
		var err error
		if cc, err = vm.boot.load(t, "java/lang/Class"); err != nil {
			return nil, vm.missingCore("java/lang/Class", err)
		}
		if err := cc.link(t); err != nil {
			return nil, err
		}
		vm.classCls.Store(cc)
	}
	o, err := t.newObject(cc)
	if err != nil {
		return nil, err
	}
	o.data = c
	if c.mirror.CompareAndSwap(nil, o) {
		return o, nil
	}
	return c.mirror.Load(), nil
}

// classOfMirror returns the class a java.lang.Class object stands for, or
// nil.
func (vm *VM) classOfMirror(o *Object) *Class {
	if o == nil || o.class != vm.classCls.Load() {
		return nil
	}
	c, _ := o.data.(*Class)
	return c
}

// Mirror returns the java.lang.Class object of the class.
func (c *Class) Mirror(t *Thread) (*Object, error) { return c.vm.mirror(t, c) }

// ClassOf returns the class a java.lang.Class object stands for, or nil if
// o is not a Class object.
func (vm *VM) ClassOf(o *Object) *Class { return vm.classOfMirror(o) }
