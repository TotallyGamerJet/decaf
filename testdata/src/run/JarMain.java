// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

import run.lib.Greeting;

// JarMain is the main class of testdata/jars/app.jar, whose manifest puts
// lib/greeting.jar, holding run.lib.Greeting, on the class path.
public class JarMain {
	public static void main(String[] args) {
		System.out.println(Greeting.text() + ", " + args.length + " args");
		System.out.println("same loader: " + (Greeting.class.getClassLoader() == JarMain.class.getClassLoader()));
	}
}
