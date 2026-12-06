// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class UnsatisfiedLinkError extends LinkageError {
	public UnsatisfiedLinkError() {
	}

	public UnsatisfiedLinkError(String message) {
		super(message);
	}
}
