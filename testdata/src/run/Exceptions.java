// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run;

// Exceptions exercises throwing and catching, finally blocks, the
// exceptions the VM throws, stack traces and class initialization errors.
public class Exceptions {
	static class MyException extends Exception {
		final int code;

		MyException(String msg, int code) {
			super(msg);
			this.code = code;
		}
	}

	static class BadInit {
		static int value = compute();

		static int compute() {
			throw new IllegalStateException("init failed");
		}
	}

	static class BadInitError {
		static {
			if (true) {
				throw new Error("error in init");
			}
		}

		static void touch() {
		}
	}

	static int depth;

	static void recurse() {
		depth++;
		recurse();
	}

	static void thrower(int kind) throws MyException {
		switch (kind) {
		case 0:
			throw new MyException("checked", 42);
		case 1:
			throw new IllegalArgumentException("unchecked");
		case 2:
			throw new Error("error");
		default:
			return;
		}
	}

	static int finallyOverride() {
		try {
			return 1;
		} finally {
			return 2;
		}
	}

	static int finallyOrder(StringBuilder log) {
		int x = 10;
		try {
			log.append("try ");
			return x;
		} finally {
			x = 20;
			log.append("finally ");
		}
	}

	static String nested(int kind) {
		StringBuilder log = new StringBuilder();
		try {
			try {
				log.append("a");
				thrower(kind);
				log.append("b");
			} catch (IllegalArgumentException e) {
				log.append("c");
				throw new RuntimeException("wrapped", e);
			} finally {
				log.append("d");
			}
			log.append("e");
		} catch (MyException e) {
			log.append("f").append(e.code);
		} catch (RuntimeException e) {
			log.append("g:").append(e.getMessage()).append(":").append(e.getCause().getMessage());
		} catch (Throwable e) {
			log.append("h:").append(e);
		} finally {
			log.append("i");
		}
		return log.toString();
	}

	static void npe(Object o) {
		o.hashCode();
	}

	public static void main(String[] args) {
		for (int k = 0; k < 4; k++) {
			System.out.println(k + " " + nested(k));
		}
		System.out.println(finallyOverride());
		StringBuilder log = new StringBuilder();
		System.out.println(finallyOrder(log) + " " + log);

		Object[] tests = new Object[8];
		for (int k = 0; k < 8; k++) {
			try {
				switch (k) {
				case 0:
					npe(null);
					break;
				case 1:
					int[] a = new int[2];
					a[2] = 1;
					break;
				case 2:
					Object s = "str";
					Integer i = (Integer) s;
					break;
				case 3:
					int[] n = new int[-1];
					break;
				case 4:
					int z = 0;
					System.out.println(5 / z);
					break;
				case 5:
					Object[] objs = new String[1];
					objs[0] = new Object();
					break;
				case 6:
					int[] arr = null;
					System.out.println(arr.length);
					break;
				case 7:
					Object lock = null;
					synchronized (lock) {
						System.out.println("unreachable");
					}
					break;
				}
			} catch (RuntimeException e) {
				StackTraceElement[] st = e.getStackTrace();
				System.out.println(k + " " + e + " at " + st[0]);
			}
		}

		try {
			recurse();
		} catch (StackOverflowError e) {
			System.out.println("StackOverflowError " + (depth > 500));
		}

		for (int k = 0; k < 2; k++) {
			try {
				System.out.println(BadInit.value);
			} catch (Throwable e) {
				System.out.println(e.getClass().getName() + " cause=" + e.getCause());
			}
		}
		for (int k = 0; k < 2; k++) {
			try {
				BadInitError.touch();
			} catch (Throwable e) {
				System.out.println(e);
			}
		}

		try {
			thrower(0);
		} catch (MyException e) {
			StackTraceElement[] st = e.getStackTrace();
			for (int i = 0; i < st.length; i++) {
				System.out.println("  " + st[i].getClassName() + "." + st[i].getMethodName() + ":" + st[i].getLineNumber()
						+ " " + st[i].getFileName());
			}
		}
		Throwable t = new Throwable("outer", new Exception("inner"));
		System.out.println(t + " / " + t.getCause() + " / " + t.getCause().getCause());
		try {
			t.initCause(null);
		} catch (IllegalStateException e) {
			System.out.println(e.getMessage());
		}
		try {
			throw new AssertionError("assert " + 1);
		} catch (AssertionError e) {
			System.out.println(e);
		}
		System.out.println("done");
	}
}
