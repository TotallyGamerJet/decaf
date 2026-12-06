// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang.ref;

/**
 * A reference object. A soft reference holds its referent strongly: Go's
 * garbage collector has no notion of memory pressure to clear it by. Weak
 * and phantom references hold theirs through a Go weak pointer; once the
 * referent is collected the reference is cleared and, if it has a queue,
 * enqueued. The VM does not run finalizers, so a phantom reference becomes
 * enqueued as soon as a weak one would.
 */
public abstract class Reference<T> {
    // The referent, for a soft reference; weak and phantom references keep
    // theirs in the VM.
    private T strong;

    private final boolean weak;

    private final ReferenceQueue<? super T> queue;

    // State, guarded by this: whether enqueue has put this reference on
    // queue, and whether it has been taken off since.
    private boolean enqueued;

    private boolean dequeued;

    Reference(T referent, ReferenceQueue<? super T> q, boolean weak) {
        this.queue = q;
        this.weak = weak;
        if (weak) {
            if (referent != null) {
                init0(referent, q != null);
            }
        } else {
            strong = referent;
        }
    }

    // init0 makes the VM hold referent weakly for this reference and, if
    // enqueue is set, call enqueueCleared once it has been collected.
    private native void init0(Object referent, boolean enqueue);

    private native T get0();

    private native void clear0();

    public T get() {
        return weak ? get0() : strong;
    }

    public void clear() {
        if (weak) {
            clear0();
        } else {
            strong = null;
        }
    }

    public boolean isEnqueued() {
        synchronized (this) {
            return enqueued && !dequeued;
        }
    }

    public boolean enqueue() {
        if (queue == null) {
            return false;
        }
        synchronized (this) {
            if (enqueued) {
                return false;
            }
            enqueued = true;
        }
        return queue.enqueue(this);
    }

    // enqueueCleared is called by the VM when the referent of a weak or
    // phantom reference with a queue has been collected.
    private void enqueueCleared() {
        enqueue();
    }

    void dequeue() {
        synchronized (this) {
            dequeued = true;
        }
    }
}
