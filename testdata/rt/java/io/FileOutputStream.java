// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.io;

// FileOutputStream writes only to an existing file descriptor: the VM gives
// Java code no access to the host's files.
public class FileOutputStream extends OutputStream {
	private FileDescriptor fd;

	public FileOutputStream(FileDescriptor fdObj) {
		if (fdObj == null) {
			throw new NullPointerException();
		}
		fd = fdObj;
	}

	public void write(int b) throws IOException {
		byte[] buf = {(byte) b};
		writeBytes(buf, 0, 1);
	}

	public void write(byte[] b, int off, int len) throws IOException {
		writeBytes(b, off, len);
	}

	private native void writeBytes(byte[] b, int off, int len) throws IOException;
}
