// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class NoClassDefFoundError extends LinkageError {
	public NoClassDefFoundError() {
	}

	public NoClassDefFoundError(String message) {
		super(message);
	}
}
