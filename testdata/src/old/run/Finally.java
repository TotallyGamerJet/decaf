// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

// Finally is compiled for class-file versions 45.3 to 49, with every finally
// block as a jsr/ret subroutine. It avoids string concatenation, which
// these targets compile to StringBuffer calls.
public class Finally {
	static int calls;

	static int plain(int x) {
		try {
			x += 1;
		} finally {
			x *= 10;
		}
		return x;
	}

	static int returnInTry(int x) {
		try {
			return x;
		} finally {
			calls++;
		}
	}

	static int overrideReturn() {
		try {
			return 1;
		} finally {
			if (calls >= 0) {
				return 2;
			}
		}
	}

	static int nested(int x) {
		try {
			try {
				if (x > 0) {
					throw new IllegalArgumentException();
				}
				x = 5;
			} finally {
				x += 100;
			}
		} catch (IllegalArgumentException e) {
			x += 1000;
		} finally {
			x += 10000;
		}
		return x;
	}

	static int loop() {
		int total = 0;
		for (int i = 0; i < 10; i++) {
			try {
				if (i == 3) {
					continue;
				}
				if (i == 7) {
					break;
				}
				total += i;
			} finally {
				total += 100;
			}
		}
		return total;
	}

	static long wide(long a, double b) {
		long r;
		try {
			r = a * 2;
		} finally {
			b = b * 2;
		}
		return r + (long) b;
	}

	static Object lock = new Object();

	static int sync(int x) {
		synchronized (lock) {
			try {
				return x + 1;
			} finally {
				calls++;
			}
		}
	}

	static void print(String label, long v) {
		System.out.print(label);
		System.out.print(' ');
		System.out.println(v);
	}

	public static void main(String[] args) {
		print("plain", plain(4));
		print("returnInTry", returnInTry(7));
		print("overrideReturn", overrideReturn());
		print("nested0", nested(0));
		print("nested1", nested(1));
		print("loop", loop());
		print("wide", wide(21, 1.5));
		print("sync", sync(41));
		print("calls", calls);
		try {
			try {
				throw new RuntimeException("through finally");
			} finally {
				calls += 10;
			}
		} catch (RuntimeException e) {
			System.out.println(e.getMessage());
		}
		print("calls", calls);
	}
}
