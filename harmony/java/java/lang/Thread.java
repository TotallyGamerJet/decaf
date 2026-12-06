// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.Iterator;
import java.util.Map;

/**
 * A thread of execution. Each runs on its own goroutine.
 *
 * The VM makes the Thread of a thread it attaches (such as "main") with
 * the (String) constructor, during which currentThread() already returns
 * the object; it reads the daemon field when the thread starts, calls
 * dispatchUncaughtException for an exception that ends run, and exit when
 * the thread ends.
 *
 * The deprecated stop (of another thread), suspend and resume are not
 * supported and throw UnsupportedOperationException; stop of the current
 * thread throws its ThreadDeath.
 */
public class Thread implements Runnable {
    public static final int MAX_PRIORITY = 10;

    public static final int MIN_PRIORITY = 1;

    public static final int NORM_PRIORITY = 5;

    public enum State {
        NEW, RUNNABLE, BLOCKED, WAITING, TIMED_WAITING, TERMINATED
    }

    public static interface UncaughtExceptionHandler {
        void uncaughtException(Thread thread, Throwable ex);
    }

    // The top thread groups: "system" and its "main".
    static final ThreadGroup systemGroup = new ThreadGroup();

    static final ThreadGroup mainGroup = new ThreadGroup(systemGroup);

    private static final Object idLock = new Object();

    private static long nextId = 1;

    private static int nextNumber;

    private static volatile UncaughtExceptionHandler defaultHandler;

    private volatile String name;

    private volatile int priority;

    private boolean daemon;

    private final Runnable target;

    private volatile ThreadGroup group;

    private final long id;

    private ClassLoader contextClassLoader;

    private boolean contextClassLoaderSet;

    private volatile UncaughtExceptionHandler handler;

    // started is set by start; with isAlive it gives the state.
    private boolean started;

    // action is run by interrupt, for interruptible channels.
    private volatile Runnable action;

    // The values of the thread-local variables of this thread. Only this
    // thread uses them, except that a new thread copies the inheritable
    // ones of the thread that makes it.
    private IdentityHashMap<ThreadLocal<?>, Object> locals;

    private IdentityHashMap<ThreadLocal<?>, Object> inheritableLocals;

    // The access control context of the code that made this thread, which
    // AccessController applies under the thread's own.
    private java.security.AccessControlContext inheritedAccessControlContext;

    public Thread() {
        this(null, null, newName());
    }

    public Thread(Runnable runnable) {
        this(null, runnable, newName());
    }

    public Thread(Runnable runnable, String threadName) {
        this(null, runnable, threadName);
    }

    public Thread(String threadName) {
        this(null, null, threadName);
    }

    public Thread(ThreadGroup group, Runnable runnable) {
        this(group, runnable, newName());
    }

    public Thread(ThreadGroup group, Runnable runnable, String threadName, long stack) {
        this(group, runnable, threadName);
    }

    public Thread(ThreadGroup group, String threadName) {
        this(group, null, threadName);
    }

    public Thread(ThreadGroup group, Runnable runnable, String threadName) {
        if (threadName == null) {
            throw new NullPointerException();
        }
        synchronized (idLock) {
            id = nextId++;
        }
        name = threadName;
        target = runnable;
        Thread parent = currentThread();
        if (parent == this) {
            // A thread the VM attaches.
            this.group = mainGroup;
            priority = NORM_PRIORITY;
            mainGroup.add(this);
            return;
        }
        if (group == null) {
            SecurityManager sm = System.getSecurityManager();
            if (sm != null) {
                group = sm.getThreadGroup();
            }
            if (group == null) {
                group = parent.getThreadGroup();
            }
        }
        group.checkAccess();
        this.group = group;
        inheritedAccessControlContext = java.security.AccessController.getContext();
        daemon = parent.isDaemon();
        priority = Math.min(parent.getPriority(), group.getMaxPriority());
        contextClassLoader = parent.getContextClassLoader();
        contextClassLoaderSet = true;
        IdentityHashMap<ThreadLocal<?>, Object> inherited = parent.inheritableLocals;
        if (inherited != null) {
            inheritableLocals = new IdentityHashMap<ThreadLocal<?>, Object>();
            for (Iterator<Map.Entry<ThreadLocal<?>, Object>> it = inherited.entrySet().iterator(); it.hasNext();) {
                Map.Entry<ThreadLocal<?>, Object> e = it.next();
                InheritableThreadLocal<Object> key = cast(e.getKey());
                inheritableLocals.put(key, key.childValue(e.getValue()));
            }
        }
    }

    @SuppressWarnings("unchecked")
    private static InheritableThreadLocal<Object> cast(ThreadLocal<?> local) {
        return (InheritableThreadLocal<Object>) local;
    }

    private static String newName() {
        synchronized (idLock) {
            return "Thread-" + nextNumber++;
        }
    }

    public static native Thread currentThread();

    public static native void yield();

    public static native void sleep(long millis) throws InterruptedException;

