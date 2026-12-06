// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

class Shutdown {
	private static final Object haltLock = new Object();

	private Shutdown() {
	}

	static void halt(int status) {
		synchronized (haltLock) {
			halt0(status);
		}
	}

	static native void halt0(int status);

	static void exit(int status) {
		halt(status);
	}
}
