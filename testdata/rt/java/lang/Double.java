// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

// Double.toString is native here, implemented by the test harness; the JDK
// writes it in Java.
public final class Double extends Number implements Comparable<Double> {
	public static final Class<Double> TYPE = (Class<Double>) Class.getPrimitiveClass("double");

	public static final double POSITIVE_INFINITY = 1.0 / 0.0;
	public static final double NEGATIVE_INFINITY = -1.0 / 0.0;
	public static final double NaN = 0.0d / 0.0;
	public static final double MAX_VALUE = 0x1.fffffffffffffP+1023;
	public static final double MIN_VALUE = 0x0.0000000000001P-1022;

	private final double value;

	public Double(double value) {
		this.value = value;
	}

	public static Double valueOf(double d) {
		return new Double(d);
	}

	public static native String toString(double d);

	public static boolean isNaN(double v) {
		return v != v;
	}

	public static boolean isInfinite(double v) {
		return v == POSITIVE_INFINITY || v == NEGATIVE_INFINITY;
	}

	public static long doubleToLongBits(double value) {
		if (isNaN(value)) {
			return 0x7ff8000000000000L;
		}
		return doubleToRawLongBits(value);
	}

	public static native long doubleToRawLongBits(double value);

	public static native double longBitsToDouble(long bits);

	public static int compare(double d1, double d2) {
		if (d1 < d2) {
			return -1;
		}
		if (d1 > d2) {
			return 1;
		}
		long a = doubleToLongBits(d1);
		long b = doubleToLongBits(d2);
		return a == b ? 0 : (a < b ? -1 : 1);
	}

	public int intValue() {
		return (int) value;
	}

	public long longValue() {
		return (long) value;
	}

	public float floatValue() {
		return (float) value;
	}

	public double doubleValue() {
		return value;
	}

	public int hashCode() {
		long bits = doubleToLongBits(value);
		return (int) (bits ^ (bits >>> 32));
	}

	public boolean equals(Object obj) {
		return obj instanceof Double && doubleToLongBits(((Double) obj).value) == doubleToLongBits(value);
	}

	public int compareTo(Double other) {
		return compare(value, other.value);
	}

	public String toString() {
		return toString(value);
	}
}
