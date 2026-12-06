// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

import java.io.FileDescriptor;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.PrintStream;

public final class System {
	private static native void registerNatives();

	static {
		registerNatives();
	}

	public static final InputStream in = new FileInputStream(FileDescriptor.in);
	public static final PrintStream out = new PrintStream(new FileOutputStream(FileDescriptor.out));
	public static final PrintStream err = new PrintStream(new FileOutputStream(FileDescriptor.err));

	private System() {
	}

	public static native long currentTimeMillis();

	public static native long nanoTime();

	public static native void arraycopy(Object src, int srcPos, Object dest, int destPos, int length);

	public static native int identityHashCode(Object x);

	public static void exit(int status) {
		Runtime.getRuntime().exit(status);
	}

	public static void gc() {
		Runtime.getRuntime().gc();
	}
}
