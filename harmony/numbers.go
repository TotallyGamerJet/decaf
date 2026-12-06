// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"math"
	"math/big"
	"strconv"

	"github.com/TotallyGamerJet/decaf"
)

// The natives behind Double.parseDouble, Float.parseFloat and the
// toString methods of Double and Float.

func (l *library) registerNumbers(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	const fpp = "org/apache/harmony/luni/util/FloatingPointParser"
	// parseDblImpl and parseFltImpl return the value of the decimal digits
	// s times ten to the e, correctly rounded; the Java code has taken off
	// the sign and decimal point.
	parse := func(t *decaf.Thread, a []decaf.Value, bits int) (float64, error) {
		if a[0].IsNull() {
			return 0, t.Throw("java/lang/NullPointerException", "")
		}
		s := l.vm.GoString(a[0].Ref())
		if s == "" {
			return 0, t.Throw("java/lang/NumberFormatException", s)
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, t.Throw("java/lang/NumberFormatException", s)
			}
		}
		f, err := strconv.ParseFloat(s+"e"+strconv.Itoa(int(a[1].Int())), bits)
		if err != nil && !isRangeError(err) {
			return 0, t.Throw("java/lang/NumberFormatException", s)
		}
		return f, nil // a range error gives ±Inf or 0, as Java wants
	}
	reg(fpp, "parseDblImpl", "(Ljava/lang/String;I)D", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		f, err := parse(t, a, 64)
		return decaf.Double(f), err
	})
	reg(fpp, "parseFltImpl", "(Ljava/lang/String;I)F", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		f, err := parse(t, a, 32)
		return decaf.Float(float32(f)), err
	})

	reg("org/apache/harmony/luni/util/NumberConverter", "bigIntDigitGeneratorInstImpl", "(JIZZI)V", bigIntDigitGenerator)
}

func isRangeError(err error) bool {
	ne, ok := err.(*strconv.NumError)
	return ok && ne.Err == strconv.ErrRange
}

// bigIntDigitGenerator is NumberConverter.bigIntDigitGeneratorInstImpl:
// the free-format digit generation of NumberConverter.longDigitGenerator
// (Steele and White's algorithm) for the exponents whose numbers do not
// fit in a long, done with big integers. It stores the digits in the
// converter's uArray, their count in setCount and the exponent of the
// first in firstK, and resets getCount.
func bigIntDigitGenerator(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
	conv := a[0].Ref()
	f, e := a[1].Long(), int(a[2].Int())
	isDenormalized, mantissaIsZero, p := a[3].Bool(), a[4].Bool(), int(a[5].Int())

	R, S, M := new(big.Int), new(big.Int), new(big.Int)
	bf := big.NewInt(f)
	if e >= 0 {
		M.Lsh(big.NewInt(1), uint(e))
		if !mantissaIsZero {
			R.Lsh(bf, uint(e+1))
			S.SetInt64(2)
		} else {
			R.Lsh(bf, uint(e+2))
			S.SetInt64(4)
		}
	} else {
		M.SetInt64(1)
		if isDenormalized || !mantissaIsZero {
			R.Lsh(bf, 1)
			S.Lsh(big.NewInt(1), uint(1-e))
		} else {
			R.Lsh(bf, 2)
			S.Lsh(big.NewInt(1), uint(2-e))
		}
	}
	k := int(math.Ceil(float64(e+p-1)*(math.Ln2/math.Ln10) - 1e-10))
	ten := big.NewInt(10)
	if k > 0 {
		S.Mul(S, new(big.Int).Exp(ten, big.NewInt(int64(k)), nil))
	} else if k < 0 {
		scale := new(big.Int).Exp(ten, big.NewInt(int64(-k)), nil)
		R.Mul(R, scale)
		M.Mul(M, scale)
	}
	sum := new(big.Int)
	var firstK int
	if sum.Add(R, M).Cmp(S) > 0 {
		firstK = k
	} else {
		firstK = k - 1
		R.Mul(R, ten)
		M.Mul(M, ten)
	}
	var digits []int32
	var low, high bool
	var U int64
	q := new(big.Int)
	for {
		q.QuoRem(R, S, R)
		U = q.Int64()
		low = R.Cmp(M) < 0
		high = sum.Add(R, M).Cmp(S) > 0
		if low || high {
			break
		}
		R.Mul(R, ten)
		M.Mul(M, ten)
		digits = append(digits, int32(U))
	}
	switch {
	case low && !high:
		digits = append(digits, int32(U))
	case high && !low:
		digits = append(digits, int32(U+1))
	case new(big.Int).Lsh(R, 1).Cmp(S) < 0:
		digits = append(digits, int32(U))
	default:
		digits = append(digits, int32(U+1))
	}

	c := conv.Class()
	fu := c.DeclaredField("uArray", "[I")
	fk := c.DeclaredField("firstK", "I")
	fs := c.DeclaredField("setCount", "I")
	fg := c.DeclaredField("getCount", "I")
	if fu == nil || fk == nil || fs == nil || fg == nil {
		return decaf.Value{}, t.Throw("java/lang/InternalError", "NumberConverter fields")
	}
	arr := conv.Get(fu).Ref()
	if arr == nil || len(arr.Ints()) < len(digits) {
		return decaf.Value{}, t.Throw("java/lang/InternalError", "NumberConverter.uArray too small")
	}
	copy(arr.Ints(), digits)
	conv.Set(fk, decaf.Int(int32(firstK)))
	conv.Set(fs, decaf.Int(int32(len(digits))))
	conv.Set(fg, decaf.Int(0))
	return decaf.Value{}, nil
}
