// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.io;

public abstract class InputStream {
	public abstract int read() throws IOException;

	public int read(byte[] b) throws IOException {
		return read(b, 0, b.length);
	}

	public int read(byte[] b, int off, int len) throws IOException {
		if (off < 0 || len < 0 || len > b.length - off) {
			throw new IndexOutOfBoundsException();
		}
		int i = 0;
		for (; i < len; i++) {
			int c = read();
			if (c == -1) {
				return i == 0 ? -1 : i;
			}
			b[off + i] = (byte) c;
		}
		return i;
	}

	public void close() throws IOException {
	}
}
