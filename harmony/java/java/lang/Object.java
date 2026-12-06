// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

/**
 * The root of the class hierarchy. Its natives are the VM's.
 *
 * The VM does not run finalizers: Go's garbage collector frees objects
 * without calling {@link #finalize}.
 */
public class Object {
    public Object() {
    }

    public final native Class<? extends Object> getClass();

    public native int hashCode();

    public boolean equals(Object o) {
        return this == o;
    }

    protected native Object clone() throws CloneNotSupportedException;

    public String toString() {
        return getClass().getName() + '@' + Integer.toHexString(hashCode());
    }

    public final native void notify();

    public final native void notifyAll();

    public final native void wait(long millis) throws InterruptedException;

    public final void wait(long millis, int nanos) throws InterruptedException {
        if (millis < 0) {
            throw new IllegalArgumentException("timeout value is negative");
        }
        if (nanos < 0 || nanos > 999999) {
            throw new IllegalArgumentException("nanosecond timeout value out of range");
        }
        if (nanos >= 500000 || (nanos != 0 && millis == 0)) {
            millis++;
        }
        wait(millis);
    }

    public final void wait() throws InterruptedException {
        wait(0);
    }

    protected void finalize() throws Throwable {
    }
}
