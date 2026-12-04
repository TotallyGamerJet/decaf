// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class RuntimeException extends Exception {
	public RuntimeException() {
	}

	public RuntimeException(String message) {
		super(message);
	}

	public RuntimeException(String message, Throwable cause) {
		super(message, cause);
	}

	public RuntimeException(Throwable cause) {
		super(cause);
	}
}
