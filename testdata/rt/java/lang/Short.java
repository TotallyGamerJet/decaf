// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class Short extends Number implements Comparable<Short> {
	public static final Class<Short> TYPE = (Class<Short>) Class.getPrimitiveClass("short");

	public static final short MIN_VALUE = -32768;
	public static final short MAX_VALUE = 32767;

	private final short value;

	public Short(short value) {
		this.value = value;
	}

	public static Short valueOf(short v) {
		return new Short(v);
	}

	public short shortValue() {
		return value;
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
		return obj instanceof Short && value == ((Short) obj).shortValue();
	}

	public int compareTo(Short other) {
		return value - other.value;
	}

	public String toString() {
		return Integer.toString(value);
	}
}
