// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob;

public class Greeter {
	static {
		System.out.println("Greeter initialized by " + Greeter.class.getClassLoader().getClass().getName());
	}
}
