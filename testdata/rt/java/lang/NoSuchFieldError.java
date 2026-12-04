// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class NoSuchFieldError extends IncompatibleClassChangeError {
	public NoSuchFieldError() {
	}

	public NoSuchFieldError(String message) {
		super(message);
	}
}
