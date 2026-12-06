// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class IncompatibleClassChangeError extends LinkageError {
	public IncompatibleClassChangeError() {
	}

	public IncompatibleClassChangeError(String message) {
		super(message);
	}
}
