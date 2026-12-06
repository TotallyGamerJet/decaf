// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package org.apache.harmony.kernel.vm;

/**
 * Parking threads, for java.util.concurrent.locks.LockSupport. Each thread
 * has one permit: unpark grants it, park consumes it or waits for it, an
 * interrupt or the time limit. Only bootstrap classes may have the
 * instance.
 */
public final class Threads {
    private static final Threads INSTANCE = new Threads();

    private Threads() {
    }

    public static Threads getInstance() {
        if (VM.callerClassLoader() != null) {
            throw new SecurityException();
        }
        return INSTANCE;
    }

    public native void unpark(Thread thread);

    /** Parks the current thread for at most nanoseconds (0: no limit). */
    public native void parkFor(long nanoseconds);

    /** Parks the current thread until the time, in milliseconds since the epoch. */
    public native void parkUntil(long time);
}
