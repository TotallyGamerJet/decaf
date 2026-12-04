// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

// Arith prints the results of Java arithmetic at its edge cases. Floating
// point results are printed as bits so that the output does not depend on
// Double.toString, with every NaN as the canonical one: which NaN an
// operation gives is up to the hardware.
public class Arith {
	static int[] ints = {0, 1, -1, 2, -2, 7, -7, 31, 32, 33, 0x7fffffff, 0x80000000, 0x12345678, 0xdeadbeef};
	static long[] longs = {0L, 1L, -1L, 3L, -3L, 63L, 64L, 65L, 0x7fffffffffffffffL, 0x8000000000000000L, 0x123456789abcdef0L};
	static float[] floats = {0f, -0f, 1f, -1f, 0.5f, 1.5f, 2.5f, -2.5f, 3.7f, 1e10f, -1e10f, 3e9f, Float.MAX_VALUE,
			Float.MIN_VALUE, 1f / 0f, -1f / 0f, 0f / 0f};
	static double[] doubles = {0d, -0d, 1d, -1d, 0.5, 1.5, 2.5, -2.5, 3.7, 1e10, -1e10, 1e19, -1e19, 3e9,
			Double.MAX_VALUE, Double.MIN_VALUE, 1d / 0d, -1d / 0d, 0d / 0d, 1e300};

	static String f(float f) {
		return Integer.toHexString(Float.floatToIntBits(f));
	}

	static String d(double d) {
		return Long.toHexString(Double.doubleToLongBits(d));
	}

	public static void main(String[] args) {
		StringBuilder sb = new StringBuilder();
		for (int i = 0; i < ints.length; i++) {
			int a = ints[i];
			sb.setLength(0);
			sb.append(a).append(": neg=").append(-a).append(" i2b=").append((byte) a).append(" i2c=").append((int) (char) a)
					.append(" i2s=").append((short) a).append(" i2l=").append((long) a).append(" i2f=").append(f((float) a))
					.append(" i2d=").append(d((double) a)).append(" ~=").append(~a);
			System.out.println(sb);
			for (int j = 0; j < ints.length; j++) {
				int b = ints[j];
				sb.setLength(0);
				sb.append(' ').append(b).append(": + ").append(a + b).append(" - ").append(a - b).append(" * ").append(a * b)
						.append(" & ").append(a & b).append(" | ").append(a | b).append(" ^ ").append(a ^ b).append(" << ")
						.append(a << b).append(" >> ").append(a >> b).append(" >>> ").append(a >>> b);
				if (b != 0) {
					sb.append(" / ").append(a / b).append(" % ").append(a % b);
				}
				sb.append(a < b ? " lt" : a == b ? " eq" : " gt");
				System.out.println(sb);
			}
		}
		for (int i = 0; i < longs.length; i++) {
			long a = longs[i];
			sb.setLength(0);
			sb.append(a).append("L: neg=").append(-a).append(" l2i=").append((int) a).append(" l2f=").append(f((float) a))
					.append(" l2d=").append(d((double) a));
			System.out.println(sb);
			for (int j = 0; j < longs.length; j++) {
				long b = longs[j];
				sb.setLength(0);
				sb.append(' ').append(b).append(": + ").append(a + b).append(" - ").append(a - b).append(" * ").append(a * b)
						.append(" & ").append(a & b).append(" | ").append(a | b).append(" ^ ").append(a ^ b).append(" << ")
						.append(a << b).append(" >> ").append(a >> b).append(" >>> ").append(a >>> b);
				if (b != 0) {
					sb.append(" / ").append(a / b).append(" % ").append(a % b);
				}
				sb.append(a < b ? " lt" : a == b ? " eq" : " gt");
				System.out.println(sb);
			}
		}
		for (int i = 0; i < floats.length; i++) {
			float a = floats[i];
			sb.setLength(0);
			sb.append(f(a)).append(": neg=").append(f(-a)).append(" f2i=").append((int) a).append(" f2l=").append((long) a)
					.append(" f2d=").append(d((double) a));
			System.out.println(sb);
			for (int j = 0; j < floats.length; j++) {
				float b = floats[j];
				sb.setLength(0);
				sb.append(' ').append(f(b)).append(": + ").append(f(a + b)).append(" - ").append(f(a - b)).append(" * ")
						.append(f(a * b)).append(" / ").append(f(a / b)).append(" % ").append(f(a % b))
						.append(a < b ? " lt" : "").append(a > b ? " gt" : "").append(a == b ? " eq" : "")
						.append(a <= b ? " le" : "").append(a >= b ? " ge" : "").append(a != b ? " ne" : "");
				System.out.println(sb);
			}
		}
		for (int i = 0; i < doubles.length; i++) {
			double a = doubles[i];
			sb.setLength(0);
			sb.append(d(a)).append(": neg=").append(d(-a)).append(" d2i=").append((int) a).append(" d2l=").append((long) a)
					.append(" d2f=").append(f((float) a));
			System.out.println(sb);
			for (int j = 0; j < doubles.length; j++) {
				double b = doubles[j];
				sb.setLength(0);
				sb.append(' ').append(d(b)).append(": + ").append(d(a + b)).append(" - ").append(d(a - b)).append(" * ")
						.append(d(a * b)).append(" / ").append(d(a / b)).append(" % ").append(d(a % b))
						.append(a < b ? " lt" : "").append(a > b ? " gt" : "").append(a == b ? " eq" : "")
						.append(a <= b ? " le" : "").append(a >= b ? " ge" : "").append(a != b ? " ne" : "");
				System.out.println(sb);
			}
		}
		// Overflowing increments and compound assignments.
		int x = 0x7fffffff;
		x++;
		System.out.println(x);
		byte by = 127;
		by += 1;
		System.out.println(by);
		char ch = 0;
		ch--;
		System.out.println((int) ch);
		short sh = -32768;
		sh -= 1;
		System.out.println(sh);
		long big = 1L << 62;
		big *= 4;
		System.out.println(big);
		System.out.println(Math.sqrt(2.0) == 1.4142135623730951);
		System.out.println(d(Math.sqrt(-1.0)));
		try {
			System.out.println(1 / (ints[0]));
		} catch (ArithmeticException e) {
			System.out.println(e.getMessage());
		}
		try {
			System.out.println(1L % (longs[0]));
		} catch (ArithmeticException e) {
			System.out.println(e.getMessage());
		}
		// Strictfp double rounding.
		double tiny = Double.MIN_VALUE;
		System.out.println(d(tiny * 0.5) + " " + d(tiny / 2 * 2) + " " + d(Double.MAX_VALUE * 2 / 2));
		float ft = 1e-45f;
		System.out.println(f(ft * 0.5f) + " " + f(ft * 1.5f) + " " + f(3.4e38f * 10f / 10f));
		// Decimal formatting of a few values that need no rounding decisions.
		System.out.println(0.5 + " " + 1.0 + " " + -2.25 + " " + 100.0 + " " + 1.0E10 + " " + 1.0E-5 + " " + 0.001);
		System.out.println(0.5f + " " + 1.0f + " " + -2.25f + " " + 1.0E10f + " " + 0.1f + " " + 0.1);
		System.out.println(Double.NaN + " " + (1 / 0.0) + " " + (-1 / 0.0) + " " + -0.0 + " " + Float.NaN);
	}
}
