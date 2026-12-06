// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang.ref;

/**
 * A weak reference: cleared, and enqueued if it has a queue, once Go's
 * garbage collector has collected the referent.
 */
public class WeakReference<T> extends Reference<T> {
    public WeakReference(T r) {
        super(r, null, true);
    }

    public WeakReference(T r, ReferenceQueue<? super T> q) {
        super(r, q, true);
    }
}
