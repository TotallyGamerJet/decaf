// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"sync"
)

// Object sizes for allocation accounting. They approximate what the Go
// runtime uses; the limit is on what Java code asks for, not on the heap.
const (
	objectHeaderSize = 64
	valueSize        = 16
)

// account charges size bytes to the VM's allocation budget.
func (t *Thread) account(size int64) error {
	vm := t.vm
	if vm.limits.MaxAllocation <= 0 {
		return nil
	}
	if n := vm.allocated.Add(size); n > vm.limits.MaxAllocation && t.reserve == 0 {
		return linkErrorf("java/lang/OutOfMemoryError", "Java heap space")
	}
	return nil
}

// newObject allocates an instance of c with every field at its default
// value (JVMS §2.17.6). It does not run a constructor.
func (t *Thread) newObject(c *Class) (*Object, error) {
	if err := t.account(objectHeaderSize + valueSize*int64(c.numFields)); err != nil {
		return nil, err
	}
	o := &Object{class: c}
	if c.numFields > 0 {
		o.fields = make([]Value, c.numFields)
	}
	return o, nil
}

// newArray allocates an array of class c with n elements.
func (t *Thread) newArray(c *Class, n int) (*Object, error) {
	if n < 0 {
		return nil, t.newThrowable("java/lang/NegativeArraySizeException", "")
	}
	if n > t.vm.limits.MaxArrayLength {
		return nil, linkErrorf("java/lang/OutOfMemoryError", "Requested array size exceeds VM limit")
	}
	if err := t.account(objectHeaderSize + arrayElemSize(c.elem.desc)*int64(n)); err != nil {
		return nil, err
	}
	return &Object{class: c, data: newArrayData(c.elem.desc, n)}, nil
}

// newMultiArray allocates the nested arrays of multianewarray. Every count
// is checked before anything is allocated.
func (t *Thread) newMultiArray(c *Class, dims []int) (*Object, error) {
	for _, n := range dims {
		if n < 0 {
			return nil, t.newThrowable("java/lang/NegativeArraySizeException", "")
		}
	}
	return t.fillMultiArray(c, dims)
}

func (t *Thread) fillMultiArray(c *Class, dims []int) (*Object, error) {
	a, err := t.newArray(c, dims[0])
	if err != nil {
		return nil, err
	}
	if len(dims) > 1 {
		elems := a.data.([]*Object)
		for i := range elems {
			if elems[i], err = t.fillMultiArray(c.elem, dims[1:]); err != nil {
				return nil, err
			}
		}
	}
	return a, nil
}

// volatileLocks guard volatile fields. A volatile read or write takes the
// lock of its stripe, which gives the ordering the Java memory model
// requires of volatile accesses (JLS §17.4) without unsafe atomic access
// to a two-word Value.
type volatileLocks [64]sync.Mutex

func (vm *VM) volatileLock(o *Object) *sync.Mutex {
	return &vm.vlocks[uint32(o.identityHash(vm))%uint32(len(vm.vlocks))]
}

func (o *Object) getField(f *Field) Value {
	if f.flags.Has(AccVolatile) {
		mu := o.class.vm.volatileLock(o)
		mu.Lock()
		v := o.fields[f.slot]
		mu.Unlock()
		return v
	}
	return o.fields[f.slot]
}

func (o *Object) putField(f *Field, v Value) {
	if f.flags.Has(AccVolatile) {
		mu := o.class.vm.volatileLock(o)
		mu.Lock()
		o.fields[f.slot] = v
		mu.Unlock()
		return
	}
	o.fields[f.slot] = v
}

func (c *Class) getStatic(f *Field) Value {
	if f.flags.Has(AccVolatile) {
		f.class.volMu.Lock()
		v := f.class.statics[f.slot]
		f.class.volMu.Unlock()
		return v
	}
	return f.class.statics[f.slot]
}

func (c *Class) putStatic(f *Field, v Value) {
	if f.flags.Has(AccVolatile) {
		f.class.volMu.Lock()
		f.class.statics[f.slot] = v
		f.class.volMu.Unlock()
		return
	}
	f.class.statics[f.slot] = v
}

// Get returns the value of an instance field of o. The field must be one
// of o's class or its superclasses.
func (o *Object) Get(f *Field) Value { return o.getField(f) }

// Set sets the value of an instance field of o.
func (o *Object) Set(f *Field, v Value) { o.putField(f, v) }

// GetStatic returns the value of a static field of the class. It does not
// initialize the class; VM.GetStatic does.
func (f *Field) GetStatic() Value { return f.class.getStatic(f) }

// SetStatic sets the value of a static field without initializing its
// class.
func (f *Field) SetStatic(v Value) { f.class.putStatic(f, v) }
