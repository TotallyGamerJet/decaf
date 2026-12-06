// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"math"

	"github.com/TotallyGamerJet/decaf"
)

// registerMath installs the natives of java.lang.Math and StrictMath.
// Both use the fdlibm port, so results are the same on every platform
// and match a JDK's StrictMath bit for bit; Math may be less exact than
// that, but nothing requires it to be.
func (l *library) registerMath(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	unary := map[string]func(float64) float64{
		"sin": fdSin, "cos": fdCos, "tan": fdTan,
		"asin": fdAsin, "acos": fdAcos, "atan": fdAtan,
		"exp": fdExp, "log": fdLog, "log10": fdLog10,
		"log1p": fdLog1p, "expm1": fdExpm1,
		"sinh": fdSinh, "cosh": fdCosh, "tanh": fdTanh,
		"cbrt": fdCbrt,
		// These are exact in IEEE arithmetic, so Go's are the same.
		"sqrt": math.Sqrt, "ceil": math.Ceil, "floor": math.Floor,
		"rint": math.RoundToEven,
	}
	binary := map[string]func(float64, float64) float64{
		"atan2": fdAtan2, "hypot": fdHypot, "pow": fdPow,
		"IEEEremainder": fdRemainder,
		"nextafter":     nextafter,
	}
	for _, class := range []string{"java/lang/Math", "java/lang/StrictMath"} {
		for name, f := range unary {
			reg(class, name, "(D)D", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
				return decaf.Double(f(a[0].Double())), nil
			})
		}
		for name, f := range binary {
			reg(class, name, "(DD)D", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
				return decaf.Double(f(a[0].Double(), a[1].Double())), nil
			})
		}
		reg(class, "nextafterf", "(FF)F", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
			x, y := a[0].Float(), a[1].Float()
			if x == y {
				return decaf.Float(y), nil
			}
			return decaf.Float(math.Nextafter32(x, y)), nil
		})
	}
}

// nextafter is C's nextafter, which returns y when x == y.
func nextafter(x, y float64) float64 {
	if x == y {
		return y
	}
	return math.Nextafter(x, y)
}
