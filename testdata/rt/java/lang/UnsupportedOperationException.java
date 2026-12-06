// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class UnsupportedOperationException extends RuntimeException {
	public UnsupportedOperationException() {
	}

	public UnsupportedOperationException(String message) {
		super(message);
	}

	public UnsupportedOperationException(String message, Throwable cause) {
		super(message, cause);
	}

	public UnsupportedOperationException(Throwable cause) {
		super(cause);
	}
}
