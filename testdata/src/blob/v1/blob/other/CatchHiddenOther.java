// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob.other;

public class CatchHiddenOther {
	static void thrower(RuntimeException e) {
		throw e;
	}

	static {
		try {
			thrower(new IllegalStateException("other"));
		} catch (blob.HiddenOops e) {
			System.out.println("CatchHiddenOther caught " + e);
		}
	}
}
