// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

public interface CharSequence {
	int length();

	char charAt(int index);

	CharSequence subSequence(int start, int end);

	String toString();
}
