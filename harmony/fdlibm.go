// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package harmony

import "math"

// A port of fdlibm 5.3, the C library java.lang.StrictMath is specified
// to match bit for bit. The algorithms, constants and comments of the
// original are kept; it is
//
//	Copyright (C) 1993-2004 by Sun Microsystems, Inc. All rights reserved.
//
//	Developed at SunSoft, a Sun Microsystems, Inc. business.
//	Permission to use, copy, modify, and distribute this
//	software is freely granted, provided that this notice
//	is preserved.
//
// Go may fuse a multiplication and an addition into one instruction that
// rounds once (an FMA, as on arm64), which changes results, and it does
// so across statements: every floating-point product, including one only
// stored in a variable, is converted with float64(...) to keep it rounded
// on its own, as C evaluates it. TestStrictMath catches a missed one on
// arm64.

func hiWord(x float64) int32  { return int32(math.Float64bits(x) >> 32) }
func loWord(x float64) uint32 { return uint32(math.Float64bits(x)) }

func fromWords(hi int32, lo uint32) float64 {
	return math.Float64frombits(uint64(uint32(hi))<<32 | uint64(lo))
}

func withHi(x float64, hi int32) float64  { return fromWords(hi, loWord(x)) }
func withLo(x float64, lo uint32) float64 { return fromWords(hiWord(x), lo) }

const (
	fdTwo54  = 1.80143985094819840000e+16 // 0x43500000, 0x00000000
	fdTwom54 = 5.55111512312578270212e-17 // 0x3C900000, 0x00000000
)

// fdHuge and fdTiny are variables so that products like fdHuge*fdHuge
// overflow (or underflow) at run time, as in C, instead of failing to
// compile as constants.
var (
	fdHuge = 1.0e+300
	fdTiny = 1.0e-300
)

// fdScalbn returns x*2**n computed by exponent manipulation.
func fdScalbn(x float64, n int32) float64 {
	hx := hiWord(x)
	lx := loWord(x)
	k := (hx & 0x7ff00000) >> 20 // extract exponent
	if k == 0 {                  // 0 or subnormal x
		if lx|uint32(hx&0x7fffffff) == 0 {
			return x // +-0
		}
		x = float64(x * fdTwo54)
		hx = hiWord(x)
		k = ((hx & 0x7ff00000) >> 20) - 54
		if n < -50000 {
			return float64(fdTiny * x) // underflow
		}
	}
	if k == 0x7ff {
		return x + x // NaN or Inf
	}
	k = k + n
	if k > 0x7fe {
		return float64(fdHuge * math.Copysign(fdHuge, x)) // overflow
	}
	if k > 0 { // normal result
		return withHi(x, (hx&-0x7ff00001)|(k<<20))
	}
	if k <= -54 {
		if n > 50000 { // in case integer overflow in n+k
			return float64(fdHuge * math.Copysign(fdHuge, x)) // overflow
		}
		return float64(fdTiny * math.Copysign(fdTiny, x)) // underflow
	}
	k += 54 // subnormal result
	x = withHi(x, (hx&-0x7ff00001)|(k<<20))
	return float64(x * fdTwom54)
}

// --- argument reduction for trigonometric functions ---

// twoOverPi is 2/pi in 24-bit chunks: the integer array, contains the
// (24*i)-th to (24*i+23)-th bit of 2/pi after binary point.
var twoOverPi = [...]int32{
	0xA2F983, 0x6E4E44, 0x1529FC, 0x2757D1, 0xF534DD, 0xC0DB62,
	0x95993C, 0x439041, 0xFE5163, 0xABDEBB, 0xC561B7, 0x246E3A,
	0x424DD2, 0xE00649, 0x2EEA09, 0xD1921C, 0xFE1DEB, 0x1CB129,
	0xA73EE8, 0x8235F5, 0x2EBB44, 0x84E99C, 0x7026B4, 0x5F7E41,
	0x3991D6, 0x398353, 0x39F49C, 0x845F8B, 0xBDF928, 0x3B1FF8,
	0x97FFDE, 0x05980F, 0xEF2F11, 0x8B5A0A, 0x6D1F6D, 0x367ECF,
	0x27CB09, 0xB74F46, 0x3F669E, 0x5FEA2D, 0x7527BA, 0xC7EBE5,
	0xF17B3D, 0x0739F7, 0x8A5292, 0xEA6BFB, 0x5FB11F, 0x8D5D08,
	0x560330, 0x46FC7B, 0x6BABF0, 0xCFBC20, 0x9AF436, 0x1DA9E3,
	0x91615E, 0xE61B08, 0x659985, 0x5F14A0, 0x68408D, 0xFFD880,
	0x4D7327, 0x310606, 0x1556CA, 0x73A8C9, 0x60E27B, 0xC08C6B,
}

var npio2HW = [...]int32{
	0x3FF921FB, 0x400921FB, 0x4012D97C, 0x401921FB, 0x401F6A7A, 0x4022D97C,
	0x4025FDBB, 0x402921FB, 0x402C463A, 0x402F6A7A, 0x4031475C, 0x4032D97C,
	0x40346B9C, 0x4035FDBB, 0x40378FDB, 0x403921FB, 0x403AB41B, 0x403C463A,
	0x403DD85A, 0x403F6A7A, 0x40407E4C, 0x4041475C, 0x4042106C, 0x4042D97C,
	0x4043A28C, 0x40446B9C, 0x404534AC, 0x4045FDBB, 0x4046C6CB, 0x40478FDB,
	0x404858EB, 0x404921FB,
}

const (
	fdInvpio2 = 6.36619772367581382433e-01 // 0x3FE45F30, 0x6DC9C883
	fdPio2_1  = 1.57079632673412561417e+00 // 0x3FF921FB, 0x54400000
	fdPio2_1t = 6.07710050650619224932e-11 // 0x3DD0B461, 0x1A626331
	fdPio2_2  = 6.07710050630396597660e-11 // 0x3DD0B461, 0x1A600000
	fdPio2_2t = 2.02226624879595063154e-21 // 0x3BA3198A, 0x2E037073
	fdPio2_3  = 2.02226624871116645580e-21 // 0x3BA3198A, 0x2E000000
	fdPio2_3t = 8.47842766036889956997e-32 // 0x397B839A, 0x252049C1
	fdTwo24   = 1.67772160000000000000e+07 // 0x41700000, 0x00000000
	fdTwon24  = 5.96046447753906250000e-08 // 0x3E700000, 0x00000000
)

// remPio2 returns the remainder of x rem pi/2 in y[0]+y[1] and n, the
// quadrant (mod 8).
func remPio2(x float64) (int32, [2]float64) {
	var y [2]float64
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix <= 0x3fe921fb { // |x| ~<= pi/4 , no need for reduction
		y[0] = x
		return 0, y
	}
	if ix < 0x4002d97c { // |x| < 3pi/4, special case with n=+-1
		if hx > 0 {
			z := x - fdPio2_1
			if ix != 0x3ff921fb { // 33+53 bit pi is good enough
				y[0] = z - fdPio2_1t
				y[1] = (z - y[0]) - fdPio2_1t
			} else { // near pi/2, use 33+33+53 bit pi
				z -= fdPio2_2
				y[0] = z - fdPio2_2t
				y[1] = (z - y[0]) - fdPio2_2t
			}
			return 1, y
		}
		// negative x
		z := x + fdPio2_1
		if ix != 0x3ff921fb { // 33+53 bit pi is good enough
			y[0] = z + fdPio2_1t
			y[1] = (z - y[0]) + fdPio2_1t
		} else { // near pi/2, use 33+33+53 bit pi
			z += fdPio2_2
			y[0] = z + fdPio2_2t
			y[1] = (z - y[0]) + fdPio2_2t
		}
		return -1, y
	}
	if ix <= 0x413921fb { // |x| ~<= 2^19*(pi/2), medium size
		t := math.Abs(x)
		n := int32(float64(t*fdInvpio2) + 0.5)
		fn := float64(n)
		r := t - float64(fn*fdPio2_1)
		w := float64(fn * fdPio2_1t) // 1st round good to 85 bit
		if n < 32 && ix != npio2HW[n-1] {
			y[0] = r - w // quick check no cancellation
		} else {
			j := ix >> 20
			y[0] = r - w
			i := j - ((hiWord(y[0]) >> 20) & 0x7ff)
			if i > 16 { // 2nd iteration needed, good to 118
				t = r
				w = float64(fn * fdPio2_2)
				r = t - w
				w = float64(fn*fdPio2_2t) - ((t - r) - w)
				y[0] = r - w
				i = j - ((hiWord(y[0]) >> 20) & 0x7ff)
				if i > 49 { // 3rd iteration need, 151 bits acc
					t = r // will cover all possible cases
					w = float64(fn * fdPio2_3)
					r = t - w
					w = float64(fn*fdPio2_3t) - ((t - r) - w)
					y[0] = r - w
				}
			}
		}
		y[1] = (r - y[0]) - w
		if hx < 0 {
			y[0] = -y[0]
			y[1] = -y[1]
			return -n, y
		}
		return n, y
	}
	// all other (large) arguments
	if ix >= 0x7ff00000 { // x is inf or NaN
		y[0] = x - x
		y[1] = y[0]
		return 0, y
	}
	// set z = scalbn(|x|,ilogb(x)-23)
	e0 := (ix >> 20) - 1046 // e0 = ilogb(z)-23;
	z := fromWords(ix-(e0<<20), loWord(x))
	var tx [3]float64
	for i := 0; i < 2; i++ {
		tx[i] = float64(int32(z))
		z = float64((z - tx[i]) * fdTwo24)
	}
	tx[2] = z
	nx := 3
	for tx[nx-1] == 0 { // skip zero term
		nx--
	}
	n := kernelRemPio2(tx[:nx], &y, e0, 2)
	if hx < 0 {
		y[0] = -y[0]
		y[1] = -y[1]
		return -n, y
	}
	return n, y
}

