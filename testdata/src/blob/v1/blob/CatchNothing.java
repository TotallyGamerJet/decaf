// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob;

public class CatchNothing {
	static {
		try {
			System.out.println("CatchNothing runs");
		} catch (Oops e) {
			System.out.println("CatchNothing caught " + e);
		}
	}
}
