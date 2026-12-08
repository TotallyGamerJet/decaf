// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"sync/atomic"
)

// An rcpEntry caches the resolution of one constant-pool entry (JVMS
// §5.4.3). Resolution is lazy: it happens the first time an instruction uses
// the entry. A failure is cached too, so that every later use fails with
// the same error.
type rcpEntry struct {
	p atomic.Pointer[resolved]
}

type resolved struct {
	class  *Class
	field  *Field
	method *Method
	str    *Object
	err    *linkError

	// site caches the method selected for the first receiver class an
	// invoke instruction using this entry saw: the call sites of most
	// entries see one class.
	site atomic.Pointer[callSite]

	// checked has a bit for each field or invoke instruction, by opcodeBit,
	// that has passed the checks resolveFieldFor or resolveInvoke make of
	// this field or method, which need not be made again.
	checked atomic.Uint32
}

// A callSite is a selection an invoke instruction made: op on an object of
// class recv calls sel.
type callSite struct {
	op   Opcode
	recv *Class
	sel  *Method
}

// opcodeBit is the bit of resolved.checked for a field or invoke opcode,
// getstatic through invokeinterface.
func opcodeBit(op Opcode) uint32 { return 1 << (op - Getstatic) }

func (c *Class) cached(idx int) *resolved {
	if idx <= 0 || idx >= len(c.rcp) {
		return nil
	}
	return c.rcp[idx].p.Load()
}

func (c *Class) store(idx int, r *resolved) *resolved {
	if c.rcp[idx].p.CompareAndSwap(nil, r) {
		return r
	}
	return c.rcp[idx].p.Load()
}

// failed caches a resolution error, unless it is not a linkage error (such
// as cancellation or a Java exception from a class loader), which is not.
func (c *Class) failed(idx int, err error) error {
	if le, ok := err.(*linkError); ok {
		return c.store(idx, &resolved{err: le}).err
	}
	return err
}

// resolveClass resolves the Class entry idx of c's constant pool.
func (c *Class) resolveClass(t *Thread, idx int) (*Class, error) {
	if r := c.cached(idx); r != nil {
		if r.err != nil {
			return nil, r.err
		}
		return r.class, nil
	}
	name, err := c.file.ConstantPool.ClassName(uint16(idx))
	if err != nil {
		return nil, linkErrorf("java/lang/VerifyError", "%v", err)
	}
	d, err := c.loader.load(t, name)
	if err != nil {
		return nil, c.failed(idx, err)
	}
	if !c.canAccessClass(d) {
		return nil, c.failed(idx, linkErrorf("java/lang/IllegalAccessError", "tried to access class %s from class %s", d.JavaName(), c.JavaName()))
	}
	return c.store(idx, &resolved{class: d}).class, nil
}

// resolveString returns the interned string of the String entry idx.
func (c *Class) resolveString(t *Thread, idx int) (*Object, error) {
	if r := c.cached(idx); r != nil {
		return r.str, nil
	}
	s, err := c.file.ConstantPool.String(uint16(idx))
	if err != nil {
		return nil, linkErrorf("java/lang/VerifyError", "%v", err)
	}
	o, err := t.vm.intern(t, s)
	if err != nil {
		return nil, err
	}
	return c.store(idx, &resolved{str: o}).str, nil
}

// resolveField resolves the Fieldref entry idx (JVMS §5.4.3.2).
func (c *Class) resolveField(t *Thread, idx int) (*Field, error) {
	if r := c.cached(idx); r != nil {
		if r.err != nil {
			return nil, r.err
		}
		return r.field, nil
	}
	ref, err := c.file.ConstantPool.MemberRef(uint16(idx), TagFieldref)
	if err != nil {
		return nil, linkErrorf("java/lang/VerifyError", "%v", err)
	}
	k := c.file.ConstantPool[idx]
	d, err := c.resolveClass(t, int(k.Index1))
	if err != nil {
		return nil, err
	}
	f := d.lookupField(ref.Name, ref.Descriptor)
	if f == nil {
		return nil, c.failed(idx, linkErrorf("java/lang/NoSuchFieldError", "%s", ref.Name))
	}
	if !c.canAccessMember(f.class, f.flags) {
		return nil, c.failed(idx, linkErrorf("java/lang/IllegalAccessError", "tried to access field %s.%s from class %s",
			f.class.JavaName(), f.name, c.JavaName()))
	}
	if err := t.vm.constraints.add(f.desc, c.loader, f.class.loader); err != nil {
		return nil, c.failed(idx, err)
	}
	return c.store(idx, &resolved{field: f}).field, nil
}

