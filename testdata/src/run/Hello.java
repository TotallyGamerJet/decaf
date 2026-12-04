// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

public class Hello {
	public static void main(String[] args) {
		System.out.println("Hello, world!");
		System.out.println(args.length + " args");
		for (int i = 0; i < args.length; i++) {
			System.out.println(i + ": " + args[i]);
		}
		System.out.println("héllo 世界 😀");
		System.err.println("to stderr");
	}
}
