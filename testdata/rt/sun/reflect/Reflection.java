// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package sun.reflect;

public class Reflection {
	private Reflection() {
	}

	// getCallerClass returns the class of the method depth frames up the
	// stack, where 0 is getCallerClass itself, or null past the bottom.
	public static native Class<?> getCallerClass(int depth);
}
