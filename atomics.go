// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"runtime"
	"sync"
	"weak"
)

// The natives of org.apache.harmony.kernel.vm.Objects, on which the class
// library's sun.misc.Unsafe and java.util.concurrent build. A field
// "offset" is the field's slot in the object; an array "offset" is the
// element index (base 0, scale 1). Each access holds the lock volatile
// accesses to the object use, so that it is atomic with respect to them.

// slotAccess returns the lock guarding o's slot off, and functions reading
// and writing the slot.
func (t *Thread) slotAccess(o *Object, off int64) (*sync.Mutex, func() Value, func(Value), error) {
	if o == nil {
		return nil, nil, nil, t.Throw("java/lang/NullPointerException", "")
	}
	if o.class.elem != nil {
		if off < 0 || off >= int64(o.Len()) {
			return nil, nil, nil, t.Throw("java/lang/ArrayIndexOutOfBoundsException", "")
		}
		i := int(off)
		return t.vm.volatileLock(o), func() Value { return arrayLoad(o, i) }, func(v Value) { arrayStore(o, i, v) }, nil
	}
	if off < 0 || off >= int64(len(o.fields)) {
		return nil, nil, nil, t.Throw("java/lang/IllegalArgumentException", "invalid field offset")
	}
	return t.vm.volatileLock(o), func() Value { return o.fields[off] }, func(v Value) { o.fields[off] = v }, nil
}

func (vm *VM) registerObjects(reg func(class, name, desc string, fn NativeFunc)) {
	const objects = "org/apache/harmony/kernel/vm/Objects"
	reg(objects, "getFieldOffset", "(Ljava/lang/reflect/Field;)J", func(t *Thread, a []Value) (Value, error) {
		if a[1].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		f, _ := a[1].r.data.(*Field)
		if f == nil || f.IsStatic() {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "not an instance field")
		}
		return Long(int64(f.slot)), nil
	})
	cas := func(same func(a, b Value) bool) NativeFunc {
		return func(t *Thread, a []Value) (Value, error) {
			mu, get, set, err := t.slotAccess(a[1].r, a[2].n)
			if err != nil {
				return Value{}, err
			}
			mu.Lock()
			defer mu.Unlock()
			if !same(get(), a[3]) {
				return Bool(false), nil
			}
			set(a[4])
			return Bool(true), nil
		}
	}
	reg(objects, "compareAndSwapInt", "(Ljava/lang/Object;JII)Z", cas(func(a, b Value) bool { return a.Int() == b.Int() }))
	reg(objects, "compareAndSwapLong", "(Ljava/lang/Object;JJJ)Z", cas(func(a, b Value) bool { return a.n == b.n }))
	reg(objects, "compareAndSwapObject", "(Ljava/lang/Object;JLjava/lang/Object;Ljava/lang/Object;)Z",
		cas(func(a, b Value) bool { return a.r == b.r }))
	get := func(t *Thread, a []Value) (Value, error) {
		mu, get, _, err := t.slotAccess(a[1].r, a[2].n)
		if err != nil {
			return Value{}, err
		}
		mu.Lock()
		defer mu.Unlock()
		return get(), nil
	}
	put := func(t *Thread, a []Value) (Value, error) {
		mu, _, set, err := t.slotAccess(a[1].r, a[2].n)
		if err != nil {
			return Value{}, err
		}
		mu.Lock()
		defer mu.Unlock()
		set(a[3])
		return Value{}, nil
	}
	for _, kind := range []struct{ name, desc string }{{"Int", "I"}, {"Long", "J"}, {"Object", "Ljava/lang/Object;"}} {
		reg(objects, "get"+kind.name+"Volatile", "(Ljava/lang/Object;J)"+kind.desc, get)
		reg(objects, "put"+kind.name+"Volatile", "(Ljava/lang/Object;J"+kind.desc+")V", put)
	}
	reg(objects, "getLong", "(Ljava/lang/Object;J)J", get)
	reg(objects, "putLong", "(Ljava/lang/Object;JJ)V", put)
}

// A weakRef is the native peer of a weak or phantom java.lang.ref.Reference:
// it holds the referent through a Go weak pointer.
type weakRef struct {
	mu       sync.Mutex
	referent weak.Pointer[Object]
	cleared  bool
}

func (r *weakRef) get() *Object {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cleared {
		return nil
	}
	return r.referent.Value()
}

func (vm *VM) registerReferences(reg func(class, name, desc string, fn NativeFunc)) {
	const ref = "java/lang/ref/Reference"
	reg(ref, "init0", "(Ljava/lang/Object;Z)V", func(t *Thread, a []Value) (Value, error) {
		self, referent := a[0].r, a[1].r
		if referent == nil {
			return Value{}, nil
		}
		self.data = &weakRef{referent: weak.Make(referent)}
		if a[2].Bool() {
			// Once the referent is collected, enqueue the reference if it
			// is still reachable itself, as the JDK only enqueues reachable
			// references.
			vm := t.vm
			runtime.AddCleanup(referent, func(r weak.Pointer[Object]) {
				go vm.enqueueCleared(r)
			}, weak.Make(self))
		}
		return Value{}, nil
	})
	reg(ref, "get0", "()Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		r, _ := a[0].r.data.(*weakRef)
		if r == nil {
			return Null, nil
		}
		return Ref(r.get()), nil
	})
	reg(ref, "clear0", "()V", func(t *Thread, a []Value) (Value, error) {
		if r, _ := a[0].r.data.(*weakRef); r != nil {
			r.mu.Lock()
			r.cleared = true
			r.mu.Unlock()
		}
		return Value{}, nil
	})
}

// enqueueCleared calls Reference.enqueueCleared on a reference whose
// referent has been collected, on a thread of its own.
func (vm *VM) enqueueCleared(r weak.Pointer[Object]) {
	self := r.Value()
	if self == nil || vm.closed.Load() {
		return
	}
	vm.Do(context.Background(), func(t *Thread) error { //nolint:errcheck // nobody to report to
		m := self.class.lookupMethod("enqueueCleared", "()V")
		if m == nil || m.IsStatic() {
			return nil
		}
		_, err := t.invoke(m, []Value{Ref(self)})
		return err
	})
}
