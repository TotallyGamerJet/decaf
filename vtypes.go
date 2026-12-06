// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"fmt"
	"slices"
	"strings"
)

// vkind is the kind of a verification type (JVMS §4.10.1.2).
type vkind uint8

const (
	vTop vkind = iota // unusable, or the second slot of a long or double
	vInt              // int, and boolean, byte, char and short
	vFloat
	vLong       // the first slot of a long; the second is vTop
	vDouble     // the first slot of a double; the second is vTop
	vNull       // the null reference
	vUninitThis // this in a constructor before the superclass constructor ran
	vUninit     // an object made by the new at off, before its constructor ran
	vRef        // an initialized reference of class or array type name
	vRetAddr    // a return address of the subroutine at off (type inference only)
)

// A vtype is a verification type: one local variable or operand stack slot.
type vtype struct {
	k    vkind
	off  int    // vUninit: offset of the new; vRetAddr: start of the subroutine
	name string // vRef: binary name in internal form or array descriptor
}

var (
	tTop       = vtype{k: vTop}
	tInt       = vtype{k: vInt}
	tFloat     = vtype{k: vFloat}
	tLong      = vtype{k: vLong}
	tDouble    = vtype{k: vDouble}
	tNull      = vtype{k: vNull}
	tObject    = vtype{k: vRef, name: "java/lang/Object"}
	tString    = vtype{k: vRef, name: "java/lang/String"}
	tClass     = vtype{k: vRef, name: "java/lang/Class"}
	tThrowable = vtype{k: vRef, name: "java/lang/Throwable"}
)

func refType(name string) vtype { return vtype{k: vRef, name: name} }

// size is the number of slots a value of the type takes.
func (v vtype) size() int {
	if v.k == vLong || v.k == vDouble {
		return 2
	}
	return 1
}

// isReference reports whether the type is a reference, initialized or not.
func (v vtype) isReference() bool {
	return v.k == vNull || v.k == vUninitThis || v.k == vUninit || v.k == vRef
}

func (v vtype) String() string {
	switch v.k {
	case vTop:
		return "top"
	case vInt:
		return "int"
	case vFloat:
		return "float"
	case vLong:
		return "long"
	case vDouble:
		return "double"
	case vNull:
		return "null"
	case vUninitThis:
		return "uninitializedThis"
	case vUninit:
		return fmt.Sprintf("uninitialized(%d)", v.off)
	case vRef:
		return "'" + v.name + "'"
	case vRetAddr:
		return fmt.Sprintf("returnAddress(%d)", v.off)
	}
	return "?"
}

// typeOf returns the verification type of a field type, as it is on the
// operand stack: boolean, byte, char and short are int there.
func typeOf(t FieldType) vtype {
	switch t.Kind() {
	case 'Z', 'B', 'C', 'S', 'I':
		return tInt
	case 'F':
		return tFloat
	case 'J':
		return tLong
	case 'D':
		return tDouble
	case 'L', '[':
		return refType(t.ClassName())
	}
	return tTop
}

// elemDesc returns the descriptor of the elements of an array type name.
func elemDesc(array string) FieldType { return FieldType(array).Elem() }

// arrayOfName returns the name of the array class with elements of the
// class or array name.
func arrayOfName(name string) string {
	if strings.HasPrefix(name, "[") {
		return "[" + name
	}
	return "[L" + name + ";"
}

// A vframe is the type state before an instruction: the types of the local
// variables and of the operand stack, bottom first, one entry per slot, and
// whether this is still uninitialized in a constructor (flagThisUninit).
type vframe struct {
	locals     []vtype
	stack      []vtype
	thisUninit bool
}

func (f *vframe) clone() *vframe {
	return &vframe{locals: slices.Clone(f.locals), stack: slices.Clone(f.stack), thisUninit: f.thisUninit}
}

// setLocal stores a value in local i, which must have room for it. A value
// that took the slot before as the second half of a long or double is lost.
func (f *vframe) setLocal(i int, v vtype) {
	if i > 0 && (f.locals[i-1].k == vLong || f.locals[i-1].k == vDouble) {
		f.locals[i-1] = tTop
	}
	f.locals[i] = v
	if v.size() == 2 {
		f.locals[i+1] = tTop
	}
}

// replace replaces every occurrence of one type with another, as the
// constructor call of an uninitialized object does.
func (f *vframe) replace(old, new vtype) {
	for i, v := range f.locals {
		if v == old {
			f.locals[i] = new
		}
	}
	for i, v := range f.stack {
		if v == old {
			f.stack[i] = new
		}
	}
}

// whole reports whether stack slots [lo, hi) hold whole values: neither end
// splits a long or double.
func (f *vframe) whole(lo, hi int) bool {
	if lo < 0 || hi > len(f.stack) || lo >= hi {
		return false
	}
	if lo > 0 && f.stack[lo].k == vTop && f.stack[lo-1].size() == 2 {
		return false // starts at the second half of a long
	}
	return f.stack[hi-1].size() != 2 // a long's first slot cannot end it
}

// cat1 reports whether stack slot i, counted from the top (1 is the top),
// holds a whole category 1 value.
func (f *vframe) cat1(i int) bool {
	n := len(f.stack)
	return f.whole(n-i, n-i+1)
}
