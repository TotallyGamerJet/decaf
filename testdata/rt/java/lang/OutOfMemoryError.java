// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class OutOfMemoryError extends VirtualMachineError {
	public OutOfMemoryError() {
	}

	public OutOfMemoryError(String message) {
		super(message);
	}
}
