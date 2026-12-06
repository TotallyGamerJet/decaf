// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import "math"

// Java arithmetic that Go does not do the same way. Integer +, -, *, / and %
// already agree: Go wraps on overflow, truncates division towards zero, and
// defines MinInt / -1 as MinInt with remainder 0, as Java does. Division by
// zero is checked by the interpreter before dividing.

// f2i converts as JVMS §6 f2i/d2i say: NaN becomes 0 and values out of range
// become the nearest int.
func f2i(v float64) int32 {
	switch {
	case v != v:
		return 0
	case v >= math.MaxInt32:
		return math.MaxInt32
	case v <= math.MinInt32:
		return math.MinInt32
	}
	return int32(v)
}

// f2l converts as JVMS §6 f2l/d2l say.
func f2l(v float64) int64 {
	switch {
	case v != v:
		return 0
	case v >= math.MaxInt64: // 2^63, the first double that does not fit
		return math.MaxInt64
	case v <= math.MinInt64:
		return math.MinInt64
	}
	return int64(v)
}

// fcmp compares as fcmpl/fcmpg and dcmpl/dcmpg do; nan is the result when
// either value is NaN: -1 for the l forms and 1 for the g forms.
func fcmp(a, b float64, nan int32) int32 {
	switch {
	case a > b:
		return 1
	case a == b:
		return 0
	case a < b:
		return -1
	}
	return nan
}

// d2f rounds a double to float. Values beyond the float range become
// infinities, as IEEE 754 rounding gives; the explicit check keeps that
// from depending on how the platform converts.
func d2f(v float64) float32 {
	if math.Abs(v) > math.MaxFloat32 && !math.IsInf(v, 0) {
		// Between MaxFloat32 and the halfway point to the next power of
		// two the value still rounds to MaxFloat32.
		const half = 0x1.ffffffp127
		if math.Abs(v) < half {
			return float32(math.Copysign(math.MaxFloat32, v))
		}
		return float32(math.Inf(int(math.Copysign(1, v))))
	}
	return float32(v)
}

// frem is JVMS frem: the remainder of truncating division, like C's fmod.
// The remainder of two floats is exact in double and fits in a float.
func frem(a, b float32) float32 { return float32(math.Mod(float64(a), float64(b))) }

// drem is JVMS drem.
func drem(a, b float64) float64 { return math.Mod(a, b) }
