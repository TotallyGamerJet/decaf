// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class StringBuilder implements java.io.Serializable, CharSequence {
	private char[] value;
	private int count;

	public StringBuilder() {
		value = new char[16];
	}

	public StringBuilder(int capacity) {
		value = new char[capacity];
	}

	public StringBuilder(String str) {
		value = new char[str.length() + 16];
		append(str);
	}

	public int length() {
		return count;
	}

	public char charAt(int index) {
		if (index < 0 || index >= count) {
			throw new StringIndexOutOfBoundsException(index);
		}
		return value[index];
	}

	public void setCharAt(int index, char ch) {
		if (index < 0 || index >= count) {
			throw new StringIndexOutOfBoundsException(index);
		}
		value[index] = ch;
	}

	public void setLength(int newLength) {
		if (newLength < 0) {
			throw new StringIndexOutOfBoundsException(newLength);
		}
		ensureCapacity(newLength);
		for (int i = count; i < newLength; i++) {
			value[i] = 0;
		}
		count = newLength;
	}

	public CharSequence subSequence(int start, int end) {
		return toString().substring(start, end);
	}

	private void ensureCapacity(int minimum) {
		if (minimum > value.length) {
			int n = value.length * 2 + 2;
			if (n < minimum) {
				n = minimum;
			}
			char[] v = new char[n];
			System.arraycopy(value, 0, v, 0, count);
			value = v;
		}
	}

	public StringBuilder append(String str) {
		if (str == null) {
			str = "null";
		}
		int n = str.length();
		ensureCapacity(count + n);
		str.getChars(0, n, value, count);
		count += n;
		return this;
	}

	public StringBuilder append(Object obj) {
		return append(String.valueOf(obj));
	}

	public StringBuilder append(CharSequence s) {
		return append(String.valueOf(s));
	}

	public StringBuilder append(char[] str) {
		return append(new String(str));
	}

	public StringBuilder append(boolean b) {
		return append(String.valueOf(b));
	}

	public StringBuilder append(char c) {
		ensureCapacity(count + 1);
		value[count++] = c;
		return this;
	}

	public StringBuilder append(int i) {
		return append(Integer.toString(i));
	}

	public StringBuilder append(long l) {
		return append(Long.toString(l));
	}

	public StringBuilder append(float f) {
		return append(Float.toString(f));
	}

	public StringBuilder append(double d) {
		return append(Double.toString(d));
	}

	public StringBuilder reverse() {
		for (int i = 0, j = count - 1; i < j; i++, j--) {
			char c = value[i];
			value[i] = value[j];
			value[j] = c;
		}
		return this;
	}

	public String toString() {
		return new String(value, 0, count);
	}
}
