// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class AssertionError extends Error {
	public AssertionError() {
	}

	public AssertionError(Object detail) {
		super(String.valueOf(detail));
		if (detail instanceof Throwable) {
			initCause((Throwable) detail);
		}
	}

	public AssertionError(int detail) {
		this(String.valueOf(detail));
	}
}
