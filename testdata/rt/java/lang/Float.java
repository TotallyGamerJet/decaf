// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

// Float.toString is native here, implemented by the test harness; the JDK
// writes it in Java.
public final class Float extends Number implements Comparable<Float> {
	public static final Class<Float> TYPE = (Class<Float>) Class.getPrimitiveClass("float");

	public static final float POSITIVE_INFINITY = 1.0f / 0.0f;
	public static final float NEGATIVE_INFINITY = -1.0f / 0.0f;
	public static final float NaN = 0.0f / 0.0f;
	public static final float MAX_VALUE = 0x1.fffffeP+127f;
	public static final float MIN_VALUE = 0x0.000002P-126f;

	private final float value;

	public Float(float value) {
		this.value = value;
	}

	public static Float valueOf(float f) {
		return new Float(f);
	}

	public static native String toString(float f);

	public static boolean isNaN(float v) {
		return v != v;
	}

	public static boolean isInfinite(float v) {
		return v == POSITIVE_INFINITY || v == NEGATIVE_INFINITY;
	}

	public static int floatToIntBits(float value) {
		if (isNaN(value)) {
			return 0x7fc00000;
		}
		return floatToRawIntBits(value);
	}

	public static native int floatToRawIntBits(float value);

	public static native float intBitsToFloat(int bits);

	public static int compare(float f1, float f2) {
		if (f1 < f2) {
			return -1;
		}
		if (f1 > f2) {
			return 1;
		}
		int a = floatToIntBits(f1);
		int b = floatToIntBits(f2);
		return a == b ? 0 : (a < b ? -1 : 1);
	}

	public int intValue() {
		return (int) value;
	}

	public long longValue() {
		return (long) value;
	}

	public float floatValue() {
		return value;
	}

	public double doubleValue() {
		return value;
	}

	public int hashCode() {
		return floatToIntBits(value);
	}

	public boolean equals(Object obj) {
		return obj instanceof Float && floatToIntBits(((Float) obj).value) == floatToIntBits(value);
	}

	public int compareTo(Float other) {
		return compare(value, other.value);
	}

	public String toString() {
		return toString(value);
	}
}
