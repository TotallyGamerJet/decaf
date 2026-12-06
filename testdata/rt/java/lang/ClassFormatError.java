// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class ClassFormatError extends LinkageError {
	public ClassFormatError() {
	}

	public ClassFormatError(String message) {
		super(message);
	}
}
