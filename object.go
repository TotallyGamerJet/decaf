// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"sync/atomic"
)

// An Object is a Java object or array. Java code holds Objects by
// reference; Go's garbage collector frees them once nothing refers to them.
//
// An array keeps its elements in a Go slice whose type depends on the
// component type: []int8 for byte and boolean arrays, []uint16 for char,
// []int16 for short, []int32 for int, []int64 for long, []float32 for float,
// []float64 for double and []*Object for references.
type Object struct {
	class  *Class
	fields []Value
	data   any // array elements, or a native peer
	hash   atomic.Int32
	mon    atomic.Pointer[monitor]
}

// Class returns the class of the object.
func (o *Object) Class() *Class { return o.class }

// Len returns the length of an array, or -1 for an object that is not one.
func (o *Object) Len() int {
	switch a := o.data.(type) {
	case []int8:
		return len(a)
	case []uint16:
		return len(a)
	case []int16:
		return len(a)
	case []int32:
		return len(a)
	case []int64:
		return len(a)
	case []float32:
		return len(a)
	case []float64:
		return len(a)
	case []*Object:
		return len(a)
	}
	return -1
}

// Bytes returns the elements of a byte or boolean array, or nil. The slice
// is the array itself: changes are seen by Java code.
func (o *Object) Bytes() []int8 { a, _ := o.data.([]int8); return a }

// Chars returns the elements of a char array, or nil.
func (o *Object) Chars() []uint16 { a, _ := o.data.([]uint16); return a }

// Shorts returns the elements of a short array, or nil.
func (o *Object) Shorts() []int16 { a, _ := o.data.([]int16); return a }

// Ints returns the elements of an int array, or nil.
func (o *Object) Ints() []int32 { a, _ := o.data.([]int32); return a }

// Longs returns the elements of a long array, or nil.
func (o *Object) Longs() []int64 { a, _ := o.data.([]int64); return a }

// Floats returns the elements of a float array, or nil.
func (o *Object) Floats() []float32 { a, _ := o.data.([]float32); return a }

// Doubles returns the elements of a double array, or nil.
func (o *Object) Doubles() []float64 { a, _ := o.data.([]float64); return a }

// Refs returns the elements of an array of references, or nil.
func (o *Object) Refs() []*Object { a, _ := o.data.([]*Object); return a }

// Native returns the Go value attached to the object with SetNative.
func (o *Object) Native() any {
	if o.class.IsArray() {
		return nil
	}
	return o.data
}

// SetNative attaches a Go value to an object that is not an array, for
// native methods that keep Go state for a Java object. The VM itself
// attaches values to some objects, such as instances of java.lang.Class and
// java.lang.Throwable; replacing those breaks them.
//
// SetNative does not synchronize: set the value before the object is seen
// by other threads, or guard it as the object's fields would be.
func (o *Object) SetNative(v any) {
	if !o.class.IsArray() {
		o.data = v
	}
}

// identityHash returns the identity hash code of the object (the value of
// System.identityHashCode), choosing one the first time it is asked for.
// Go does not reveal addresses, so the codes come from a per-VM generator.
func (o *Object) identityHash(vm *VM) int32 {
	if h := o.hash.Load(); h != 0 {
		return h
	}
	for {
		h := int32(vm.nextHash() & 0x7fffffff)
		if h == 0 {
			continue
		}
		if o.hash.CompareAndSwap(0, h) {
			return h
		}
		return o.hash.Load()
	}
}

// nextHash returns the next value of the VM's identity hash generator, a
// 64-bit xorshift that never yields the same value twice in a row.
func (vm *VM) nextHash() uint64 {
	for {
		old := vm.hashState.Load()
		x := old
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		if vm.hashState.CompareAndSwap(old, x) {
			return x
		}
	}
}

// arrayElemSize returns the bytes each element of an array of the type
// takes, for allocation accounting.
func arrayElemSize(elem FieldType) int64 {
	switch elem.Kind() {
	case 'B', 'Z':
		return 1
	case 'C', 'S':
		return 2
	case 'I', 'F':
		return 4
	}
	return 8
}

// newArrayData makes the backing slice for an array of n elements of the
// given component type.
func newArrayData(elem FieldType, n int) any {
	switch elem.Kind() {
	case 'B', 'Z':
		return make([]int8, n)
	case 'C':
		return make([]uint16, n)
	case 'S':
		return make([]int16, n)
	case 'I':
		return make([]int32, n)
	case 'J':
		return make([]int64, n)
	case 'F':
		return make([]float32, n)
	case 'D':
		return make([]float64, n)
	}
	return make([]*Object, n)
}

// cloneData copies the backing slice of an array.
func cloneData(data any) any {
	switch a := data.(type) {
	case []int8:
		return append([]int8(nil), a...)
	case []uint16:
		return append([]uint16(nil), a...)
	case []int16:
		return append([]int16(nil), a...)
	case []int32:
		return append([]int32(nil), a...)
	case []int64:
		return append([]int64(nil), a...)
	case []float32:
		return append([]float32(nil), a...)
	case []float64:
		return append([]float64(nil), a...)
	case []*Object:
		return append([]*Object(nil), a...)
	}
	return data
}
