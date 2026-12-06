// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package lib;

import java.math.*;
import java.util.*;

// Numbers exercises java.math, java.lang.StrictMath and the exact methods
// of java.lang.Math.
public class Numbers {
	public static void main(String[] args) {
		BigInteger f = BigInteger.ONE;
		for (int i = 2; i <= 50; i++) {
			f = f.multiply(BigInteger.valueOf(i));
		}
		System.out.println(f + " " + f.bitLength() + " " + f.bitCount() + " " + f.toString(36) + " " + f.getLowestSetBit());
		BigInteger p = new BigInteger("170141183460469231731687303715884105727");
		System.out.println(p.isProbablePrime(50) + " " + p.add(BigInteger.ONE).isProbablePrime(50) + " " + BigInteger.valueOf(3).modPow(BigInteger.valueOf(1000), p) + " " + BigInteger.valueOf(17).modInverse(p));
		BigInteger[] qr = f.divideAndRemainder(p);
		System.out.println(qr[0] + " " + qr[1] + " " + f.gcd(p.subtract(BigInteger.ONE)) + " " + f.negate().shiftRight(100) + " " + f.negate().and(BigInteger.valueOf(0xffff)) + " " + f.xor(p).testBit(7));
		System.out.println(new BigInteger("-ff", 16) + " " + Arrays.toString(BigInteger.valueOf(-129).toByteArray()) + " " + new BigInteger(1, new byte[] { (byte) 0x80, 0 }) + " " + BigInteger.valueOf(Long.MAX_VALUE).add(BigInteger.ONE).longValue()
				+ " " + BigInteger.valueOf(-7).mod(BigInteger.valueOf(3)) + " " + BigInteger.valueOf(-7).remainder(BigInteger.valueOf(3)) + " " + new BigInteger("12345678901234567890").doubleValue() + " " + BigInteger.valueOf(6).compareTo(BigInteger.TEN));
		BigInteger r = new BigInteger(200, new Random(7));
		System.out.println(r.bitLength() <= 200);

		BigDecimal a = new BigDecimal("1234.5678");
		BigDecimal b = new BigDecimal("0.0003");
		System.out.println(a.add(b) + " " + a.subtract(b) + " " + a.multiply(b) + " " + a.divide(b, 10, RoundingMode.HALF_UP) + " " + a.divide(new BigDecimal("3"), MathContext.DECIMAL64));
		System.out.println(a.setScale(2, RoundingMode.HALF_EVEN) + " " + new BigDecimal("2.5").setScale(0, RoundingMode.HALF_EVEN) + " " + new BigDecimal("-2.5").setScale(0, RoundingMode.HALF_UP) + " " + a.scale() + " " + a.precision() + " " + a.unscaledValue()
				+ " " + a.negate().abs().equals(a) + " " + new BigDecimal("1.0").equals(new BigDecimal("1.00")) + " " + new BigDecimal("1.0").compareTo(new BigDecimal("1.00")));
		System.out.println(new BigDecimal(0.1) + " " + BigDecimal.valueOf(0.1) + " " + new BigDecimal("1E+5").toPlainString() + " " + new BigDecimal("0.000001234").toString() + " " + new BigDecimal("1E-10").toEngineeringString() + " " + new BigDecimal("123.4500").stripTrailingZeros()
				+ " " + new BigDecimal("100").stripTrailingZeros() + " " + new BigDecimal("12.345").round(new MathContext(3)) + " " + new BigDecimal("9.99").movePointLeft(3) + " " + BigDecimal.ONE.divide(new BigDecimal("8")) + " " + new BigDecimal("1.5").toBigInteger() + " " + new BigDecimal("2").pow(100));
		try {
			BigDecimal.ONE.divide(new BigDecimal("3"));
		} catch (ArithmeticException e) {
			System.out.println("non-terminating");
		}

		double[] xs = { 0.0, 0.5, -1.25, 3.0, 10.0, 1e-8, 700.0, -0.75, 2.5, 1e6 };
		StringBuilder sb = new StringBuilder();
		for (double x : xs) {
			sb.append(StrictMath.sin(x)).append(' ').append(StrictMath.cos(x)).append(' ').append(StrictMath.tan(x)).append(' ')
					.append(StrictMath.exp(x)).append(' ').append(StrictMath.log(Math.abs(x))).append(' ').append(StrictMath.log10(Math.abs(x))).append(' ')
					.append(StrictMath.atan(x)).append(' ').append(StrictMath.cbrt(x)).append(' ').append(StrictMath.sinh(x)).append(' ').append(StrictMath.tanh(x)).append(' ')
					.append(StrictMath.pow(x, 1.5)).append(' ').append(StrictMath.atan2(x, 2)).append(' ').append(StrictMath.hypot(x, 3)).append(' ')
					.append(StrictMath.expm1(x)).append(' ').append(StrictMath.log1p(Math.abs(x))).append('\n');
		}
		System.out.print(sb);
		System.out.println(Math.sqrt(2) + " " + Math.abs(-7) + " " + Math.max(-0.0, 0.0) + " " + Math.min(-0.0, 0.0) + " " + Math.round(2.5) + " " + Math.round(-2.5) + " " + Math.round(0.49999999999999994) + " " + Math.round(1.5f) + " " + Math.floor(-1.1) + " " + Math.ceil(-0.5)
				+ " " + Math.rint(2.5) + " " + Math.signum(-3.0) + " " + Math.ulp(1.0) + " " + Math.ulp(1.0f) + " " + Math.nextAfter(1.0, 2) + " " + Math.nextUp(1.0f) + " " + Math.copySign(3.0, -0.0) + " " + Math.getExponent(1000.0) + " " + Math.scalb(1.5, 4)
				+ " " + Math.IEEEremainder(10, 3) + " " + Math.toDegrees(Math.PI) + " " + Math.toRadians(180) + " " + StrictMath.asin(0.5) + " " + StrictMath.acos(-0.5) + " " + StrictMath.cosh(2));
		System.out.println((int) 3.99e10 + " " + (long) -1e30 + " " + (int) Double.NaN + " " + (char) 65.7 + " " + (byte) 300 + " " + (short) -40000 + " " + (float) 1e40 + " " + (5 / -2) + " " + (5 % -2) + " " + (-5.5 % 2) + " " + (1.0 / 0) + " " + (0.0 / 0 == 0.0 / 0) + " " + (Integer.MIN_VALUE / -1));
		Random rnd = new Random(12345);
		System.out.println(rnd.nextInt() + " " + rnd.nextInt(100) + " " + rnd.nextLong() + " " + rnd.nextDouble() + " " + rnd.nextBoolean() + " " + rnd.nextFloat() + " " + rnd.nextGaussian());
	}
}
