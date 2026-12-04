// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

// Uncaught throws an exception with a cause out of main.
public class Uncaught {
	static void fail(int depth) {
		if (depth == 0) {
			try {
				Object o = null;
				o.toString();
			} catch (NullPointerException e) {
				throw new IllegalStateException("failed", e);
			}
		}
		fail(depth - 1);
	}

	public static void main(String[] args) {
		System.out.println("before");
		fail(2);
	}
}
