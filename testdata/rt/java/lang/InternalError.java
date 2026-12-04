// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class InternalError extends VirtualMachineError {
	public InternalError() {
	}

	public InternalError(String message) {
		super(message);
	}
}
