// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob.other;

public class CatchHiddenSame {
	static void thrower(RuntimeException e) {
		throw e;
	}

	static {
		try {
			thrower(new RuntimeException("runtime"));
		} catch (blob.HiddenOops e) {
			System.out.println("CatchHiddenSame caught " + e);
		}
	}
}
