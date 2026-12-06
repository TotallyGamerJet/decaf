// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob;

public class CatchOther {
	static void thrower() {
		throw new IllegalStateException("other");
	}

	static {
		try {
			thrower();
		} catch (Oops e) {
			System.out.println("CatchOther caught " + e);
		}
	}
}
