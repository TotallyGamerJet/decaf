// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class Runtime {
	private static Runtime currentRuntime = new Runtime();

	private Runtime() {
	}

	public static Runtime getRuntime() {
		return currentRuntime;
	}

	public void exit(int status) {
		Shutdown.exit(status);
	}

	public void halt(int status) {
		Shutdown.halt(status);
	}

	public native int availableProcessors();

	public native long freeMemory();

	public native long totalMemory();

	public native long maxMemory();

	public native void gc();
}
