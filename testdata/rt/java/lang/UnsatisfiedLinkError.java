// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class UnsatisfiedLinkError extends LinkageError {
	public UnsatisfiedLinkError() {
	}

	public UnsatisfiedLinkError(String message) {
		super(message);
	}
}
