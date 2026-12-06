// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

// String keeps the JDK 6 layout (value, offset, count, hash) that the VM
// reads and writes. hashCode does not cache into hash: the cache is a benign
// data race in the JDK that the Go race detector would report.
public final class String implements java.io.Serializable, Comparable<String>, CharSequence {
	private final char[] value;
	private final int offset;
	private final int count;
	private int hash;

	public String() {
		this.offset = 0;
		this.count = 0;
		this.value = new char[0];
	}

	public String(String original) {
		this.offset = original.offset;
		this.count = original.count;
		this.value = original.value;
	}

	public String(char[] value) {
		this(value, 0, value.length);
	}

	public String(char[] value, int offset, int count) {
		if (offset < 0 || count < 0 || offset > value.length - count) {
			throw new StringIndexOutOfBoundsException(offset + count);
		}
		char[] v = new char[count];
		System.arraycopy(value, offset, v, 0, count);
		this.offset = 0;
		this.count = count;
		this.value = v;
	}

	String(int offset, int count, char[] value) {
		this.value = value;
		this.offset = offset;
		this.count = count;
	}

	public int length() {
		return count;
	}

	public boolean isEmpty() {
		return count == 0;
	}

	public char charAt(int index) {
		if (index < 0 || index >= count) {
			throw new StringIndexOutOfBoundsException(index);
		}
		return value[offset + index];
	}

	public void getChars(int srcBegin, int srcEnd, char[] dst, int dstBegin) {
		if (srcBegin < 0 || srcEnd > count || srcBegin > srcEnd) {
			throw new StringIndexOutOfBoundsException(srcBegin);
		}
		System.arraycopy(value, offset + srcBegin, dst, dstBegin, srcEnd - srcBegin);
	}

	public char[] toCharArray() {
		char[] result = new char[count];
		getChars(0, count, result, 0);
		return result;
	}

	// getBytes encodes the string as UTF-8, with unpaired surrogates as '?'.
	public byte[] getBytes() {
		int n = 0;
		for (int i = 0; i < count; i++) {
			char c = value[offset + i];
			if (c < 0x80) {
				n++;
			} else if (c < 0x800) {
				n += 2;
			} else if (Character.isHighSurrogate(c) && i + 1 < count && Character.isLowSurrogate(value[offset + i + 1])) {
				n += 4;
				i++;
			} else if (Character.isSurrogate(c)) {
				n++;
			} else {
				n += 3;
			}
		}
		byte[] b = new byte[n];
		int j = 0;
		for (int i = 0; i < count; i++) {
			char c = value[offset + i];
			if (c < 0x80) {
				b[j++] = (byte) c;
			} else if (c < 0x800) {
				b[j++] = (byte) (0xc0 | c >> 6);
				b[j++] = (byte) (0x80 | c & 0x3f);
			} else if (Character.isHighSurrogate(c) && i + 1 < count && Character.isLowSurrogate(value[offset + i + 1])) {
				int cp = Character.toCodePoint(c, value[offset + ++i]);
				b[j++] = (byte) (0xf0 | cp >> 18);
				b[j++] = (byte) (0x80 | cp >> 12 & 0x3f);
				b[j++] = (byte) (0x80 | cp >> 6 & 0x3f);
				b[j++] = (byte) (0x80 | cp & 0x3f);
			} else if (Character.isSurrogate(c)) {
				b[j++] = (byte) '?';
			} else {
				b[j++] = (byte) (0xe0 | c >> 12);
				b[j++] = (byte) (0x80 | c >> 6 & 0x3f);
				b[j++] = (byte) (0x80 | c & 0x3f);
			}
		}
		return b;
	}

	public boolean equals(Object anObject) {
		if (this == anObject) {
			return true;
		}
		if (!(anObject instanceof String)) {
			return false;
		}
		String s = (String) anObject;
		if (s.count != count) {
			return false;
		}
		for (int i = 0; i < count; i++) {
			if (value[offset + i] != s.value[s.offset + i]) {
				return false;
			}
		}
		return true;
	}

	public int compareTo(String s) {
		int n = Math.min(count, s.count);
		for (int i = 0; i < n; i++) {
			char a = value[offset + i];
			char b = s.value[s.offset + i];
			if (a != b) {
				return a - b;
			}
		}
		return count - s.count;
	}

	public int hashCode() {
		int h = 0;
		for (int i = 0; i < count; i++) {
			h = 31 * h + value[offset + i];
		}
		return h;
	}

	public boolean startsWith(String prefix) {
		return regionMatches(0, prefix);
	}

	public boolean endsWith(String suffix) {
		return regionMatches(count - suffix.count, suffix);
	}

	private boolean regionMatches(int at, String s) {
		if (at < 0 || at > count - s.count) {
			return false;
		}
		for (int i = 0; i < s.count; i++) {
			if (value[offset + at + i] != s.value[s.offset + i]) {
				return false;
			}
		}
		return true;
	}

	public int indexOf(int ch) {
		return indexOf(ch, 0);
	}

	public int indexOf(int ch, int fromIndex) {
		for (int i = Math.max(fromIndex, 0); i < count; i++) {
			if (value[offset + i] == ch) {
				return i;
			}
		}
		return -1;
	}

	public int lastIndexOf(int ch) {
		for (int i = count - 1; i >= 0; i--) {
			if (value[offset + i] == ch) {
				return i;
			}
		}
		return -1;
	}

	public int indexOf(String str) {
		for (int i = 0; i <= count - str.count; i++) {
			if (regionMatches(i, str)) {
				return i;
			}
		}
		return -1;
	}

	public String substring(int beginIndex) {
		return substring(beginIndex, count);
	}

	public String substring(int beginIndex, int endIndex) {
		if (beginIndex < 0) {
			throw new StringIndexOutOfBoundsException(beginIndex);
		}
		if (endIndex > count) {
			throw new StringIndexOutOfBoundsException(endIndex);
		}
		if (beginIndex > endIndex) {
			throw new StringIndexOutOfBoundsException(endIndex - beginIndex);
		}
		return (beginIndex == 0 && endIndex == count) ? this : new String(offset + beginIndex, endIndex - beginIndex, value);
	}

	public CharSequence subSequence(int beginIndex, int endIndex) {
		return substring(beginIndex, endIndex);
	}

	public String concat(String str) {
		if (str.count == 0) {
			return this;
		}
		char[] buf = new char[count + str.count];
		getChars(0, count, buf, 0);
		str.getChars(0, str.count, buf, count);
		return new String(0, buf.length, buf);
	}

	public String replace(char oldChar, char newChar) {
		char[] buf = toCharArray();
		for (int i = 0; i < buf.length; i++) {
			if (buf[i] == oldChar) {
				buf[i] = newChar;
			}
		}
		return new String(0, buf.length, buf);
	}

	public String toString() {
		return this;
	}

	public native String intern();

	public static String valueOf(Object obj) {
		return (obj == null) ? "null" : obj.toString();
	}

	public static String valueOf(char[] data) {
		return new String(data);
	}

	public static String valueOf(boolean b) {
		return b ? "true" : "false";
	}

	public static String valueOf(char c) {
		char[] buf = {c};
		return new String(0, 1, buf);
	}

	public static String valueOf(int i) {
		return Integer.toString(i);
	}

	public static String valueOf(long l) {
		return Long.toString(l);
	}

	public static String valueOf(float f) {
		return Float.toString(f);
	}

	public static String valueOf(double d) {
		return Double.toString(d);
	}
}
