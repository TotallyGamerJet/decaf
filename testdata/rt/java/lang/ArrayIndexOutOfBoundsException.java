// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class ArrayIndexOutOfBoundsException extends IndexOutOfBoundsException {
	public ArrayIndexOutOfBoundsException() {
	}

	public ArrayIndexOutOfBoundsException(int index) {
		super("Array index out of range: " + index);
	}

	public ArrayIndexOutOfBoundsException(String message) {
		super(message);
	}
}
