// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class Long extends Number implements Comparable<Long> {
	public static final Class<Long> TYPE = (Class<Long>) Class.getPrimitiveClass("long");

	public static final long MIN_VALUE = 0x8000000000000000L;
	public static final long MAX_VALUE = 0x7fffffffffffffffL;

	private final long value;

	public Long(long value) {
		this.value = value;
	}

	public static Long valueOf(long l) {
		return new Long(l);
	}

	public static String toString(long i) {
		return toString(i, 10);
	}

	public static String toString(long i, int radix) {
		if (radix < 2 || radix > 36) {
			radix = 10;
		}
		char[] buf = new char[65];
		int pos = 65;
		boolean negative = i < 0;
		if (!negative) {
			i = -i;
		}
		// Work with the negative value, which has a larger range.
		do {
			buf[--pos] = Character.forDigit((int) -(i % radix), radix);
			i /= radix;
		} while (i != 0);
		if (negative) {
			buf[--pos] = '-';
		}
		return new String(buf, pos, 65 - pos);
	}

	public static String toHexString(long i) {
		char[] buf = new char[16];
		int pos = 16;
		do {
			buf[--pos] = Character.forDigit((int) (i & 15), 16);
			i >>>= 4;
		} while (i != 0);
		return new String(buf, pos, 16 - pos);
	}

	public static long parseLong(String s) {
		return parseLong(s, 10);
	}

	public static long parseLong(String s, int radix) {
		if (s == null) {
			throw new NumberFormatException("null");
		}
		int n = s.length();
		if (n == 0) {
			throw new NumberFormatException("For input string: \"\"");
		}
		int i = 0;
		boolean negative = false;
		char first = s.charAt(0);
		if (first == '-' || first == '+') {
			negative = first == '-';
			i++;
			if (n == 1) {
				throw new NumberFormatException("For input string: \"" + s + "\"");
			}
		}
		long limit = negative ? MIN_VALUE : -MAX_VALUE;
		long result = 0;
		for (; i < n; i++) {
			int d = Character.digit(s.charAt(i), radix);
			if (d < 0 || result < (limit + d) / radix) {
				throw new NumberFormatException("For input string: \"" + s + "\"");
			}
			result = result * radix - d;
			if (result < limit) {
				throw new NumberFormatException("For input string: \"" + s + "\"");
			}
		}
		return negative ? result : -result;
	}

	public int intValue() {
		return (int) value;
	}

	public long longValue() {
		return value;
	}

	public float floatValue() {
		return value;
	}

	public double doubleValue() {
		return value;
	}

	public int hashCode() {
		return (int) (value ^ (value >>> 32));
	}

	public boolean equals(Object obj) {
		return obj instanceof Long && value == ((Long) obj).longValue();
	}

	public int compareTo(Long other) {
		return value < other.value ? -1 : (value == other.value ? 0 : 1);
	}

	public String toString() {
		return toString(value);
	}
}
