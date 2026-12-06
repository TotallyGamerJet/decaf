// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class ClassCircularityError extends LinkageError {
	public ClassCircularityError() {
	}

	public ClassCircularityError(String message) {
		super(message);
	}
}
