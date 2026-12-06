// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public final class Boolean implements java.io.Serializable, Comparable<Boolean> {
	public static final Class<Boolean> TYPE = (Class<Boolean>) Class.getPrimitiveClass("boolean");

	public static final Boolean TRUE = new Boolean(true);
	public static final Boolean FALSE = new Boolean(false);

	private final boolean value;

	public Boolean(boolean value) {
		this.value = value;
	}

	public static Boolean valueOf(boolean b) {
		return b ? TRUE : FALSE;
	}

	public boolean booleanValue() {
		return value;
	}

	public int hashCode() {
		return value ? 1231 : 1237;
	}

	public boolean equals(Object obj) {
		return obj instanceof Boolean && value == ((Boolean) obj).booleanValue();
	}

	public int compareTo(Boolean b) {
		return (b.value == value) ? 0 : (value ? 1 : -1);
	}

	public String toString() {
		return value ? "true" : "false";
	}
}