// lookupField finds a field in c, its superinterfaces and its superclasses,
// in that order (JVMS §5.4.3.2).
func (c *Class) lookupField(name, desc string) *Field {
	if f := c.DeclaredField(name, desc); f != nil {
		return f
	}
	for _, i := range c.interfaces {
		if f := i.lookupField(name, desc); f != nil {
			return f
		}
	}
	if c.super != nil {
		return c.super.lookupField(name, desc)
	}
	return nil
}

// LookupField finds the field a reference to c.name:desc resolves to,
// searching superinterfaces and superclasses as the JVM does.
func (c *Class) LookupField(name, desc string) *Field { return c.lookupField(name, desc) }

// resolveMethod resolves the Methodref or InterfaceMethodref entry idx
// (JVMS §5.4.3.3, §5.4.3.4).
func (c *Class) resolveMethod(t *Thread, idx int) (*Method, error) {
	if r := c.cached(idx); r != nil {
		if r.err != nil {
			return nil, r.err
		}
		return r.method, nil
	}
	cp := c.file.ConstantPool
	k := cp[idx]
	ref, err := cp.MemberRef(uint16(idx), k.Tag)
	if err != nil {
		return nil, linkErrorf("java/lang/VerifyError", "%v", err)
	}
	d, err := c.resolveClass(t, int(k.Index1))
	if err != nil {
		return nil, err
	}
	var m *Method
	if k.Tag == TagInterfaceMethodref {
		if !d.IsInterface() {
			return nil, c.failed(idx, linkErrorf("java/lang/IncompatibleClassChangeError", "Found class %s, but interface was expected", d.JavaName()))
		}
		m = d.lookupInterfaceMethod(ref.Name, ref.Descriptor)
	} else {
		if d.IsInterface() {
			return nil, c.failed(idx, linkErrorf("java/lang/IncompatibleClassChangeError", "Found interface %s, but class was expected", d.JavaName()))
		}
		m = d.lookupMethod(ref.Name, ref.Descriptor)
		if m != nil && m.flags.Has(AccAbstract) && !d.flags.Has(AccAbstract) {
			return nil, c.failed(idx, linkErrorf("java/lang/AbstractMethodError", "%s.%s%s", d.JavaName(), ref.Name, ref.Descriptor))
		}
	}
	if m == nil {
		return nil, c.failed(idx, linkErrorf("java/lang/NoSuchMethodError", "%s.%s%s", d.JavaName(), ref.Name, ref.Descriptor))
	}
	if !c.canAccessMember(m.class, m.flags) {
		return nil, c.failed(idx, linkErrorf("java/lang/IllegalAccessError", "tried to access method %s.%s%s from class %s",
			m.class.JavaName(), m.name, m.desc, c.JavaName()))
	}
	if err := t.vm.methodConstraints(m.desc, c.loader, m.class.loader); err != nil {
		return nil, c.failed(idx, err)
	}
	return c.store(idx, &resolved{method: m}).method, nil
}

// lookupMethod finds a method in a class and its superclasses, then in its
// superinterfaces (JVMS §5.4.3.3).
func (c *Class) lookupMethod(name, desc string) *Method {
	for s := c; s != nil; s = s.super {
		if m := s.DeclaredMethod(name, desc); m != nil {
			return m
		}
	}
	return c.lookupSuperinterfaceMethod(name, desc)
}

func (c *Class) lookupSuperinterfaceMethod(name, desc string) *Method {
	for s := c; s != nil; s = s.super {
		for _, i := range s.interfaces {
			if m := i.lookupInterfaceMethod(name, desc); m != nil {
				return m
			}
		}
	}
	return nil
}

// lookupInterfaceMethod finds a method in an interface, its superinterfaces
// and java.lang.Object (JVMS §5.4.3.4).
func (c *Class) lookupInterfaceMethod(name, desc string) *Method {
	if m := c.DeclaredMethod(name, desc); m != nil {
		return m
	}
	for _, i := range c.interfaces {
		if m := i.lookupInterfaceMethod(name, desc); m != nil {
			return m
		}
	}
	if c.IsInterface() && c.vm.objectClass != nil {
		if m := c.vm.objectClass.DeclaredMethod(name, desc); m != nil && !m.IsStatic() {
			return m
		}
	}
	return nil
}

