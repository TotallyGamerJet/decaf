// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run.lib;

// Greeting is the library that run.JarMain uses: in the JAR tests it comes
// from a second archive named by the first's Class-Path attribute.
public class Greeting {
	public static String text() {
		return "Hello from a library";
	}
}
