// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package harmony

import (
	"bufio"
	"bytes"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

var strictUnary = map[string]func(float64) float64{
	"sin": fdSin, "cos": fdCos, "tan": fdTan, "asin": fdAsin, "acos": fdAcos,
	"atan": fdAtan, "exp": fdExp, "log": fdLog, "log10": fdLog10,
	"log1p": fdLog1p, "expm1": fdExpm1, "sinh": fdSinh, "cosh": fdCosh,
	"tanh": fdTanh, "cbrt": fdCbrt, "sqrt": math.Sqrt, "ceil": math.Ceil,
	"floor": math.Floor, "rint": math.RoundToEven,
}

var strictBinary = map[string]func(float64, float64) float64{
	"atan2": fdAtan2, "hypot": fdHypot, "pow": fdPow, "IEEEremainder": fdRemainder,
}

// TestStrictMath compares the fdlibm port with JDK 8's StrictMath, as
// recorded by testdata/strictmath/gen.sh. Results must be identical,
// except that any NaN matches any NaN.
func TestStrictMath(t *testing.T) {
	data, err := os.ReadFile("testdata/strictmath/expected.txt")
	if err != nil {
		t.Fatal(err)
	}
	bits := func(s string) float64 {
		u, err := strconv.ParseUint(s, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		return math.Float64frombits(u)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	n, bad := 0, 0
	for sc.Scan() {
		w := strings.Fields(sc.Text())
		if len(w) != 4 {
			t.Fatalf("bad line %q", sc.Text())
		}
		x, y, want := bits(w[1]), bits(w[2]), bits(w[3])
		var got float64
		if fn := strictUnary[w[0]]; fn != nil {
			got = fn(x)
		} else if fn := strictBinary[w[0]]; fn != nil {
			got = fn(x, y)
		} else {
			t.Fatalf("unknown function %q", w[0])
		}
		n++
		if math.IsNaN(got) && math.IsNaN(want) || math.Float64bits(got) == math.Float64bits(want) {
			continue
		}
		if bad++; bad <= 40 {
			t.Errorf("%s(%v, %v) = %v (%#x), want %v (%#x)", w[0], x, y, got, math.Float64bits(got), want, math.Float64bits(want))
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if bad > 0 {
		t.Errorf("%d of %d results differ", bad, n)
	}
}
