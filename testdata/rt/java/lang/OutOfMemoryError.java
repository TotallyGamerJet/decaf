// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class OutOfMemoryError extends VirtualMachineError {
	public OutOfMemoryError() {
	}

	public OutOfMemoryError(String message) {
		super(message);
	}
}
