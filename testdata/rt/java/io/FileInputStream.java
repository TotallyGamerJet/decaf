// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.io;

// FileInputStream reads only from an existing file descriptor: the VM gives
// Java code no access to the host's files.
public class FileInputStream extends InputStream {
	private FileDescriptor fd;

	public FileInputStream(FileDescriptor fdObj) {
		if (fdObj == null) {
			throw new NullPointerException();
		}
		fd = fdObj;
	}

	public int read() throws IOException {
		byte[] b = new byte[1];
		int n = readBytes(b, 0, 1);
		return n <= 0 ? -1 : b[0] & 0xff;
	}

	public int read(byte[] b, int off, int len) throws IOException {
		return readBytes(b, off, len);
	}

	private native int readBytes(byte[] b, int off, int len) throws IOException;
}