var initJK = [...]int{2, 3, 4, 6}

var pIo2 = [...]float64{
	1.57079625129699707031e+00, // 0x3FF921FB, 0x40000000
	7.54978941586159635335e-08, // 0x3E74442D, 0x00000000
	5.39030252995776476554e-15, // 0x3CF84698, 0x80000000
	3.28200341580791294123e-22, // 0x3B78CC51, 0x60000000
	1.27065575308067607349e-29, // 0x39F01B83, 0x80000000
	1.22933308981111328932e-36, // 0x387A2520, 0x40000000
	2.73370053816464559624e-44, // 0x36E38222, 0x80000000
	2.16741683877804819444e-51, // 0x3569F31D, 0x00000000
}

// kernelRemPio2 is __kernel_rem_pio2 for prec 2 (and 0 and 1): x holds
// the input in 24-bit chunks, e0 the exponent of x[0].
func kernelRemPio2(x []float64, y *[2]float64, e0 int32, prec int) int32 {
	var iq [20]int32
	var f, fq, q [20]float64
	nx := len(x)
	ipio2 := twoOverPi[:]

	// initialize jk
	jk := initJK[prec]
	jp := jk

	// determine jx,jv,q0, note that 3>q0
	jx := nx - 1
	jv := int((e0 - 3) / 24)
	if jv < 0 {
		jv = 0
	}
	q0 := int(e0) - 24*(jv+1)

	// set up f[0] to f[jx+jk] where f[jx+jk] = ipio2[jv+jk]
	j := jv - jx
	m := jx + jk
	for i := 0; i <= m; i, j = i+1, j+1 {
		if j < 0 {
			f[i] = 0
		} else {
			f[i] = float64(ipio2[j])
		}
	}

	// compute q[0],q[1],...q[jk]
	for i := 0; i <= jk; i++ {
		fw := 0.0
		for j := 0; j <= jx; j++ {
			fw += float64(x[j] * f[jx+i-j])
		}
		q[i] = fw
	}

	jz := jk
	var z float64
	var n, ih int32
recompute:
	// distill q[] into iq[] reversingly
	{
		i := 0
		z = q[jz]
		for j := jz; j > 0; i, j = i+1, j-1 {
			fw := float64(int32(float64(fdTwon24 * z)))
			iq[i] = int32(z - float64(fdTwo24*fw))
			z = q[j-1] + fw
		}
	}

	// compute n
	z = fdScalbn(z, int32(q0))                       // actual value of z
	z -= float64(8.0 * math.Floor(float64(z*0.125))) // trim off integer >= 8
	n = int32(z)
	z -= float64(n)
	ih = 0
	if q0 > 0 { // need iq[jz-1] to determine n
		i := iq[jz-1] >> (24 - q0)
		n += i
		iq[jz-1] -= i << (24 - q0)
		ih = iq[jz-1] >> (23 - q0)
	} else if q0 == 0 {
		ih = iq[jz-1] >> 23
	} else if z >= 0.5 {
		ih = 2
	}

	if ih > 0 { // q > 0.5
		n++
		carry := int32(0)
		for i := 0; i < jz; i++ { // compute 1-q
			j := iq[i]
			if carry == 0 {
				if j != 0 {
					carry = 1
					iq[i] = 0x1000000 - j
				}
			} else {
				iq[i] = 0xffffff - j
			}
		}
		if q0 > 0 { // rare case: chance is 1 in 12
			switch q0 {
			case 1:
				iq[jz-1] &= 0x7fffff
			case 2:
				iq[jz-1] &= 0x3fffff
			}
		}
		if ih == 2 {
			z = 1 - z
			if carry != 0 {
				z -= fdScalbn(1, int32(q0))
			}
		}
	}

	// check if recomputation is needed
	if z == 0 {
		j := int32(0)
		for i := jz - 1; i >= jk; i-- {
			j |= iq[i]
		}
		if j == 0 { // need recomputation
			k := 1
			for iq[jk-k] == 0 { // k = no. of terms needed
				k++
			}
			for i := jz + 1; i <= jz+k; i++ { // add q[jz+1] to q[jz+k]
				f[jx+i] = float64(ipio2[jv+i])
				fw := 0.0
				for j := 0; j <= jx; j++ {
					fw += float64(x[j] * f[jx+i-j])
				}
				q[i] = fw
			}
			jz += k
			goto recompute
		}
	}

	// chop off zero terms
	if z == 0 {
		jz--
		q0 -= 24
		for iq[jz] == 0 {
			jz--
			q0 -= 24
		}
	} else { // break z into 24-bit if necessary
		z = fdScalbn(z, int32(-q0))
		if z >= fdTwo24 {
			fw := float64(int32(float64(fdTwon24 * z)))
			iq[jz] = int32(z - float64(fdTwo24*fw))
			jz++
			q0 += 24
			iq[jz] = int32(fw)
		} else {
			iq[jz] = int32(z)
		}
	}

	// convert integer "bit" chunk to floating-point value
	fw := fdScalbn(1, int32(q0))
	for i := jz; i >= 0; i-- {
		q[i] = float64(fw * float64(iq[i]))
		fw = float64(fw * fdTwon24)
	}

	// compute PIo2[0,...,jp]*q[jz,...,0]
	for i := jz; i >= 0; i-- {
		fw = 0
		for k := 0; k <= jp && k <= jz-i; k++ {
			fw += float64(pIo2[k] * q[i+k])
		}
		fq[jz-i] = fw
	}

	// compress fq[] into y[]
	switch prec {
	case 0:
		fw = 0
		for i := jz; i >= 0; i-- {
			fw += fq[i]
		}
		if ih == 0 {
			y[0] = fw
		} else {
			y[0] = -fw
		}
	default:
		fw = 0
		for i := jz; i >= 0; i-- {
			fw += fq[i]
		}
		if ih == 0 {
			y[0] = fw
		} else {
			y[0] = -fw
		}
		fw = fq[0] - fw
		for i := 1; i <= jz; i++ {
			fw += fq[i]
		}
		if ih == 0 {
			y[1] = fw
		} else {
			y[1] = -fw
		}
	}
	return n & 7
}

// --- kernels on [-pi/4, pi/4] ---

const (
	ksS1 = -1.66666666666666324348e-01 // 0xBFC55555, 0x55555549
	ksS2 = 8.33333333332248946124e-03  // 0x3F811111, 0x1110F8A6
	ksS3 = -1.98412698298579493134e-04 // 0xBF2A01A0, 0x19C161D5
	ksS4 = 2.75573137070700676789e-06  // 0x3EC71DE3, 0x57B1FE7D
	ksS5 = -2.50507602534068634195e-08 // 0xBE5AE5E6, 0x8A2B9CEB
	ksS6 = 1.58969099521155010221e-10  // 0x3DE5D93A, 0x5ACFD57C
)

// kernelSin is sin(x+y) for |x| ~< pi/4, y the tail of x (used if iy).
func kernelSin(x, y float64, iy int) float64 {
	ix := hiWord(x) & 0x7fffffff // high word of x
	if ix < 0x3e400000 {         // |x| < 2**-27
		if int32(x) == 0 {
			return x // generate inexact
		}
	}
	z := float64(x * x)
	v := float64(z * x)
	r := ksS2 + float64(z*(ksS3+float64(z*(ksS4+float64(z*(ksS5+float64(z*ksS6)))))))
	if iy == 0 {
		return x + float64(v*(ksS1+float64(z*r)))
	}
	return x - ((float64(z*(float64(0.5*y)-float64(v*r))) - y) - float64(v*ksS1))
}

const (
	kcC1 = 4.16666666666666019037e-02  // 0x3FA55555, 0x5555554C
	kcC2 = -1.38888888888741095749e-03 // 0xBF56C16C, 0x16C15177
	kcC3 = 2.48015872894767294178e-05  // 0x3EFA01A0, 0x19CB1590
	kcC4 = -2.75573143513906633035e-07 // 0xBE927E4F, 0x809C52AD
	kcC5 = 2.08757232129817482790e-09  // 0x3E21EE9E, 0xBDB4B1C4
	kcC6 = -1.13596475577881948265e-11 // 0xBDA8FAE9, 0xBE8838D4
)

