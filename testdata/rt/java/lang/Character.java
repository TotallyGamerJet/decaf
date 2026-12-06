// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public final class Character implements java.io.Serializable, Comparable<Character> {
	public static final Class<Character> TYPE = (Class<Character>) Class.getPrimitiveClass("char");

	public static final char MIN_VALUE = '\u0000';
	public static final char MAX_VALUE = '￿';

	private final char value;

	public Character(char value) {
		this.value = value;
	}

	public static Character valueOf(char c) {
		return new Character(c);
	}

	public char charValue() {
		return value;
	}

	public int hashCode() {
		return value;
	}

	public boolean equals(Object obj) {
		return obj instanceof Character && value == ((Character) obj).value;
	}

	public int compareTo(Character c) {
		return value - c.value;
	}

	public String toString() {
		return String.valueOf(value);
	}

	public static boolean isHighSurrogate(char ch) {
		return ch >= '\uD800' && ch <= '\uDBFF';
	}

	public static boolean isLowSurrogate(char ch) {
		return ch >= '\uDC00' && ch <= '\uDFFF';
	}

	public static boolean isSurrogate(char ch) {
		return ch >= '\uD800' && ch <= '\uDFFF';
	}

	public static int toCodePoint(char high, char low) {
		return ((high - 0xD800) << 10) + (low - 0xDC00) + 0x10000;
	}

	public static boolean isDigit(char ch) {
		return ch >= '0' && ch <= '9';
	}

	public static int digit(char ch, int radix) {
		int d;
		if (ch >= '0' && ch <= '9') {
			d = ch - '0';
		} else if (ch >= 'a' && ch <= 'z') {
			d = ch - 'a' + 10;
		} else if (ch >= 'A' && ch <= 'Z') {
			d = ch - 'A' + 10;
		} else {
			return -1;
		}
		return d < radix ? d : -1;
	}

	public static char forDigit(int digit, int radix) {
		if (digit < 0 || digit >= radix || radix < 2 || radix > 36) {
			return '\0';
		}
		return (char) (digit < 10 ? '0' + digit : 'a' - 10 + digit);
	}
}