    public static void sleep(long millis, int nanos) throws InterruptedException {
        if (millis < 0) {
            throw new IllegalArgumentException("timeout value is negative");
        }
        if (nanos < 0 || nanos > 999999) {
            throw new IllegalArgumentException("nanosecond timeout value out of range");
        }
        if (nanos >= 500000 || (nanos != 0 && millis == 0)) {
            millis++;
        }
        sleep(millis);
    }

    public static native boolean holdsLock(Object object);

    public static boolean interrupted() {
        return currentThread().isInterrupted(true);
    }

    public synchronized void start() {
        if (started) {
            throw new IllegalThreadStateException("Thread already started.");
        }
        group.add(this);
        started = true;
        try {
            start0();
        } catch (Error e) {
            group.remove(this);
            throw e;
        } catch (RuntimeException e) {
            group.remove(this);
            throw e;
        }
    }

    private native void start0();

    public void run() {
        if (target != null) {
            target.run();
        }
    }

    // exit is called by the VM when the thread ends.
    private void exit() {
        ThreadGroup g = group;
        if (g != null) {
            g.remove(this);
        }
        group = null;
        locals = null;
        inheritableLocals = null;
        action = null;
    }

    // dispatchUncaughtException is called by the VM for an exception that
    // ended run.
    private void dispatchUncaughtException(Throwable e) {
        getUncaughtExceptionHandler().uncaughtException(this, e);
    }

    public final native boolean isAlive();

    private native boolean isInterrupted(boolean clear);

    public boolean isInterrupted() {
        return isInterrupted(false);
    }

    public void interrupt() {
        if (this != currentThread()) {
            checkAccess();
        }
        Runnable a = action;
        if (a != null) {
            a.run();
        }
        interrupt0();
    }

    private native void interrupt0();

    private void setInterruptAction(Runnable action) {
        this.action = action;
    }

    public final void join() throws InterruptedException {
        join(0);
    }

    public final synchronized void join(long millis) throws InterruptedException {
        if (millis < 0) {
            throw new IllegalArgumentException("timeout value is negative");
        }
        if (millis == 0) {
            while (isAlive()) {
                wait(0);
            }
            return;
        }
        long base = System.currentTimeMillis();
        long now = 0;
        while (isAlive()) {
            long delay = millis - now;
            if (delay <= 0) {
                break;
            }
            wait(delay);
            now = System.currentTimeMillis() - base;
        }
    }

    public final void join(long millis, int nanos) throws InterruptedException {
        if (millis < 0) {
            throw new IllegalArgumentException("timeout value is negative");
        }
        if (nanos < 0 || nanos > 999999) {
            throw new IllegalArgumentException("nanosecond timeout value out of range");
        }
        if (nanos >= 500000 || (nanos != 0 && millis == 0)) {
            millis++;
        }
        join(millis);
    }

