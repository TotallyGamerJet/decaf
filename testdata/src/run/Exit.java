// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package run;

// Exit ends the program with System.exit while another thread is running.
public class Exit {
	public static void main(String[] args) {
		new Thread() {
			public void run() {
				Object o = new Object();
				synchronized (o) {
					try {
						o.wait();
					} catch (InterruptedException e) {
						System.out.println("interrupted");
					}
				}
			}
		}.start();
		System.out.println("exiting");
		try {
			System.exit(3);
		} finally {
			System.out.println("finally must not run");
		}
	}
}
