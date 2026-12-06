// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob;

// v2 changes the members that the Use classes, compiled against this
// version, refer to.
public class Target {
	public static int f = 1;
	public static int s = 2;
	public static int m() {
		return 3;
	}
	public static int n() {
		return 4;
	}
	static int pkg = 5;
	public static int p = 6;
	public static int gone = 7;
}
