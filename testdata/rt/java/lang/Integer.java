// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class Integer extends Number implements Comparable<Integer> {
	public static final Class<Integer> TYPE = (Class<Integer>) Class.getPrimitiveClass("int");

	public static final int MIN_VALUE = 0x80000000;
	public static final int MAX_VALUE = 0x7fffffff;

	private static final Integer[] cache = new Integer[256];

	private final int value;

	public Integer(int value) {
		this.value = value;
	}

	public static Integer valueOf(int i) {
		if (i >= -128 && i <= 127) {
			synchronized (cache) {
				Integer v = cache[i + 128];
				if (v == null) {
					v = new Integer(i);
					cache[i + 128] = v;
				}
				return v;
			}
		}
		return new Integer(i);
	}

	public static String toString(int i) {
		return Long.toString(i, 10);
	}

	public static String toString(int i, int radix) {
		return Long.toString(i, radix);
	}

	public static String toHexString(int i) {
		return toUnsignedString(i, 4);
	}

	public static String toBinaryString(int i) {
		return toUnsignedString(i, 1);
	}

	private static String toUnsignedString(int i, int shift) {
		char[] buf = new char[32];
		int pos = 32;
		int mask = (1 << shift) - 1;
		do {
			buf[--pos] = Character.forDigit(i & mask, 1 << shift);
			i >>>= shift;
		} while (i != 0);
		return new String(buf, pos, 32 - pos);
	}

	public static int parseInt(String s) {
		return parseInt(s, 10);
	}

	public static int parseInt(String s, int radix) {
		long v = Long.parseLong(s, radix);
		if (v < MIN_VALUE || v > MAX_VALUE) {
			throw new NumberFormatException("For input string: \"" + s + "\"");
		}
		return (int) v;
	}

	public int intValue() {
		return value;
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
		return value;
	}

	public boolean equals(Object obj) {
		return obj instanceof Integer && value == ((Integer) obj).intValue();
	}

	public int compareTo(Integer other) {
		return value < other.value ? -1 : (value == other.value ? 0 : 1);
	}

	public String toString() {
		return toString(value);
	}
}
