// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class IllegalStateException extends RuntimeException {
	public IllegalStateException() {
	}

	public IllegalStateException(String message) {
		super(message);
	}

	public IllegalStateException(String message, Throwable cause) {
		super(message, cause);
	}

	public IllegalStateException(Throwable cause) {
		super(cause);
	}
}
