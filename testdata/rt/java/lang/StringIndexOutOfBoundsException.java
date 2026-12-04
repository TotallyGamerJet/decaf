// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class StringIndexOutOfBoundsException extends IndexOutOfBoundsException {
	public StringIndexOutOfBoundsException() {
	}

	public StringIndexOutOfBoundsException(int index) {
		super("String index out of range: " + index);
	}

	public StringIndexOutOfBoundsException(String message) {
		super(message);
	}
}
