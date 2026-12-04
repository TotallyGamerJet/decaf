// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class AbstractMethodError extends IncompatibleClassChangeError {
	public AbstractMethodError() {
	}

	public AbstractMethodError(String message) {
		super(message);
	}
}