// kernelCos is cos(x+y) for |x| ~< pi/4.
func kernelCos(x, y float64) float64 {
	ix := hiWord(x) & 0x7fffffff // ix = |x|'s high word
	if ix < 0x3e400000 {         // if x < 2**27
		if int32(x) == 0 {
			return 1 // generate inexact
		}
	}
	z := float64(x * x)
	r := float64(z * (kcC1 + float64(z*(kcC2+float64(z*(kcC3+float64(z*(kcC4+float64(z*(kcC5+float64(z*kcC6)))))))))))
	if ix < 0x3FD33333 { // if |x| < 0.3
		return 1 - (float64(0.5*z) - (float64(z*r) - float64(x*y)))
	}
	var qx float64
	if ix > 0x3fe90000 { // x > 0.78125
		qx = 0.28125
	} else {
		qx = fromWords(ix-0x00200000, 0) // x/4
	}
	hz := float64(0.5*z) - qx
	a := 1 - qx
	return a - (hz - (float64(z*r) - float64(x*y)))
}

var ktT = [...]float64{
	3.33333333333334091986e-01,  // 3FD55555, 55555563
	1.33333333333201242699e-01,  // 3FC11111, 1110FE7A
	5.39682539762260521377e-02,  // 3FABA1BA, 1BB341FE
	2.18694882948595424599e-02,  // 3F9664F4, 8406D637
	8.86323982359930005737e-03,  // 3F8226E3, E96E8493
	3.59207910759131235356e-03,  // 3F6D6D22, C9560328
	1.45620945432529025516e-03,  // 3F57DBC8, FEE08315
	5.88041240820264096874e-04,  // 3F4344D8, F2F26501
	2.46463134818469906812e-04,  // 3F3026F7, 1A8D1068
	7.81794442939557092300e-05,  // 3F147E88, A03792A6
	7.14072491382608190305e-05,  // 3F12B80F, 32F0A7E9
	-1.85586374855275456654e-05, // BEF375CB, DB605373
	2.59073051863633712884e-05,  // 3EFB2A70, 74BF7AD4
}

const (
	ktPio4   = 7.85398163397448278999e-01 // 3FE921FB, 54442D18
	ktPio4lo = 3.06161699786838301793e-17 // 3C81A626, 33145C07
)

// kernelTan is tan(x+y) for |x| ~< pi/4, or -1/tan(x+y) if iy is -1.
func kernelTan(x, y float64, iy int) float64 {
	T := &ktT
	hx := hiWord(x) // high word of x
	ix := hx & 0x7fffffff
	if ix < 0x3e300000 { // x < 2**-28
		if int32(x) == 0 { // generate inexact
			if (uint32(ix)|loWord(x))|uint32(iy+1) == 0 {
				return 1 / math.Abs(x)
			}
			if iy == 1 {
				return x
			}
			// compute -1 / (x+y) carefully
			w := x + y
			z := withLo(w, 0)
			v := y - (z - x)
			a := -1 / w
			t := withLo(a, 0)
			s := 1 + float64(t*z)
			return t + float64(a*(s+float64(t*v)))
		}
	}
	if ix >= 0x3FE59428 { // |x| >= 0.6744
		if hx < 0 {
			x = -x
			y = -y
		}
		z := ktPio4 - x
		w := ktPio4lo - y
		x = z + w
		y = 0.0
	}
	z := float64(x * x)
	w := float64(z * z)
	// Break x^5*(T[1]+x^2*T[2]+...) into
	// x^5(T[1]+x^4*T[3]+...+x^20*T[11]) +
	// x^5(x^2*(T[2]+x^4*T[4]+...+x^22*[T12]))
	r := T[1] + float64(w*(T[3]+float64(w*(T[5]+float64(w*(T[7]+float64(w*(T[9]+float64(w*T[11])))))))))
	v := float64(z * (T[2] + float64(w*(T[4]+float64(w*(T[6]+float64(w*(T[8]+float64(w*(T[10]+float64(w*T[12])))))))))))
	s := float64(z * x)
	r = y + float64(z*(float64(s*(r+v))+y))
	r += float64(T[0] * s)
	w = x + r
	if ix >= 0x3FE59428 {
		v = float64(iy)
		return float64(float64(1-((hx>>30)&2)) * (v - float64(2.0*(x-(float64(w*w)/(w+v)-r)))))
	}
	if iy == 1 {
		return w
	}
	// compute -1.0 / (x+r) accurately
	z = withLo(w, 0)
	v = r - (z - x)   // z+v = r+x
	a := -1.0 / w     // a = -1.0/w
	t := withLo(a, 0) //
	s = 1.0 + float64(t*z)
	return t + float64(a*(s+float64(t*v)))
}

// --- sin, cos, tan ---

func fdSin(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	switch {
	case ix <= 0x3fe921fb: // |x| ~< pi/4
		return kernelSin(x, 0, 0)
	case ix >= 0x7ff00000: // sin(Inf or NaN) is NaN
		return x - x
	}
	n, y := remPio2(x)
	switch n & 3 {
	case 0:
		return kernelSin(y[0], y[1], 1)
	case 1:
		return kernelCos(y[0], y[1])
	case 2:
		return -kernelSin(y[0], y[1], 1)
	default:
		return -kernelCos(y[0], y[1])
	}
}

func fdCos(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	switch {
	case ix <= 0x3fe921fb: // |x| ~< pi/4
		return kernelCos(x, 0)
	case ix >= 0x7ff00000: // cos(Inf or NaN) is NaN
		return x - x
	}
	n, y := remPio2(x)
	switch n & 3 {
	case 0:
		return kernelCos(y[0], y[1])
	case 1:
		return -kernelSin(y[0], y[1], 1)
	case 2:
		return -kernelCos(y[0], y[1])
	default:
		return kernelSin(y[0], y[1], 1)
	}
}

func fdTan(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	switch {
	case ix <= 0x3fe921fb: // |x| ~< pi/4
		return kernelTan(x, 0, 1)
	case ix >= 0x7ff00000: // tan(Inf or NaN) is NaN
		return x - x
	}
	n, y := remPio2(x)
	return kernelTan(y[0], y[1], int(1-((n&1)<<1))) // 1 -- n even, -1 -- n odd
}

// --- asin, acos, atan, atan2 ---

const (
	asPio2Hi = 1.57079632679489655800e+00 // 0x3FF921FB, 0x54442D18
	asPio2Lo = 6.12323399573676603587e-17 // 0x3C91A626, 0x33145C07
	asPio4Hi = 7.85398163397448278999e-01 // 0x3FE921FB, 0x54442D18
	// coefficient for R(x^2)
	asPS0 = 1.66666666666666657415e-01  // 0x3FC55555, 0x55555555
	asPS1 = -3.25565818622400915405e-01 // 0xBFD4D612, 0x03EB6F7D
	asPS2 = 2.01212532134862925881e-01  // 0x3FC9C155, 0x0E884455
	asPS3 = -4.00555345006794114027e-02 // 0xBFA48228, 0xB5688F3B
	asPS4 = 7.91534994289814532176e-04  // 0x3F49EFE0, 0x7501B288
	asPS5 = 3.47933107596021167570e-05  // 0x3F023DE1, 0x0DFDF709
	asQS1 = -2.40339491173441421878e+00 // 0xC0033A27, 0x1C8A2D4B
	asQS2 = 2.02094576023350569471e+00  // 0x40002AE5, 0x9C598AC8
	asQS3 = -6.88283971605453293030e-01 // 0xBFE6066C, 0x1B8D0159
	asQS4 = 7.70381505559019352791e-02  // 0x3FB3B8C5, 0xB12E9282
	fdPi  = 3.14159265358979311600e+00  // 0x400921FB, 0x54442D18
)

// asinP and asinQ are the numerator and denominator of R(t).
func asinP(t float64) float64 {
	return float64(t * (asPS0 + float64(t*(asPS1+float64(t*(asPS2+float64(t*(asPS3+float64(t*(asPS4+float64(t*asPS5)))))))))))
}

func asinQ(t float64) float64 {
	return 1 + float64(t*(asQS1+float64(t*(asQS2+float64(t*(asQS3+float64(t*asQS4)))))))
}

func fdAsin(x float64) float64 {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x3ff00000 { // |x|>= 1
		if (uint32(ix-0x3ff00000) | loWord(x)) == 0 {
			// asin(1)=+-pi/2 with inexact
			return float64(x*asPio2Hi) + float64(x*asPio2Lo)
		}
		return (x - x) / (x - x) // asin(|x|>1) is NaN
	} else if ix < 0x3fe00000 { // |x|<0.5
		if ix < 0x3e400000 { // if |x| < 2**-27
			if fdHuge+x > 1 {
				return x // return x with inexact if x!=0
			}
		}
		t := float64(x * x)
		w := asinP(t) / asinQ(t)
		return x + float64(x*w)
	}
	// 1> |x|>= 0.5
	w := 1 - math.Abs(x)
	t := float64(w * 0.5)
	p := asinP(t)
	q := asinQ(t)
	s := math.Sqrt(t)
	if ix >= 0x3FEF3333 { // if |x| > 0.975
		w = p / q
		t = asPio2Hi - (float64(2.0*(s+float64(s*w))) - asPio2Lo)
	} else {
		w = withLo(s, 0)
		c := (t - float64(w*w)) / (s + w)
		r := p / q
		p = float64(float64(2.0*s)*r) - (asPio2Lo - float64(2.0*c))
		q = asPio4Hi - float64(2.0*w)
		t = asPio4Hi - (p - q)
	}
	if hx > 0 {
		return t
	}
	return -t
}

