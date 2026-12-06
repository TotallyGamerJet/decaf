// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class InstantiationError extends IncompatibleClassChangeError {
	public InstantiationError() {
	}

	public InstantiationError(String message) {
		super(message);
	}
}
