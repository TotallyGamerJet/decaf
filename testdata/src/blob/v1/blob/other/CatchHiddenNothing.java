// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package blob.other;

public class CatchHiddenNothing {
	static void thrower(RuntimeException e) {
		throw e;
	}

	static {
		try {
			System.out.println("CatchHiddenNothing runs");
		} catch (blob.HiddenOops e) {
			System.out.println("CatchHiddenNothing caught " + e);
		}
	}
}
