// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.io;

import java.lang.Exception;

public class IOException extends Exception {
	public IOException() {
	}

	public IOException(String message) {
		super(message);
	}

	public IOException(String message, Throwable cause) {
		super(message, cause);
	}

	public IOException(Throwable cause) {
		super(cause);
	}
}
