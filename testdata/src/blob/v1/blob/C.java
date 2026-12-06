// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package blob;

public class C {
	static {
		System.out.println("C calls " + D.m(new T()));
	}
}