    public final void checkAccess() {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkAccess(this);
        }
    }

    public static int activeCount() {
        return currentThread().getThreadGroup().activeCount();
    }

    public static int enumerate(Thread[] threads) {
        return currentThread().getThreadGroup().enumerate(threads);
    }

    public static void dumpStack() {
        new Exception("Stack trace").printStackTrace();
    }

    /**
     * Throws IllegalThreadStateException: the thread is never suspended.
     */
    @Deprecated
    public int countStackFrames() {
        throw new IllegalThreadStateException("not suspended");
    }

    /** Throws NoSuchMethodError, as in Java SE 6: it was never implemented. */
    @Deprecated
    public void destroy() {
        throw new NoSuchMethodError();
    }

    @Deprecated
    public final void stop() {
        stop(new ThreadDeath());
    }

    @Deprecated
    public final void stop(Throwable throwable) {
        checkAccess();
        if (throwable == null) {
            throw new NullPointerException();
        }
        if (this != currentThread()) {
            throw new UnsupportedOperationException("stopping another thread is not supported");
        }
        throw sneaky(throwable);
    }

    private static RuntimeException sneaky(Throwable t) {
        Thread.<RuntimeException>rethrow(t);
        return null;
    }

    @SuppressWarnings("unchecked")
    private static <T extends Throwable> void rethrow(Throwable t) throws T {
        throw (T) t;
    }

    @Deprecated
    public final void suspend() {
        checkAccess();
        throw new UnsupportedOperationException("suspending threads is not supported");
    }

    @Deprecated
    public final void resume() {
        checkAccess();
        throw new UnsupportedOperationException("suspending threads is not supported");
    }

    public static Map<Thread, StackTraceElement[]> getAllStackTraces() {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("getStackTrace"));
            sm.checkPermission(new RuntimePermission("modifyThreadGroup"));
        }
        ThreadGroup root = currentThread().getThreadGroup();
        while (root.getParent() != null) {
            root = root.getParent();
        }
        Thread[] threads;
        int n;
        do {
            threads = new Thread[root.activeCount() + 8];
            n = root.enumerate(threads);
        } while (n == threads.length);
        Map<Thread, StackTraceElement[]> m = new HashMap<Thread, StackTraceElement[]>();
        for (int i = 0; i < n; i++) {
            m.put(threads[i], threads[i].getStackTrace());
        }
        return m;
    }

    /**
     * Returns the stack of this thread. The VM records the stacks of
     * other threads only as they are, so for one other than the current
     * thread it returns an empty array, as the specification allows.
     */
    public StackTraceElement[] getStackTrace() {
        if (this != currentThread()) {
            SecurityManager sm = System.getSecurityManager();
            if (sm != null) {
                sm.checkPermission(new RuntimePermission("getStackTrace"));
            }
            return new StackTraceElement[0];
        }
        StackTraceElement[] trace = new Exception().getStackTrace();
        // Leave out this method.
        StackTraceElement[] out = new StackTraceElement[Math.max(trace.length - 1, 0)];
        System.arraycopy(trace, trace.length - out.length, out, 0, out.length);
        return out;
    }

    public ClassLoader getContextClassLoader() {
        ClassLoader cl;
        synchronized (this) {
            if (!contextClassLoaderSet) {
                contextClassLoader = ClassLoader.getSystemClassLoader();
                contextClassLoaderSet = true;
            }
            cl = contextClassLoader;
        }
        if (cl != null) {
            SecurityManager sm = System.getSecurityManager();
            if (sm != null) {
                ClassLoader caller = ClassLoader.callerClassLoader();
                if (caller != null && caller != cl && !caller.isAncestorOf(cl)) {
                    sm.checkPermission(new RuntimePermission("getClassLoader"));
                }
            }
        }
        return cl;
    }

    public void setContextClassLoader(ClassLoader cl) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("setContextClassLoader"));
        }
        synchronized (this) {
            contextClassLoader = cl;
            contextClassLoaderSet = true;
        }
    }

    public static UncaughtExceptionHandler getDefaultUncaughtExceptionHandler() {
        return defaultHandler;
    }

    public static void setDefaultUncaughtExceptionHandler(UncaughtExceptionHandler handler) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("setDefaultUncaughtExceptionHandler"));
        }
        defaultHandler = handler;
    }

    public UncaughtExceptionHandler getUncaughtExceptionHandler() {
        UncaughtExceptionHandler h = handler;
        if (h != null) {
            return h;
        }
        ThreadGroup g = group;
        if (g != null) {
            return g;
        }
        // A thread that has ended: report through the top group.
        return systemGroup;
    }

    public void setUncaughtExceptionHandler(UncaughtExceptionHandler handler) {
        checkAccess();
        this.handler = handler;
    }

    public long getId() {
        return id;
    }

    public final String getName() {
        return name;
    }

    public final void setName(String threadName) {
        if (threadName == null) {
            throw new NullPointerException();
        }
        checkAccess();
        name = threadName;
    }

    public final int getPriority() {
        return priority;
    }

    public final void setPriority(int priority) {
        checkAccess();
        if (priority < MIN_PRIORITY || priority > MAX_PRIORITY) {
            throw new IllegalArgumentException();
        }
        ThreadGroup g = group;
        if (g != null && priority > g.getMaxPriority()) {
            priority = g.getMaxPriority();
        }
        this.priority = priority;
        setPriority0(priority);
    }

    private native void setPriority0(int priority);

    public final boolean isDaemon() {
        return daemon;
    }

    public final void setDaemon(boolean isDaemon) {
        checkAccess();
        synchronized (this) {
            if (started || isAlive()) {
                throw new IllegalThreadStateException();
            }
            daemon = isDaemon;
        }
    }

    public final ThreadGroup getThreadGroup() {
        return group;
    }

    public State getState() {
        synchronized (this) {
            if (!started && !isAlive()) {
                return State.NEW;
            }
        }
        switch (getState0()) {
        case 0:
            return State.TERMINATED;
        case 2:
            return State.BLOCKED;
        case 3:
            return State.WAITING;
        case 4:
            return State.TIMED_WAITING;
        default:
            return State.RUNNABLE;
        }
    }

    // getState0 returns what the thread is doing: 0 ended, 1 running, 2
    // blocked on a monitor, 3 waiting, 4 waiting with a timeout.
    private native int getState0();

    public String toString() {
        ThreadGroup g = group;
        return "Thread[" + name + "," + priority + "," + (g == null ? "" : g.getName()) + "]";
    }

    // getThreadLocal returns the value of local in this thread, its initial
    // value the first time.
    Object getThreadLocal(ThreadLocal<?> local) {
        IdentityHashMap<ThreadLocal<?>, Object> m = mapFor(local);
        if (m.containsKey(local)) {
            return m.get(local);
        }
        Object v = local.initialValue();
        m.put(local, v);
        return v;
    }

    void setThreadLocal(ThreadLocal<?> local, Object value) {
        mapFor(local).put(local, value);
    }

    private IdentityHashMap<ThreadLocal<?>, Object> mapFor(ThreadLocal<?> local) {
        if (local instanceof InheritableThreadLocal<?>) {
            if (inheritableLocals == null) {
                inheritableLocals = new IdentityHashMap<ThreadLocal<?>, Object>();
            }
            return inheritableLocals;
        }
        if (locals == null) {
            locals = new IdentityHashMap<ThreadLocal<?>, Object>();
        }
        return locals;
    }
}
