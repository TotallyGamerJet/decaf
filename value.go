// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import "math"

// A Value is a Java value: one local variable or operand stack slot. It
// holds either a primitive value or a reference, and does not record which:
// as in the JVM itself, the type comes from the method descriptor or field
// type. The zero Value is int 0, and also the null reference.
//
// long and double values take two slots in local variables and on the
// operand stack (JVMS §2.6.1); in a Value they are whole, and arguments
// passed from Go take one Value each.
type Value struct {
	n int64
	r *Object
}

// Int returns a Value holding an int. byte, char, short and boolean values
// are ints too (JVMS §2.11.1).
func Int(v int32) Value { return Value{n: int64(v)} }

// Long returns a Value holding a long.
func Long(v int64) Value { return Value{n: v} }

// Float returns a Value holding a float.
func Float(v float32) Value { return Value{n: int64(math.Float32bits(v))} }

// Double returns a Value holding a double.
func Double(v float64) Value { return Value{n: int64(math.Float64bits(v))} }

// Bool returns a Value holding a boolean, which Java stores as int 1 or 0.
func Bool(v bool) Value {
	if v {
		return Value{n: 1}
	}
	return Value{}
}

// Ref returns a Value holding a reference, which may be nil.
func Ref(o *Object) Value { return Value{r: o} }

// Null is the null reference.
var Null = Value{}

// Int returns the value as an int.
func (v Value) Int() int32 { return int32(v.n) }

// Long returns the value as a long.
func (v Value) Long() int64 { return v.n }

// Float returns the value as a float.
func (v Value) Float() float32 { return math.Float32frombits(uint32(v.n)) }

// Double returns the value as a double.
func (v Value) Double() float64 { return math.Float64frombits(uint64(v.n)) }

// Bool returns the value as a boolean: any int other than 0 is true.
func (v Value) Bool() bool { return int32(v.n) != 0 }

// Ref returns the value as a reference.
func (v Value) Ref() *Object { return v.r }

// IsNull reports whether the value is the null reference.
func (v Value) IsNull() bool { return v.r == nil }
