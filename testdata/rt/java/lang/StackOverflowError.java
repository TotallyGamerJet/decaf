// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public class StackOverflowError extends VirtualMachineError {
	public StackOverflowError() {
	}

	public StackOverflowError(String message) {
		super(message);
	}
}
