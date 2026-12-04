// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.io;

// PrintStream writes UTF-8 and never throws IOException: like the JDK's, it
// records the failure for checkError.
public class PrintStream extends OutputStream {
	private final OutputStream out;
	private boolean trouble;

	public PrintStream(OutputStream out) {
		if (out == null) {
			throw new NullPointerException("Null output stream");
		}
		this.out = out;
	}

	public synchronized void write(int b) {
		try {
			out.write(b);
		} catch (IOException e) {
			trouble = true;
		}
	}

	public synchronized void write(byte[] buf, int off, int len) {
		try {
			out.write(buf, off, len);
		} catch (IOException e) {
			trouble = true;
		}
	}

	public synchronized void flush() {
		try {
			out.flush();
		} catch (IOException e) {
			trouble = true;
		}
	}

	public boolean checkError() {
		return trouble;
	}

	private void write(String s) {
		byte[] b = s.getBytes();
		write(b, 0, b.length);
	}

	public void print(String s) {
		write(s == null ? "null" : s);
	}

	public void print(Object obj) {
		write(String.valueOf(obj));
	}

	public void print(boolean b) {
		write(String.valueOf(b));
	}

	public void print(char c) {
		write(String.valueOf(c));
	}

	public void print(int i) {
		write(String.valueOf(i));
	}

	public void print(long l) {
		write(String.valueOf(l));
	}

	public void print(float f) {
		write(String.valueOf(f));
	}

	public void print(double d) {
		write(String.valueOf(d));
	}

	public void print(char[] s) {
		write(new String(s));
	}

	public void println() {
		write("\n");
	}

	public synchronized void println(String x) {
		print(x);
		println();
	}

	public synchronized void println(Object x) {
		print(String.valueOf(x));
		println();
	}

	public synchronized void println(boolean x) {
		print(x);
		println();
	}

	public synchronized void println(char x) {
		print(x);
		println();
	}

	public synchronized void println(int x) {
		print(x);
		println();
	}

	public synchronized void println(long x) {
		print(x);
		println();
	}

	public synchronized void println(float x) {
		print(x);
		println();
	}

	public synchronized void println(double x) {
		print(x);
		println();
	}

	public synchronized void println(char[] x) {
		print(x);
		println();
	}
}
