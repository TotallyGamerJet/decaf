// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class Exception extends Throwable {
	public Exception() {
	}

	public Exception(String message) {
		super(message);
	}

	public Exception(String message, Throwable cause) {
		super(message, cause);
	}

	public Exception(Throwable cause) {
		super(cause);
	}
}
