// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class ExceptionInInitializerError extends LinkageError {
	private Throwable exception;

	public ExceptionInInitializerError() {
		initCause(null);
	}

	public ExceptionInInitializerError(Throwable thrown) {
		initCause(null);
		this.exception = thrown;
	}

	public ExceptionInInitializerError(String message) {
		super(message);
		initCause(null);
	}

	public Throwable getException() {
		return exception;
	}

	public Throwable getCause() {
		return exception;
	}
}