func fdAcos(x float64) float64 {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix >= 0x3ff00000 { // |x| >= 1
		if (uint32(ix-0x3ff00000) | loWord(x)) == 0 { // |x|==1
			if hx > 0 {
				return 0.0 // acos(1) = 0
			}
			return fdPi + 2.0*asPio2Lo // acos(-1)= pi
		}
		return (x - x) / (x - x) // acos(|x|>1) is NaN
	}
	if ix < 0x3fe00000 { // |x| < 0.5
		if ix <= 0x3c600000 {
			return asPio2Hi + asPio2Lo // if|x|<2**-57
		}
		z := float64(x * x)
		r := asinP(z) / asinQ(z)
		return asPio2Hi - (x - (asPio2Lo - float64(x*r)))
	} else if hx < 0 { // x < -0.5
		z := float64((1 + x) * 0.5)
		p := asinP(z)
		q := asinQ(z)
		s := math.Sqrt(z)
		r := p / q
		w := float64(r*s) - asPio2Lo
		return fdPi - float64(2.0*(s+w))
	}
	// x > 0.5
	z := float64((1 - x) * 0.5)
	s := math.Sqrt(z)
	df := withLo(s, 0)
	c := (z - float64(df*df)) / (s + df)
	p := asinP(z)
	q := asinQ(z)
	r := p / q
	w := float64(r*s) + c
	return float64(2.0 * (df + w))
}

var atanHi = [...]float64{
	4.63647609000806093515e-01, // atan(0.5)hi 0x3FDDAC67, 0x0561BB4F
	7.85398163397448278999e-01, // atan(1.0)hi 0x3FE921FB, 0x54442D18
	9.82793723247329054082e-01, // atan(1.5)hi 0x3FEF730B, 0xD281F69B
	1.57079632679489655800e+00, // atan(inf)hi 0x3FF921FB, 0x54442D18
}

var atanLo = [...]float64{
	2.26987774529616870924e-17, // atan(0.5)lo 0x3C7A2B7F, 0x222F65E2
	3.06161699786838301793e-17, // atan(1.0)lo 0x3C81A626, 0x33145C07
	1.39033110312309984516e-17, // atan(1.5)lo 0x3C700788, 0x7AF0CBBD
	6.12323399573676603587e-17, // atan(inf)lo 0x3C91A626, 0x33145C07
}

var aT = [...]float64{
	3.33333333333329318027e-01,  // 0x3FD55555, 0x5555550D
	-1.99999999998764832476e-01, // 0xBFC99999, 0x9998EBC4
	1.42857142725034663711e-01,  // 0x3FC24924, 0x920083FF
	-1.11111104054623557880e-01, // 0xBFBC71C6, 0xFE231671
	9.09088713343650656196e-02,  // 0x3FB745CD, 0xC54C206E
	-7.69187620504482999495e-02, // 0xBFB3B0F2, 0xAF749A6D
	6.66107313738753120669e-02,  // 0x3FB10D66, 0xA0D03D51
	-5.83357013379057348645e-02, // 0xBFADDE2D, 0x52DEFD9A
	4.97687799461593236017e-02,  // 0x3FA97B4B, 0x24760DEB
	-3.65315727442169155270e-02, // 0xBFA2B444, 0x2C6A6C2F
	1.62858201153657823623e-02,  // 0x3F90AD3A, 0xE322DA11
}

func fdAtan(x float64) float64 {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	var id int
	if ix >= 0x44100000 { // if |x| >= 2^66
		if ix > 0x7ff00000 || (ix == 0x7ff00000 && loWord(x) != 0) {
			return x + x // NaN
		}
		if hx > 0 {
			return atanHi[3] + atanLo[3]
		}
		return -atanHi[3] - atanLo[3]
	}
	if ix < 0x3fdc0000 { // |x| < 0.4375
		if ix < 0x3e200000 { // |x| < 2^-29
			if fdHuge+x > 1 {
				return x // raise inexact
			}
		}
		id = -1
	} else {
		x = math.Abs(x)
		if ix < 0x3ff30000 { // |x| < 1.1875
			if ix < 0x3fe60000 { // 7/16 <=|x|<11/16
				id = 0
				x = (float64(2.0*x) - 1) / (2.0 + x)
			} else { // 11/16<=|x|< 19/16
				id = 1
				x = (x - 1) / (x + 1)
			}
		} else {
			if ix < 0x40038000 { // |x| < 2.4375
				id = 2
				x = (x - 1.5) / (1 + float64(1.5*x))
			} else { // 2.4375 <= |x| < 2^66
				id = 3
				x = -1.0 / x
			}
		}
	}
	// end of argument reduction
	z := float64(x * x)
	w := float64(z * z)
	// break sum from i=0 to 10 aT[i]z**(i+1) into odd and even poly
	s1 := float64(z * (aT[0] + float64(w*(aT[2]+float64(w*(aT[4]+float64(w*(aT[6]+float64(w*(aT[8]+float64(w*aT[10])))))))))))
	s2 := float64(w * (aT[1] + float64(w*(aT[3]+float64(w*(aT[5]+float64(w*(aT[7]+float64(w*aT[9])))))))))
	if id < 0 {
		return x - float64(x*(s1+s2))
	}
	z = atanHi[id] - ((float64(x*(s1+s2)) - atanLo[id]) - x)
	if hx < 0 {
		return -z
	}
	return z
}

const (
	at2PiO4 = 7.8539816339744827900e-01 // 0x3FE921FB, 0x54442D18
	at2PiO2 = 1.5707963267948965580e+00 // 0x3FF921FB, 0x54442D18
	at2PiLo = 1.2246467991473531772e-16 // 0x3CA1A626, 0x33145C07
)

func fdAtan2(y, x float64) float64 {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	lx := loWord(x)
	hy := hiWord(y)
	iy := hy & 0x7fffffff
	ly := loWord(y)
	if (uint32(ix)|((lx|-lx)>>31)) > 0x7ff00000 || (uint32(iy)|((ly|-ly)>>31)) > 0x7ff00000 { // x or y is NaN
		return x + y
	}
	if (uint32(hx-0x3ff00000) | lx) == 0 {
		return fdAtan(y) // x=1.0
	}
	m := ((hy >> 31) & 1) | ((hx >> 30) & 2) // 2*sign(x)+sign(y)

	// when y = 0
	if (uint32(iy) | ly) == 0 {
		switch m {
		case 0, 1:
			return y // atan(+-0,+anything)=+-0
		case 2:
			return fdPi + fdTiny // atan(+0,-anything) = pi
		case 3:
			return -fdPi - fdTiny // atan(-0,-anything) =-pi
		}
	}
	// when x = 0
	if (uint32(ix) | lx) == 0 {
		if hy < 0 {
			return -at2PiO2 - fdTiny
		}
		return at2PiO2 + fdTiny
	}
	// when x is INF
	if ix == 0x7ff00000 {
		if iy == 0x7ff00000 {
			switch m {
			case 0:
				return at2PiO4 + fdTiny // atan(+INF,+INF)
			case 1:
				return -at2PiO4 - fdTiny // atan(-INF,+INF)
			case 2:
				return float64(3.0*at2PiO4) + fdTiny // atan(+INF,-INF)
			case 3:
				return float64(-3.0*at2PiO4) - fdTiny // atan(-INF,-INF)
			}
		} else {
			switch m {
			case 0:
				return 0 // atan(+...,+INF)
			case 1:
				return math.Copysign(0, -1) // atan(-...,+INF)
			case 2:
				return fdPi + fdTiny // atan(+...,-INF)
			case 3:
				return -fdPi - fdTiny // atan(-...,-INF)
			}
		}
	}
	// when y is INF
	if iy == 0x7ff00000 {
		if hy < 0 {
			return -at2PiO2 - fdTiny
		}
		return at2PiO2 + fdTiny
	}

	// compute y/x
	k := (iy - ix) >> 20
	var z float64
	switch {
	case k > 60: // |y/x| >  2**60
		z = at2PiO2 + 0.5*at2PiLo
	case hx < 0 && k < -60: // |y|/x < -2**60
		z = 0.0
	default:
		z = fdAtan(math.Abs(y / x)) // safe to do y/x
	}
	switch m {
	case 0:
		return z // atan(+,+)
	case 1:
		return withHi(z, hiWord(z)^-0x80000000) // atan(-,+)
	case 2:
		return fdPi - (z - at2PiLo) // atan(+,-)
	default: // case 3
		return (z - at2PiLo) - fdPi // atan(-,-)
	}
}

