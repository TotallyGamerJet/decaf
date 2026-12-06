// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class UnsupportedClassVersionError extends ClassFormatError {
	public UnsupportedClassVersionError() {
	}

	public UnsupportedClassVersionError(String message) {
		super(message);
	}
}
