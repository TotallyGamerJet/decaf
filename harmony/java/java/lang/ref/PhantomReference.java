// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang.ref;

/**
 * A phantom reference: get always returns null; it is enqueued once the
 * referent has been collected.
 */
public class PhantomReference<T> extends Reference<T> {
    public PhantomReference(T r, ReferenceQueue<? super T> q) {
        super(r, q, true);
    }

    public T get() {
        return null;
    }
}
