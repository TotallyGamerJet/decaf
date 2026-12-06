// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class IllegalThreadStateException extends IllegalArgumentException {
	public IllegalThreadStateException() {
	}

	public IllegalThreadStateException(String message) {
		super(message);
	}
}
