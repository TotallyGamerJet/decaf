// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
)

// link verifies and prepares the class, after linking its superclass and
// superinterfaces (JVMS §2.17.3, §5.4). Preparation, which sets static
// fields to their default values, happened when the class was created.
// A class that fails verification stays unlinked and every later attempt
// fails the same way.
func (c *Class) link(t *Thread) error {
	// Every state from linked on means the class and its supertypes
	// linked, so the common case takes no locks.
	if c.file == nil || c.state.Load() >= stateLinked {
		return nil
	}
	if c.super != nil {
		if err := c.super.link(t); err != nil {
			return err
		}
	}
	for _, i := range c.interfaces {
		if err := i.link(t); err != nil {
			return err
		}
	}
	c.linkMu.Lock()
	defer c.linkMu.Unlock()
	if c.linkErr != nil {
		return c.linkErr
	}
	if c.state.Load() >= stateLinked {
		return nil
	}
	if err := c.addOverrideConstraints(); err != nil {
		c.linkErr = err
		return err
	}
	if err := c.verify(t); err != nil {
		var le *linkError
		if errors.As(err, &le) {
			c.linkErr = le
		}
		// An error that is not about the class, such as cancellation, is
		// not remembered: a later attempt links the class again.
		return err
	}
	c.state.CompareAndSwap(stateLoaded, stateLinked)
	return nil
}

// addOverrideConstraints adds the loader constraints of JVMS §5.3.4 for
// methods that override methods of superclasses defined by other loaders.
func (c *Class) addOverrideConstraints() *linkError {
	for _, m := range c.methods {
		if m.IsStatic() || m.flags.Has(AccPrivate) || m.name == "<init>" {
			continue
		}
		for s := c.super; s != nil; s = s.super {
			if s.loader == c.loader {
				continue
			}
			if sm := s.DeclaredMethod(m.name, m.desc); sm != nil && !sm.IsStatic() && !sm.flags.Has(AccPrivate) {
				if err := c.vm.methodConstraints(m.desc, c.loader, s.loader); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// methodConstraints adds loader constraints for every class named in a
// method descriptor.
func (vm *VM) methodConstraints(desc string, l1, l2 *Loader) *linkError {
	if l1 == l2 {
		return nil
	}
	md, err := ParseMethodDescriptor(desc)
	if err != nil {
		return linkErrorf("java/lang/ClassFormatError", "%v", err)
	}
	for _, p := range append(md.Params, md.Return) {
		if err := vm.constraints.add(string(p), l1, l2); err != nil {
			var le *linkError
			errors.As(err, &le)
			return le
		}
	}
	return nil
}

// initialize initializes the class if it is not yet initialized, following
// the procedure of JVMS §2.17.5.
func (c *Class) initialize(t *Thread) error {
	if c.state.Load() == stateInitialized {
		return nil
	}
	if err := c.link(t); err != nil {
		return err
	}
	// Steps 1-5: wait for another thread's initialization, or find that
	// this thread is already initializing, the class is done, or it failed.
	c.initMu.Lock()
	for {
		switch c.state.Load() {
		case stateInitialized:
			c.initMu.Unlock()
			return nil
		case stateErroneous:
			c.initMu.Unlock()
			return linkErrorf("java/lang/NoClassDefFoundError", "Could not initialize class %s", c.JavaName())
		case stateInitializing:
			if c.initThread == t {
				c.initMu.Unlock()
				return nil
			}
			c.initWait = append(c.initWait, t)
			c.initMu.Unlock()
			err := t.park(0)
			c.initMu.Lock()
			for i, w := range c.initWait {
				if w == t {
					c.initWait = append(c.initWait[:i], c.initWait[i+1:]...)
					break
				}
			}
			if err != nil && !errors.Is(err, errInterrupted) {
				c.initMu.Unlock()
				return err
			}
			continue
		}
		break
	}
	// Step 6: this thread initializes the class.
	c.state.Store(stateInitializing)
	c.initThread = t
	c.initMu.Unlock()

	err := c.runInitializers(t)

	c.initMu.Lock()
	if err == nil {
		c.state.Store(stateInitialized)
	} else {
		var ex *Exception
		if errors.As(err, &ex) || errors.As(err, new(*linkError)) {
			c.state.Store(stateErroneous)
		} else {
			// Cancellation: let a later attempt start again.
			c.state.Store(stateLinked)
		}
	}
	c.initThread = nil
	waiting := c.initWait
	c.initWait = nil
	c.initMu.Unlock()
	for _, w := range waiting {
		w.unpark()
	}
	return err
}

// runInitializers performs steps 7-11: initialize the superclass, set the
// constant values of static final fields, and run <clinit>.
func (c *Class) runInitializers(t *Thread) error {
	if !c.IsInterface() && c.super != nil {
		if err := c.super.initialize(t); err != nil {
			return err
		}
	}
	for _, f := range c.fields {
		if f.IsStatic() && f.info.ConstantValue != 0 {
			v, err := c.constantValue(t, f.info.ConstantValue)
			if err != nil {
				return err
			}
			c.statics[f.slot] = v
		}
	}
	clinit := c.DeclaredMethod("<clinit>", "()V")
	if clinit == nil {
		return nil
	}
	_, err := t.invoke(clinit, nil)
	if err == nil {
		return nil
	}
	var ex *Exception
	if !errors.As(err, &ex) {
		return err
	}
	if ex.Object.class.isSubclassOfName("java/lang/Error") {
		return err
	}
	// Step 11: wrap the exception in an ExceptionInInitializerError.
	return t.newThrowableCause("java/lang/ExceptionInInitializerError", ex.Object)
}

// constantValue returns the value of a ConstantValue entry.
func (c *Class) constantValue(t *Thread, idx uint16) (Value, error) {
	k := c.file.ConstantPool[idx]
	switch k.Tag {
	case TagInteger, TagFloat:
		return Value{n: int64(int32(uint32(k.Bits)))}, nil
	case TagLong, TagDouble:
		return Value{n: int64(k.Bits)}, nil
	case TagString:
		s, err := c.resolveString(t, int(idx))
		return Ref(s), err
	}
	return Value{}, linkErrorf("java/lang/ClassFormatError", "bad constant value %d", idx)
}
