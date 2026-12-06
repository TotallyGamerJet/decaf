// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run;

// Raise checks exceptions raised while making or throwing other exceptions,
// and that monitors are released when synchronized code completes
// abruptly.
public class Raise {
	// An exception whose constructor throws another.
	static class BadConstructor extends RuntimeException {
		BadConstructor() {
			super("never thrown");
			if (this != null) {
				throw new IllegalStateException("from the constructor");
			}
		}
	}

	// An exception whose constructor makes another, without end.
	static class Endless extends RuntimeException {
		Endless() {
			new Endless();
		}
	}

	// An exception whose class fails to initialize.
	static class BadInit extends RuntimeException {
		static int x = fail();

		static int fail() {
			throw new UnsupportedOperationException("in <clinit>");
		}
	}

	// An exception whose fillInStackTrace throws.
	static class BadFill extends RuntimeException {
		public synchronized Throwable fillInStackTrace() {
			throw new ArithmeticException("from fillInStackTrace");
		}
	}

	// An exception without a stack trace.
	static class NoTrace extends RuntimeException {
		public Throwable fillInStackTrace() {
			return this;
		}
	}

	static int depth;

	// overflow recurses until the stack overflows, and then throws a new
	// exception from each catch of StackOverflowError: making it near the
	// end of the stack overflows again, until there is room.
	static void overflow() {
		depth++;
		try {
			overflow();
		} catch (StackOverflowError e) {
			throw new IllegalStateException("made after the overflow");
		}
	}

	static synchronized void staticThrow() {
		throw new RuntimeException("static synchronized");
	}

	synchronized void nullThrow() {
		Object o = null;
		o.hashCode();
	}

	synchronized void nested(int n) {
		synchronized (this) {
			if (n == 0) {
				throw new Error("nested");
			}
			nested(n - 1);
		}
	}

	static int divide(int a, int b) {
		synchronized (Raise.class) {
			return a / b;
		}
	}

	public static void main(String[] args) throws Exception {
		try {
			throw new BadConstructor();
		} catch (RuntimeException e) {
			System.out.println("bad constructor: " + e);
		}
		try {
			new Endless();
		} catch (StackOverflowError e) {
			System.out.println("endless constructors: " + e.getClass().getName());
		}
		for (int i = 0; i < 2; i++) {
			try {
				throw new BadInit();
			} catch (Throwable e) {
				System.out.println("bad initializer: " + e + ", cause " + e.getCause());
			}
		}
		try {
			throw new BadFill();
		} catch (ArithmeticException e) {
			System.out.println("bad fillInStackTrace: " + e);
		}
		try {
			throw new NoTrace();
		} catch (NoTrace e) {
			System.out.println("no trace: " + e.getStackTrace().length + " frames");
		}
		try {
			overflow();
		} catch (IllegalStateException e) {
			System.out.println("after overflow: " + e.getMessage() + ", deep: " + (depth > 100));
		}

		final Raise r = new Raise();
		try {
			staticThrow();
		} catch (RuntimeException e) {
			System.out.println(e.getMessage() + ": holds lock " + Thread.holdsLock(Raise.class));
		}
		try {
			r.nullThrow();
		} catch (NullPointerException e) {
			System.out.println("synchronized NPE: holds lock " + Thread.holdsLock(r));
		}
		try {
			r.nested(3);
		} catch (Error e) {
			System.out.println(e.getMessage() + ": holds lock " + Thread.holdsLock(r));
		}
		try {
			divide(1, 0);
		} catch (ArithmeticException e) {
			System.out.println("synchronized block: holds lock " + Thread.holdsLock(Raise.class));
		}
		Thread t = new Thread() {
			public void run() {
				synchronized (r) {
					synchronized (Raise.class) {
						System.out.println("another thread takes both locks");
					}
				}
			}
		};
		t.start();
		t.join();
	}
}