// LookupMethod finds the method a reference to c.name+desc resolves to,
// searching superclasses and superinterfaces as the JVM does.
func (c *Class) LookupMethod(name, desc string) *Method {
	if c.IsInterface() {
		return c.lookupInterfaceMethod(name, desc)
	}
	return c.lookupMethod(name, desc)
}

// canAccessMember reports whether code in c may access a member of class
// d with the given flags (JVMS §5.4.4). The extra rule for protected
// instance members, which depends on the object accessed, is checked by the
// verifier.
func (c *Class) canAccessMember(d *Class, flags AccessFlags) bool {
	switch {
	case flags.Has(AccPublic):
		return true
	case flags.Has(AccPrivate):
		return c == d
	case flags.Has(AccProtected):
		if c.samePackage(d) {
			return true
		}
		for s := c; s != nil; s = s.super {
			if s == d {
				return true
			}
		}
		return false
	}
	return c.samePackage(d)
}

// overrides reports whether instance method mc overrides ma, which
// includes being ma (JVMS §5.4.5 as clarified in Java SE 8).
func overrides(mc, ma *Method) bool {
	if mc == ma {
		return true
	}
	if mc.name != ma.name || mc.desc != ma.desc || mc.flags.Has(AccPrivate) || mc.IsStatic() || ma.flags.Has(AccPrivate) {
		return false
	}
	if !mc.class.isSuperclassChain(ma.class) {
		return false
	}
	if ma.flags&(AccPublic|AccProtected) != 0 || mc.class.samePackage(ma.class) {
		return true
	}
	// Transitively, through a method in between that ma's package can see.
	for b := mc.class.super; b != nil && b != ma.class; b = b.super {
		if mb := b.DeclaredMethod(mc.name, mc.desc); mb != nil && mb != mc && overrides(mc, mb) && overrides(mb, ma) {
			return true
		}
	}
	return false
}

// isSuperclassChain reports whether d is c or one of its superclasses.
func (c *Class) isSuperclassChain(d *Class) bool {
	for s := c; s != nil; s = s.super {
		if s == d {
			return true
		}
	}
	return false
}

// selectVirtual selects the method invokevirtual calls on an object of
// class c for the resolved method m (JVMS §5.4.6 as clarified in Java SE
// 8). It returns nil if no method is selected or the one selected is
// abstract, which is an AbstractMethodError.
func (c *Class) selectVirtual(m *Method) *Method {
	if m.flags.Has(AccPrivate) || m.flags.Has(AccFinal) && !m.class.IsInterface() {
		return m
	}
	if sel, ok := c.selected.Load(m); ok {
		return sel.(*Method)
	}
	var sel *Method
	start := c
	if c.elem != nil || c.IsInterface() {
		start = c.vm.objectClass
	}
	for s := start; s != nil; s = s.super {
		if dm := s.DeclaredMethod(m.name, m.desc); dm != nil && !dm.IsStatic() &&
			(m.class.IsInterface() && !dm.flags.Has(AccPrivate) || overrides(dm, m)) {
			sel = dm
			break
		}
	}
	if sel != nil && sel.flags.Has(AccAbstract) {
		sel = nil
	}
	c.selected.Store(m, sel)
	return sel
}

// selectInterface selects the method invokeinterface calls on an object of
// class c (the invokeinterface description of JVMS SE 6): the first
// instance method with the same name and descriptor in c or its
// superclasses.
func (c *Class) selectInterface(m *Method) *Method {
	start := c
	if c.elem != nil {
		start = c.vm.objectClass
	}
	for s := start; s != nil; s = s.super {
		if dm := s.DeclaredMethod(m.name, m.desc); dm != nil && !dm.IsStatic() {
			return dm
		}
	}
	return nil
}

// selectSpecial selects the method invokespecial calls from class c for
// the resolved method m (the invokespecial description of JVMS SE 6).
func (c *Class) selectSpecial(m *Method) *Method {
	if !c.flags.Has(AccSuper) || m.name == "<init>" || m.flags.Has(AccPrivate) ||
		c.super == nil || m.class == c || !c.super.isSuperclassChain(m.class) {
		return m
	}
	for s := c.super; s != nil; s = s.super {
		if dm := s.DeclaredMethod(m.name, m.desc); dm != nil && !dm.IsStatic() {
			return dm
		}
	}
	return nil
}
