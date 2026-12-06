// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;

/**
 * Shutdown hooks and halting. The VM calls {@link #shutdown} when an
 * application ends normally; {@link Runtime#exit} calls {@link #exit}.
 */
final class Shutdown {
    private static final Object lock = new Object();

    // The hooks, in registration order; null once they have started.
    private static IdentityHashMap<Thread, Thread> hooks = new IdentityHashMap<Thread, Thread>();
    private static final List<Thread> order = new ArrayList<Thread>();

    private Shutdown() {
    }

    static void add(Thread hook) {
        synchronized (lock) {
            if (hooks == null) {
                throw new IllegalStateException("Shutdown in progress");
            }
            if (hook.isAlive()) {
                throw new IllegalArgumentException("Hook already running");
            }
            if (hooks.containsKey(hook)) {
                throw new IllegalArgumentException("Hook previously registered");
            }
            hooks.put(hook, hook);
            order.add(hook);
        }
    }

    static boolean remove(Thread hook) {
        synchronized (lock) {
            if (hooks == null) {
                throw new IllegalStateException("Shutdown in progress");
            }
            if (hooks.remove(hook) == null) {
                return false;
            }
            order.remove(hook);
            return true;
        }
    }

    // runHooks starts every hook and waits for them, once.
    private static void runHooks() {
        Thread[] run;
        synchronized (lock) {
            if (hooks == null) {
                return;
            }
            hooks = null;
            run = order.toArray(new Thread[order.size()]);
            order.clear();
        }
        for (int i = 0; i < run.length; i++) {
            run[i].start();
        }
        for (int i = 0; i < run.length; i++) {
            boolean interrupted = false;
            while (true) {
                try {
                    run[i].join();
                    break;
                } catch (InterruptedException e) {
                    interrupted = true;
                }
            }
            if (interrupted) {
                Thread.currentThread().interrupt();
            }
        }
    }

    // shutdown is called by the VM when the application has ended.
    static void shutdown() {
        runHooks();
    }

    static void exit(int status) {
        runHooks();
        halt(status);
    }

    static void halt(int status) {
        halt0(status);
    }

    private static native void halt0(int status);
}
