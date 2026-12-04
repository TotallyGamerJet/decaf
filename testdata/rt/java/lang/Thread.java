// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public class Thread implements Runnable {
	private static native void registerNatives();

	static {
		registerNatives();
	}

	public static final int MIN_PRIORITY = 1;
	public static final int NORM_PRIORITY = 5;
	public static final int MAX_PRIORITY = 10;

	private static int threadInitNumber;

	private volatile String name;
	private int priority;
	private boolean daemon;
	private Runnable target;

	private static synchronized int nextThreadNum() {
		return threadInitNumber++;
	}

	public Thread() {
		init(null, "Thread-" + nextThreadNum());
	}

	public Thread(Runnable target) {
		init(target, "Thread-" + nextThreadNum());
	}

	public Thread(String name) {
		init(null, name);
	}

	public Thread(Runnable target, String name) {
		init(target, name);
	}

	private void init(Runnable target, String name) {
		if (name == null) {
			throw new NullPointerException("name cannot be null");
		}
		Thread parent = currentThread();
		this.name = name;
		this.target = target;
		if (parent != null && parent != this) {
			this.daemon = parent.daemon;
			this.priority = parent.priority;
		} else {
			this.priority = NORM_PRIORITY;
		}
	}

	public static native Thread currentThread();

	public static native void yield();

	public static native void sleep(long millis) throws InterruptedException;

	public synchronized void start() {
		start0();
	}

	private native void start0();

	public void run() {
		if (target != null) {
			target.run();
		}
	}

	public void interrupt() {
		interrupt0();
	}

	public static boolean interrupted() {
		return currentThread().isInterrupted(true);
	}

	public boolean isInterrupted() {
		return isInterrupted(false);
	}

	private native boolean isInterrupted(boolean clearInterrupted);

	public final native boolean isAlive();

	public final void setPriority(int newPriority) {
		if (newPriority > MAX_PRIORITY || newPriority < MIN_PRIORITY) {
			throw new IllegalArgumentException();
		}
		priority = newPriority;
		setPriority0(newPriority);
	}

	public final int getPriority() {
		return priority;
	}

	public final void setName(String name) {
		if (name == null) {
			throw new NullPointerException("name cannot be null");
		}
		this.name = name;
	}

	public final String getName() {
		return name;
	}

	public final synchronized void join(long millis) throws InterruptedException {
		long base = System.currentTimeMillis();
		long now = 0;
		if (millis < 0) {
			throw new IllegalArgumentException("timeout value is negative");
		}
		if (millis == 0) {
			while (isAlive()) {
				wait(0);
			}
		} else {
			while (isAlive()) {
				long delay = millis - now;
				if (delay <= 0) {
					break;
				}
				wait(delay);
				now = System.currentTimeMillis() - base;
			}
		}
	}

	public final void join() throws InterruptedException {
		join(0);
	}

	public final void setDaemon(boolean on) {
		if (isAlive()) {
			throw new IllegalThreadStateException();
		}
		daemon = on;
	}

	public final boolean isDaemon() {
		return daemon;
	}

	public String toString() {
		return "Thread[" + getName() + "," + getPriority() + "]";
	}

	public static native boolean holdsLock(Object obj);

	private native void setPriority0(int newPriority);

	private native void interrupt0();

	// Called by the VM when the thread ends with an exception.
	private void dispatchUncaughtException(Throwable e) {
		System.err.print("Exception in thread \"" + getName() + "\" ");
		e.printStackTrace(System.err);
	}
}
