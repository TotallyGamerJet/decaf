// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class VerifyError extends LinkageError {
	public VerifyError() {
	}

	public VerifyError(String message) {
		super(message);
	}
}
