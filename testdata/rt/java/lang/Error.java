// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class Error extends Throwable {
	public Error() {
	}

	public Error(String message) {
		super(message);
	}

	public Error(String message, Throwable cause) {
		super(message, cause);
	}

	public Error(Throwable cause) {
		super(cause);
	}
}
