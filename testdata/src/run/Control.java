// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

// Control exercises branches, switches, loops and recursion.
public class Control {
	static String table(int i) {
		switch (i) {
		case -1:
			return "minus one";
		case 0:
			return "zero";
		case 1:
		case 2:
			return "one or two";
		case 3:
			return "three";
		case 5:
			return "five";
		default:
			return "other";
		}
	}

	static String lookup(int i) {
		switch (i) {
		case -1000000:
			return "-1e6";
		case 10:
			return "ten";
		case 1000:
			return "thousand";
		case 0x7fffffff:
			return "max";
		case 0x80000000:
			return "min";
		default:
			return "?";
		}
	}

	static int chars(String s) {
		int vowels = 0;
		for (int i = 0; i < s.length(); i++) {
			switch (s.charAt(i)) {
			case 'a':
			case 'e':
			case 'i':
			case 'o':
			case 'u':
				vowels++;
				break;
			default:
				break;
			}
		}
		return vowels;
	}

	static int fib(int n) {
		return n < 2 ? n : fib(n - 1) + fib(n - 2);
	}

	static long fact(long n) {
		return n <= 1 ? 1 : n * fact(n - 1);
	}

	static int ackermann(int m, int n) {
		if (m == 0) {
			return n + 1;
		}
		if (n == 0) {
			return ackermann(m - 1, 1);
		}
		return ackermann(m - 1, ackermann(m, n - 1));
	}

	static int deep(int n) {
		return n == 0 ? 0 : 1 + deep(n - 1);
	}

	static double mix(int a, long b, float c, double d, Object e, int f, long g) {
		return a + b + c + d + (e == null ? 0 : 1) + f + g;
	}

	public static void main(String[] args) {
		for (int i = -2; i < 7; i++) {
			System.out.println(i + " " + table(i) + " " + lookup(i));
		}
		System.out.println(lookup(10) + lookup(1000) + lookup(0x7fffffff) + lookup(0x80000000) + lookup(-1000000));
		System.out.println(chars("the quick brown fox jumps over the lazy dog"));

		int sum = 0;
		outer:
		for (int i = 0; i < 10; i++) {
			for (int j = 0; j < 10; j++) {
				if (j > i) {
					continue outer;
				}
				if (i * j > 40) {
					break outer;
				}
				sum += i * j;
			}
		}
		System.out.println("sum " + sum);
		int n = 0;
		do {
			n += 3;
		} while (n < 100);
		int w = 1;
		while (w < 1000) {
			w <<= 1;
		}
		System.out.println(n + " " + w);
		long primes = 0;
		for (int i = 2; i < 2000; i++) {
			boolean prime = true;
			for (int j = 2; j * j <= i; j++) {
				if (i % j == 0) {
					prime = false;
					break;
				}
			}
			if (prime) {
				primes += i;
			}
		}
		System.out.println("primes " + primes);
		System.out.println(fib(20) + " " + fact(20) + " " + ackermann(2, 3) + " " + deep(3000));
		System.out.println(mix(1, 2L, 3f, 4.0, null, 5, 6L) + " " + mix(-1, -2L, -3f, -4.0, "x", -5, -6L));
		boolean t = n > 5, f = n < 5;
		System.out.println((t && f) + " " + (t || f) + " " + (t ^ f) + " " + (!t) + " " + (t & !f) + " " + (f | t));
		Object o = null;
		System.out.println((o == null) + " " + (o != null) + " " + (args == args));
		int[] counts = new int[4];
		for (int i = 0; i < 100; i++) {
			counts[i & 3] += i;
		}
		System.out.println(counts[0] + " " + counts[1] + " " + counts[2] + " " + counts[3]);
	}
}
