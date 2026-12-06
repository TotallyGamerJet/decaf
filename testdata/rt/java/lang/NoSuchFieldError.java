// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class NoSuchFieldError extends IncompatibleClassChangeError {
	public NoSuchFieldError() {
	}

	public NoSuchFieldError(String message) {
		super(message);
	}
}
