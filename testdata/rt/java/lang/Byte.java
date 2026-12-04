// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class Byte extends Number implements Comparable<Byte> {
	public static final Class<Byte> TYPE = (Class<Byte>) Class.getPrimitiveClass("byte");

	public static final byte MIN_VALUE = -128;
	public static final byte MAX_VALUE = 127;

	private final byte value;

	public Byte(byte value) {
		this.value = value;
	}

	public static Byte valueOf(byte v) {
		return new Byte(v);
	}

	public byte byteValue() {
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
		return obj instanceof Byte && value == ((Byte) obj).byteValue();
	}

	public int compareTo(Byte other) {
		return value - other.value;
	}

	public String toString() {
		return Integer.toString(value);
	}
}