// --- exp, log, log10, log1p, expm1 ---

const (
	exOThreshold = 7.09782712893383973096e+02  // 0x40862E42, 0xFEFA39EF
	exUThreshold = -7.45133219101941108420e+02 // 0xc0874910, 0xD52D3051
	exTwom1000   = 9.33263618503218878990e-302 // 2**-1000=0x01700000,0
	exInvln2     = 1.44269504088896338700e+00  // 0x3ff71547, 0x652b82fe
	exP1         = 1.66666666666666019037e-01  // 0x3FC55555, 0x5555553E
	exP2         = -2.77777777770155933842e-03 // 0xBF66C16C, 0x16BEBD93
	exP3         = 6.61375632143793436117e-05  // 0x3F11566A, 0xAF25DE2C
	exP4         = -1.65339022054652515390e-06 // 0xBEBBBD41, 0xC5D26BF1
	exP5         = 4.13813679705723846039e-08  // 0x3E663769, 0x72BEA4D0
	fdLn2Hi      = 6.93147180369123816490e-01  // 0x3fe62e42, 0xfee00000
	fdLn2Lo      = 1.90821492927058770002e-10  // 0x3dea39ef, 0x35793c76
)

var exHalF = [2]float64{0.5, -0.5}
var exLn2HI = [2]float64{fdLn2Hi, -fdLn2Hi}
var exLn2LO = [2]float64{fdLn2Lo, -fdLn2Lo}

func fdExp(x float64) float64 {
	var hi, lo float64
	var k int32
	hx := uint32(hiWord(x)) // high word of x
	xsb := (hx >> 31) & 1   // sign bit of x
	hx &= 0x7fffffff        // high word of |x|

	// filter out non-finite argument
	if hx >= 0x40862E42 { // if |x|>=709.78...
		if hx >= 0x7ff00000 {
			if (hx&0xfffff)|loWord(x) != 0 {
				return x + x // NaN
			}
			if xsb == 0 { // exp(+-inf)={inf,0}
				return x
			}
			return 0.0
		}
		if x > exOThreshold {
			return math.Inf(1) // overflow: huge*huge
		}
		if x < exUThreshold {
			return 0 // underflow: twom1000*twom1000
		}
	}

	// argument reduction
	if hx > 0x3fd62e42 { // if  |x| > 0.5 ln2
		if hx < 0x3FF0A2B2 { // and |x| < 1.5 ln2
			hi = x - exLn2HI[xsb]
			lo = exLn2LO[xsb]
			k = 1 - int32(xsb) - int32(xsb)
		} else {
			k = int32(float64(exInvln2*x) + exHalF[xsb])
			t := float64(k)
			hi = x - float64(t*exLn2HI[0]) // t*ln2HI is exact here
			lo = float64(t * exLn2LO[0])
		}
		x = hi - lo
	} else if hx < 0x3e300000 { // when |x|<2**-28
		if fdHuge+x > 1 {
			return 1 + x // trigger inexact
		}
	} else {
		k = 0
	}

	// x is now in primary range
	t := float64(x * x)
	c := x - float64(t*(exP1+float64(t*(exP2+float64(t*(exP3+float64(t*(exP4+float64(t*exP5)))))))))
	if k == 0 {
		return 1 - (float64(x*c)/(c-2.0) - x)
	}
	y := 1 - ((lo - float64(x*c)/(2.0-c)) - hi)
	if k >= -1021 {
		return withHi(y, hiWord(y)+(k<<20)) // add k to y's exponent
	}
	y = withHi(y, hiWord(y)+((k+1000)<<20)) // add k to y's exponent
	return float64(y * exTwom1000)
}

const (
	lgLg1 = 6.666666666666735130e-01 // 3FE55555 55555593
	lgLg2 = 3.999999999940941908e-01 // 3FD99999 9997FA04
	lgLg3 = 2.857142874366239149e-01 // 3FD24924 94229359
	lgLg4 = 2.222219843214978396e-01 // 3FCC71C5 1D8E78AF
	lgLg5 = 1.818357216161805012e-01 // 3FC74664 96CB03DE
	lgLg6 = 1.531383769920937332e-01 // 3FC39A09 D078C69F
	lgLg7 = 1.479819860511658591e-01 // 3FC2F112 DF3E5244
)

