// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang.ref;

/**
 * A soft reference. The VM holds its referent strongly; it is cleared only
 * by clear.
 */
public class SoftReference<T> extends Reference<T> {
    public SoftReference(T r) {
        super(r, null, false);
    }

    public SoftReference(T r, ReferenceQueue<? super T> q) {
        super(r, q, false);
    }
}