func fdLog(x float64) float64 {
	hx := hiWord(x) // high word of x
	lx := loWord(x) // low  word of x

	k := int32(0)
	if hx < 0x00100000 { // x < 2**-1022
		if (uint32(hx&0x7fffffff) | lx) == 0 {
			return math.Inf(-1) // log(+-0)=-inf: -two54/zero
		}
		if hx < 0 {
			return math.NaN() // log(-#) = NaN: (x-x)/zero
		}
		k -= 54
		x = float64(x * fdTwo54) // subnormal number, scale up x
		hx = hiWord(x)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	hx &= 0x000fffff
	i := (hx + 0x95f64) & 0x100000
	x = withHi(x, hx|(i^0x3ff00000)) // normalize x or x/2
	k += i >> 20
	f := x - 1.0
	if (0x000fffff & (2 + hx)) < 3 { // |f| < 2**-20
		if f == 0 {
			if k == 0 {
				return 0
			}
			dk := float64(k)
			return float64(dk*fdLn2Hi) + float64(dk*fdLn2Lo)
		}
		R := float64(float64(f*f) * (0.5 - float64(0.33333333333333333*f)))
		if k == 0 {
			return f - R
		}
		dk := float64(k)
		return float64(dk*fdLn2Hi) - ((R - float64(dk*fdLn2Lo)) - f)
	}
	s := f / (2.0 + f)
	dk := float64(k)
	z := float64(s * s)
	i = hx - 0x6147a
	w := float64(z * z)
	j := 0x6b851 - hx
	t1 := float64(w * (lgLg2 + float64(w*(lgLg4+float64(w*lgLg6)))))
	t2 := float64(z * (lgLg1 + float64(w*(lgLg3+float64(w*(lgLg5+float64(w*lgLg7)))))))
	i |= j
	R := t2 + t1
	if i > 0 {
		hfsq := float64(float64(0.5*f) * f)
		if k == 0 {
			return f - (hfsq - float64(s*(hfsq+R)))
		}
		return float64(dk*fdLn2Hi) - ((hfsq - (float64(s*(hfsq+R)) + float64(dk*fdLn2Lo))) - f)
	}
	if k == 0 {
		return f - float64(s*(f-R))
	}
	return float64(dk*fdLn2Hi) - ((float64(s*(f-R)) - float64(dk*fdLn2Lo)) - f)
}

const (
	l10Ivln10    = 4.34294481903251816668e-01 // 0x3FDBCB7B, 0x1526E50E
	l10Log10_2hi = 3.01029995663611771306e-01 // 0x3FD34413, 0x509F6000
	l10Log10_2lo = 3.69423907715893078616e-13 // 0x3D59FEF3, 0x11F12B36
)

func fdLog10(x float64) float64 {
	hx := hiWord(x) // high word of x
	lx := loWord(x) // low word of x

	k := int32(0)
	if hx < 0x00100000 { // x < 2**-1022
		if (uint32(hx&0x7fffffff) | lx) == 0 {
			return math.Inf(-1) // log(+-0)=-inf
		}
		if hx < 0 {
			return math.NaN() // log(-#) = NaN
		}
		k -= 54
		x = float64(x * fdTwo54) // subnormal number, scale up x
		hx = hiWord(x)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	i := int32((uint32(k) & 0x80000000) >> 31)
	hx = (hx & 0x000fffff) | ((0x3ff - i) << 20)
	y := float64(k + i)
	x = withHi(x, hx)
	z := float64(y*l10Log10_2lo) + float64(l10Ivln10*fdLog(x))
	return z + float64(y*l10Log10_2hi)
}

func fdLog1p(x float64) float64 {
	var hfsq, f, c, s, z, R, u float64
	var hu int32
	hx := hiWord(x) // high word of x
	ax := hx & 0x7fffffff

	k := int32(1)
	if hx < 0x3FDA827A { // x < 0.41422
		if ax >= 0x3ff00000 { // x <= -1.0
			if x == -1.0 {
				return math.Inf(-1) // log1p(-1)=+inf: -two54/zero
			}
			return math.NaN() // log1p(x<-1)=NaN: (x-x)/(x-x)
		}
		if ax < 0x3e200000 { // |x| < 2**-29
			if fdTwo54+x > 0 && ax < 0x3c900000 { // raise inexact; |x| < 2**-54
				return x
			}
			return x - float64(float64(x*x)*0.5)
		}
		if hx > 0 || hx <= -0x402d413d { // (int)0xbfd2bec3: -0.2929<x<0.41422
			k = 0
			f = x
			hu = 1
		}
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	if k != 0 {
		if hx < 0x43400000 {
			u = 1.0 + x
			hu = hiWord(u) // high word of u
			k = (hu >> 20) - 1023
			if k > 0 { // correction term
				c = 1.0 - (u - x)
			} else {
				c = x - (u - 1.0)
			}
			c /= u
		} else {
			u = x
			hu = hiWord(u) // high word of u
			k = (hu >> 20) - 1023
			c = 0
		}
		hu &= 0x000fffff
		if hu < 0x6a09e {
			u = withHi(u, hu|0x3ff00000) // normalize u
		} else {
			k++
			u = withHi(u, hu|0x3fe00000) // normalize u/2
			hu = (0x00100000 - hu) >> 2
		}
		f = u - 1.0
	}
	hfsq = float64(float64(0.5*f) * f)
	if hu == 0 { // |f| < 2**-20
		if f == 0 {
			if k == 0 {
				return 0
			}
			c += float64(float64(k) * fdLn2Lo)
			return float64(float64(k)*fdLn2Hi) + c
		}
		R = float64(hfsq * (1.0 - float64(0.66666666666666666*f)))
		if k == 0 {
			return f - R
		}
		return float64(float64(k)*fdLn2Hi) - ((R - (float64(float64(k)*fdLn2Lo) + c)) - f)
	}
	s = f / (2.0 + f)
	z = float64(s * s)
	R = float64(z * (lgLg1 + float64(z*(lgLg2+float64(z*(lgLg3+float64(z*(lgLg4+float64(z*(lgLg5+float64(z*(lgLg6+float64(z*lgLg7)))))))))))))
	if k == 0 {
		return f - (hfsq - float64(s*(hfsq+R)))
	}
	return float64(float64(k)*fdLn2Hi) - ((hfsq - (float64(s*(hfsq+R)) + (float64(float64(k)*fdLn2Lo) + c))) - f)
}

const (
	emQ1 = -3.33333333333331316428e-02 // BFA11111 111110F4
	emQ2 = 1.58730158725481460165e-03  // 3F5A01A0 19FE5585
	emQ3 = -7.93650757867487942473e-05 // BF14CE19 9EAADBB7
	emQ4 = 4.00821782732936239552e-06  // 3ED0CFCA 86E65239
	emQ5 = -2.01099218183624371326e-07 // BE8AFDB7 6E09C32D
)

func fdExpm1(x float64) float64 {
	var y, hi, lo, c, t float64
	var k int32
	hx := uint32(hiWord(x)) // high word of x
	xsb := hx & 0x80000000  // sign bit of x
	hx &= 0x7fffffff        // high word of |x|

	// filter out huge and non-finite argument
	if hx >= 0x4043687A { // if |x|>=56*ln2
		if hx >= 0x40862E42 { // if |x|>=709.78...
			if hx >= 0x7ff00000 {
				if (hx&0xfffff)|loWord(x) != 0 {
					return x + x // NaN
				}
				if xsb == 0 { // exp(+-inf)={inf,-1}
					return x
				}
				return -1.0
			}
			if x > exOThreshold {
				return math.Inf(1) // overflow
			}
		}
		if xsb != 0 { // x < -56*ln2, return -1.0 with inexact
			if x+fdTiny < 0.0 { // raise inexact
				return fdTiny - 1 // return -1
			}
		}
	}

	// argument reduction
	if hx > 0x3fd62e42 { // if  |x| > 0.5 ln2
		if hx < 0x3FF0A2B2 { // and |x| < 1.5 ln2
			if xsb == 0 {
				hi = x - fdLn2Hi
				lo = fdLn2Lo
				k = 1
			} else {
				hi = x + fdLn2Hi
				lo = -fdLn2Lo
				k = -1
			}
		} else {
			if xsb == 0 {
				k = int32(float64(exInvln2*x) + 0.5)
			} else {
				k = int32(float64(exInvln2*x) - 0.5)
			}
			t = float64(k)
			hi = x - float64(t*fdLn2Hi) // t*ln2_hi is exact here
			lo = float64(t * fdLn2Lo)
		}
		x = hi - lo
		c = (hi - x) - lo
	} else if hx < 0x3c900000 { // when |x|<2**-54, return x
		t = fdHuge + x // return x with inexact flags when x!=0
		return x - (t - (fdHuge + x))
	} else {
		k = 0
	}

	// x is now in primary range
	hfx := float64(0.5 * x)
	hxs := float64(x * hfx)
	r1 := 1 + float64(hxs*(emQ1+float64(hxs*(emQ2+float64(hxs*(emQ3+float64(hxs*(emQ4+float64(hxs*emQ5)))))))))
	t = 3.0 - float64(r1*hfx)
	e := float64(hxs * ((r1 - t) / (6.0 - float64(x*t))))
	if k == 0 {
		return x - (float64(x*e) - hxs) // c is 0
	}
	e = float64(x*(e-c)) - c
	e -= hxs
	if k == -1 {
		return float64(0.5*(x-e)) - 0.5
	}
	if k == 1 {
		if x < -0.25 {
			return float64(-2.0 * (e - (x + 0.5)))
		}
		return 1 + float64(2.0*(x-e))
	}
	if k <= -2 || k > 56 { // suffice to return exp(x)-1
		y = 1 - (e - x)
		y = withHi(y, hiWord(y)+(k<<20)) // add k to y's exponent
		return y - 1
	}
	if k < 20 {
		t = fromWords(0x3ff00000-(0x200000>>k), 0) // t=1-2^-k
		y = t - (e - x)
		y = withHi(y, hiWord(y)+(k<<20)) // add k to y's exponent
	} else {
		t = fromWords((0x3ff-k)<<20, 0) // 2^-k
		y = x - (e + t)
		y += 1
		y = withHi(y, hiWord(y)+(k<<20)) // add k to y's exponent
	}
	return y
}

// --- sinh, cosh, tanh ---

func fdSinh(x float64) float64 {
	jx := hiWord(x)
	ix := jx & 0x7fffffff

	// x is INF or NaN
	if ix >= 0x7ff00000 {
		return x + x
	}
	h := 0.5
	if jx < 0 {
		h = -h
	}
	// |x| in [0,22], return sign(x)*0.5*(E+E/(E+1)))
	if ix < 0x40360000 { // |x|<22
		if ix < 0x3e300000 { // |x|<2**-28
			if 1.0e307+x > 1 {
				return x // sinh(tiny) = tiny with inexact
			}
		}
		t := fdExpm1(math.Abs(x))
		if ix < 0x3ff00000 {
			return float64(h * (float64(2.0*t) - float64(t*t)/(t+1)))
		}
		return float64(h * (t + t/(t+1)))
	}
	// |x| in [22, log(maxdouble)] return 0.5*exp(|x|)
	if ix < 0x40862E42 {
		return float64(h * fdExp(math.Abs(x)))
	}
	// |x| in [log(maxdouble), overflowthresold]
	lx := loWord(x)
	if ix < 0x408633CE || (ix == 0x408633ce && lx <= 0x8fb9f87d) {
		w := fdExp(float64(0.5 * math.Abs(x)))
		t := float64(h * w)
		return float64(t * w)
	}
	// |x| > overflowthresold, sinh(x) overflow
	return float64(x * 1.0e307)
}

func fdCosh(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff

	// x is INF or NaN
	if ix >= 0x7ff00000 {
		return float64(x * x)
	}
	// |x| in [0,0.5*ln2], return 1+expm1(|x|)^2/(2*exp(|x|))
	if ix < 0x3fd62e43 {
		t := fdExpm1(math.Abs(x))
		w := 1 + t
		if ix < 0x3c800000 {
			return w // cosh(tiny) = 1
		}
		return 1 + (float64(t*t))/(w+w)
	}
	// |x| in [0.5*ln2,22], return (exp(|x|)+1/exp(|x|)/2;
	if ix < 0x40360000 {
		t := fdExp(math.Abs(x))
		return float64(0.5*t) + 0.5/t
	}
	// |x| in [22, log(maxdouble)] return half*exp(|x|)
	if ix < 0x40862E42 {
		return float64(0.5 * fdExp(math.Abs(x)))
	}
	// |x| in [log(maxdouble), overflowthresold]
	lx := loWord(x)
	if ix < 0x408633CE || (ix == 0x408633ce && lx <= 0x8fb9f87d) {
		w := fdExp(float64(0.5 * math.Abs(x)))
		t := float64(0.5 * w)
		return float64(t * w)
	}
	// |x| > overflowthresold, cosh(x) overflow
	return math.Inf(1)
}

func fdTanh(x float64) float64 {
	var z float64
	jx := hiWord(x)
	ix := jx & 0x7fffffff

	// x is INF or NaN
	if ix >= 0x7ff00000 {
		if jx >= 0 {
			return 1/x + 1 // tanh(+-inf)=+-1
		}
		return 1/x - 1 // tanh(NaN) = NaN
	}
	if ix < 0x40360000 { // |x|<22
		if ix < 0x3c800000 { // |x|<2**-55
			return float64(x * (1 + x)) // tanh(small) = small
		}
		if ix >= 0x3ff00000 { // |x|>=1
			t := fdExpm1(float64(2 * math.Abs(x)))
			z = 1 - 2/(t+2)
		} else {
			t := fdExpm1(float64(-2 * math.Abs(x)))
			z = -t / (t + 2)
		}
	} else { // |x| > 22, return +-1
		z = 1 - fdTiny // raised inexact flag
	}
	if jx >= 0 {
		return z
	}
	return -z
}

// --- cbrt, hypot, pow, IEEEremainder ---

const (
	cbB1 = 715094163                   // B1 = (682-0.03306235651)*2**20
	cbB2 = 696219795                   // B2 = (664-0.03306235651)*2**20
	cbC  = 5.42857142857142815906e-01  // 19/35     = 0x3FE15F15, 0xF15F15F1
	cbD  = -7.05306122448979611050e-01 // -864/1225 = 0xBFE691DE, 0x2532C834
	cbE  = 1.41428571428571436819e+00  // 99/70     = 0x3FF6A0EA, 0x0EA0EA0F
	cbF  = 1.60714285714285720630e+00  // 45/28     = 0x3FF9B6DB, 0x6DB6DB6E
	cbG  = 3.57142857142857150787e-01  // 5/14      = 0x3FD6DB6D, 0xB6DB6DB7
)

func fdCbrt(x float64) float64 {
	hx := hiWord(x)                 // high word of x
	sign := uint32(hx) & 0x80000000 // sign= sign(x)
	hx ^= int32(sign)
	if hx >= 0x7ff00000 {
		return x + x // cbrt(NaN,INF) is itself
	}
	if (uint32(hx) | loWord(x)) == 0 {
		return x // cbrt(0) is itself
	}
	x = withHi(x, hx) // x <- |x|
	// rough cbrt to 5 bits
	var t float64
	if hx < 0x00100000 { // subnormal number
		t = fromWords(0x43500000, 0) // set t= 2**54
		t = float64(t * x)
		t = withHi(t, int32(uint32(hiWord(t)/3)+cbB2))
	} else {
		t = fromWords(int32(uint32(hx/3)+cbB1), 0)
	}

	// new cbrt to 23 bits, may be implemented in single precision
	r := float64(t*t) / x
	s := cbC + float64(r*t)
	t = float64(t * (cbG + cbF/(s+cbE+cbD/s)))

	// chopped to 20 bits and make it larger than cbrt(x)
	t = fromWords(hiWord(t)+1, 0)

	// one step newton iteration to 53 bits with error less than 0.667 ulps
	s = float64(t * t) // t*t is exact
	r = x / s
	w := t + t
	r = (r - t) / (w + r) // r-s is exact
	t = t + float64(t*r)

	// retore the sign bit
	return withHi(t, hiWord(t)|int32(sign))
}

func fdHypot(x, y float64) float64 {
	var a, b float64
	ha := hiWord(x) & 0x7fffffff // high word of  x
	hb := hiWord(y) & 0x7fffffff // high word of  y
	if hb > ha {
		a, b = y, x
		ha, hb = hb, ha
	} else {
		a, b = x, y
	}
	a = withHi(a, ha) // a <- |a|
	b = withHi(b, hb) // b <- |b|
	if ha-hb > 0x3c00000 {
		return a + b // x/y > 2**60
	}
	k := int32(0)
	if ha > 0x5f300000 { // a>2**500
		if ha >= 0x7ff00000 { // Inf or NaN
			w := a + b // for sNaN
			if (uint32(ha&0xfffff) | loWord(a)) == 0 {
				w = a
			}
			if (uint32(hb^0x7ff00000) | loWord(b)) == 0 {
				w = b
			}
			return w
		}
		// scale a and b by 2**-600
		ha -= 0x25800000
		hb -= 0x25800000
		k += 600
		a = withHi(a, ha)
		b = withHi(b, hb)
	}
	if hb < 0x20b00000 { // b < 2**-500
		if hb <= 0x000fffff { // subnormal b or 0
			if (uint32(hb) | loWord(b)) == 0 {
				return a
			}
			t1 := fromWords(0x7fd00000, 0) // t1=2^1022
			b = float64(b * t1)
			a = float64(a * t1)
			k -= 1022
		} else { // scale a and b by 2^600
			ha += 0x25800000 // a *= 2^600
			hb += 0x25800000 // b *= 2^600
			k -= 600
			a = withHi(a, ha)
			b = withHi(b, hb)
		}
	}
	// medium size a and b
	w := a - b
	if w > b {
		t1 := fromWords(ha, 0)
		t2 := a - t1
		w = math.Sqrt(float64(t1*t1) - (float64(b*(-b)) - float64(t2*(a+t1))))
	} else {
		a = a + a
		y1 := fromWords(hb, 0)
		y2 := b - y1
		t1 := fromWords(ha+0x00100000, 0)
		t2 := a - t1
		w = math.Sqrt(float64(t1*y1) - (float64(w*(-w)) - (float64(t1*y2) + float64(t2*b))))
	}
	if k != 0 {
		t1 := fromWords(0x3ff00000+(k<<20), 0)
		return float64(t1 * w)
	}
	return w
}

var (
	pwBp  = [2]float64{1.0, 1.5}
	pwDpH = [2]float64{0.0, 5.84962487220764160156e-01} // 0x3FE2B803, 0x40000000
	pwDpL = [2]float64{0.0, 1.35003920212974897128e-08} // 0x3E4CFDEB, 0x43CFD006
)

const (
	pwTwo53  = 9007199254740992.0          // 0x43400000, 0x00000000
	pwL1     = 5.99999999999994648725e-01  // 0x3FE33333, 0x33333303
	pwL2     = 4.28571428578550184252e-01  // 0x3FDB6DB6, 0xDB6FABFF
	pwL3     = 3.33333329818377432918e-01  // 0x3FD55555, 0x518F264D
	pwL4     = 2.72728123808534006489e-01  // 0x3FD17460, 0xA91D4101
	pwL5     = 2.30660745775561754067e-01  // 0x3FCD864A, 0x93C9DB65
	pwL6     = 2.06975017800338417784e-01  // 0x3FCA7E28, 0x4A454EEF
	pwLg2    = 6.93147180559945286227e-01  // 0x3FE62E42, 0xFEFA39EF
	pwLg2H   = 6.93147182464599609375e-01  // 0x3FE62E43, 0x00000000
	pwLg2L   = -1.90465429995776804525e-09 // 0xBE205C61, 0x0CA86C39
	pwOvt    = 8.0085662595372944372e-17   // -(1024-log2(ovfl+.5ulp))
	pwCp     = 9.61796693925975554329e-01  // 0x3FEEC709, 0xDC3A03FD =2/(3ln2)
	pwCpH    = 9.61796700954437255859e-01  // 0x3FEEC709, 0xE0000000 =(float)cp
	pwCpL    = -7.02846165095275826516e-09 // 0xBE3E2FE0, 0x145B01F5 =tail of cp_h
	pwIvln2  = 1.44269504088896338700e+00  // 0x3FF71547, 0x652B82FE =1/ln2
	pwIvln2H = 1.44269502162933349609e+00  // 0x3FF71547, 0x60000000 =24b 1/ln2
	pwIvln2L = 1.92596299112661746887e-08  // 0x3E54AE0B, 0xF85DDF44 =1/ln2 tail
)

func fdPow(x, y float64) float64 {
	var z, ax, zH, zL, pH, pL float64
	var y1, t1, t2, r, s, t, u, v, w float64
	var i, j, k, yisint, n int32
	hx := hiWord(x)
	lx := loWord(x)
	hy := hiWord(y)
	ly := loWord(y)
	ix := hx & 0x7fffffff
	iy := hy & 0x7fffffff

	// y==zero: x**0 = 1
	if (uint32(iy) | ly) == 0 {
		return 1
	}
	// +-NaN return x+y
	if ix > 0x7ff00000 || (ix == 0x7ff00000 && lx != 0) || iy > 0x7ff00000 || (iy == 0x7ff00000 && ly != 0) {
		return x + y
	}

	// determine if y is an odd int when x < 0
	// yisint = 0	... y is not an integer
	// yisint = 1	... y is an odd int
	// yisint = 2	... y is an even int
	yisint = 0
	if hx < 0 {
		if iy >= 0x43400000 {
			yisint = 2 // even integer y
		} else if iy >= 0x3ff00000 {
			k = (iy >> 20) - 0x3ff // exponent
			if k > 20 {
				jj := ly >> uint(52-k)
				if jj<<uint(52-k) == ly {
					yisint = 2 - int32(jj&1)
				}
			} else if ly == 0 {
				j = iy >> uint(20-k)
				if j<<uint(20-k) == iy {
					yisint = 2 - (j & 1)
				}
			}
		}
	}

	// special value of y
	if ly == 0 {
		if iy == 0x7ff00000 { // y is +-inf
			if (uint32(ix-0x3ff00000) | lx) == 0 {
				return y - y // inf**+-1 is NaN
			} else if ix >= 0x3ff00000 { // (|x|>1)**+-inf = inf,0
				if hy >= 0 {
					return y
				}
				return 0
			}
			// (|x|<1)**-,+inf = inf,0
			if hy < 0 {
				return -y
			}
			return 0
		}
		if iy == 0x3ff00000 { // y is  +-1
			if hy < 0 {
				return 1 / x
			}
			return x
		}
		if hy == 0x40000000 {
			return float64(x * x) // y is  2
		}
		if hy == 0x3fe00000 { // y is  0.5
			if hx >= 0 { // x >= +0
				return math.Sqrt(x)
			}
		}
	}

	ax = math.Abs(x)
	// special value of x
	if lx == 0 {
		if ix == 0x7ff00000 || ix == 0 || ix == 0x3ff00000 {
			z = ax // x is +-0,+-inf,+-1
			if hy < 0 {
				z = 1 / z // z = (1/|x|)
			}
			if hx < 0 {
				if ((ix - 0x3ff00000) | yisint) == 0 {
					z = (z - z) / (z - z) // (-1)**non-int is NaN
				} else if yisint == 1 {
					z = -z // (x<0)**odd = -(|x|**odd)
				}
			}
			return z
		}
	}

	n = (hx >> 31) + 1

	// (x<0)**(non-int) is NaN
	if (n | yisint) == 0 {
		return (x - x) / (x - x)
	}

	s = 1 // s (sign of result -ve**odd) = -1 else = 1
	if (n | (yisint - 1)) == 0 {
		s = -1 // (-ve)**(odd int)
	}

	// |y| is huge
	if iy > 0x41e00000 { // if |y| > 2**31
		if iy > 0x43f00000 { // if |y| > 2**64, must o/uflow
			if ix <= 0x3fefffff {
				if hy < 0 {
					return float64(fdHuge * fdHuge)
				}
				return float64(fdTiny * fdTiny)
			}
			if ix >= 0x3ff00000 {
				if hy > 0 {
					return float64(fdHuge * fdHuge)
				}
				return float64(fdTiny * fdTiny)
			}
		}
		// over/underflow if x is not close to one
		if ix < 0x3fefffff {
			if hy < 0 {
				return float64(float64(s*fdHuge) * fdHuge)
			}
			return float64(float64(s*fdTiny) * fdTiny)
		}
		if ix > 0x3ff00000 {
			if hy > 0 {
				return float64(float64(s*fdHuge) * fdHuge)
			}
			return float64(float64(s*fdTiny) * fdTiny)
		}
		// now |1-x| is tiny <= 2**-20, suffice to compute
		// log(x) by x-x^2/2+x^3/3-x^4/4
		t = ax - 1 // t has 20 trailing zeros
		w = float64((float64(t * t)) * (0.5 - float64(t*(0.3333333333333333333333-float64(t*0.25)))))
		u = float64(pwIvln2H * t) // ivln2_h has 21 sig. bits
		v = float64(t*pwIvln2L) - float64(w*pwIvln2)
		t1 = withLo(u+v, 0)
		t2 = v - (t1 - u)
	} else {
		n = 0
		// take care subnormal number
		if ix < 0x00100000 {
			ax = float64(ax * pwTwo53)
			n -= 53
			ix = hiWord(ax)
		}
		n += (ix >> 20) - 0x3ff
		j = ix & 0x000fffff
		// determine interval
		ix = j | 0x3ff00000 // normalize ix
		if j <= 0x3988E {
			k = 0 // |x|<sqrt(3/2)
		} else if j < 0xBB67A {
			k = 1 // |x|<sqrt(3)
		} else {
			k = 0
			n++
			ix -= 0x00100000
		}
		ax = withHi(ax, ix)

		// compute ss = s_h+s_l = (x-1)/(x+1) or (x-1.5)/(x+1.5)
		u = ax - pwBp[k] // bp[0]=1.0, bp[1]=1.5
		v = 1 / (ax + pwBp[k])
		ss := float64(u * v)
		sH := withLo(ss, 0)
		// t_h=ax+bp[k] High
		tH := fromWords(((ix>>1)|0x20000000)+0x00080000+(k<<18), 0)
		tL := ax - (tH - pwBp[k])
		sL := float64(v * ((u - float64(sH*tH)) - float64(sH*tL)))
		// compute log(ax)
		s2 := float64(ss * ss)
		r = float64(float64(s2*s2) * (pwL1 + float64(s2*(pwL2+float64(s2*(pwL3+float64(s2*(pwL4+float64(s2*(pwL5+float64(s2*pwL6)))))))))))
		r += float64(sL * (sH + ss))
		s2 = float64(sH * sH)
		tH = withLo(3.0+s2+r, 0)
		tL = r - ((tH - 3.0) - s2)
		// u+v = ss*(1+...)
		u = float64(sH * tH)
		v = float64(sL*tH) + float64(tL*ss)
		// 2/(3log2)*(ss+...)
		pH = withLo(u+v, 0)
		pL = v - (pH - u)
		zH = float64(pwCpH * pH) // cp_h+cp_l = 2/(3*log2)
		zL = float64(pwCpL*pH) + float64(pL*pwCp) + pwDpL[k]
		// log2(ax) = (ss+..)*2/(3*log2) = n + dp_h + z_h + z_l
		t = float64(n)
		t1 = withLo(((zH+zL)+pwDpH[k])+t, 0)
		t2 = zL - (((t1 - t) - pwDpH[k]) - zH)
	}

	// split up y into y1+y2 and compute (y1+y2)*(t1+t2)
	y1 = withLo(y, 0)
	pL = float64((y-y1)*t1) + float64(y*t2)
	pH = float64(y1 * t1)
	z = pL + pH
	j = hiWord(z)
	i = int32(loWord(z))
	if j >= 0x40900000 { // z >= 1024
		if ((j - 0x40900000) | i) != 0 { // if z > 1024
			return float64(float64(s*fdHuge) * fdHuge) // overflow
		}
		if pL+pwOvt > z-pH {
			return float64(float64(s*fdHuge) * fdHuge) // overflow
		}
	} else if (j & 0x7fffffff) >= 0x4090cc00 { // z <= -1075
		if ((j - -0x3f6f3400) | i) != 0 { // z < -1075; 0xc090cc00
			return float64(float64(s*fdTiny) * fdTiny) // underflow
		}
		if pL <= z-pH {
			return float64(float64(s*fdTiny) * fdTiny) // underflow
		}
	}
	// compute 2**(p_h+p_l)
	i = j & 0x7fffffff
	k = (i >> 20) - 0x3ff
	n = 0
	if i > 0x3fe00000 { // if |z| > 0.5, set n = [z+0.5]
		n = j + (0x00100000 >> uint(k+1))
		k = ((n & 0x7fffffff) >> 20) - 0x3ff // new k for n
		t = fromWords(n&^(0x000fffff>>uint(k)), 0)
		n = ((n & 0x000fffff) | 0x00100000) >> uint(20-k)
		if j < 0 {
			n = -n
		}
		pH -= t
	}
	t = withLo(pL+pH, 0)
	u = float64(t * pwLg2H)
	v = float64((pL-(t-pH))*pwLg2) + float64(t*pwLg2L)
	z = u + v
	w = v - (z - u)
	t = float64(z * z)
	t1 = z - float64(t*(exP1+float64(t*(exP2+float64(t*(exP3+float64(t*(exP4+float64(t*exP5)))))))))
	r = float64(z*t1)/(t1-2) - (w + float64(z*w))
	z = 1 - (r - z)
	j = hiWord(z)
	j += n << 20
	if (j >> 20) <= 0 {
		z = fdScalbn(z, n) // subnormal output
	} else {
		z = withHi(z, hiWord(z)+(n<<20))
	}
	return float64(s * z)
}

func fdRemainder(x, p float64) float64 {
	hx := hiWord(x) // high word of x
	lx := loWord(x) // low  word of x
	hp := hiWord(p) // high word of p
	lp := loWord(p) // low  word of p
	sx := uint32(hx) & 0x80000000
	hp &= 0x7fffffff
	hx &= 0x7fffffff

	// purge off exception values
	if (uint32(hp) | lp) == 0 {
		return (float64(x * p)) / (float64(x * p)) // p = 0
	}
	if hx >= 0x7ff00000 || // x not finite
		(hp >= 0x7ff00000 && (uint32(hp-0x7ff00000)|lp) != 0) { // p is NaN
		return (float64(x * p)) / (float64(x * p))
	}

	if hp <= 0x7fdfffff {
		x = math.Mod(x, p+p) // now x < 2p
	}
	if (uint32(hx-hp) | (lx - lp)) == 0 {
		return float64(0 * x)
	}
	x = math.Abs(x)
	p = math.Abs(p)
	if hp < 0x00200000 {
		if x+x > p {
			x -= p
			if x+x >= p {
				x -= p
			}
		}
	} else {
		pHalf := float64(0.5 * p)
		if x > pHalf {
			x -= p
			if x >= pHalf {
				x -= p
			}
		}
	}
	return withHi(x, hiWord(x)^int32(sx))
}
