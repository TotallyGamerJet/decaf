// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run;

// Threads exercises threads, monitors, wait and notify, and interruption.
// Its output does not depend on scheduling.
public class Threads {
	static int counter;
	static final Object lock = new Object();

	static class Queue {
		private final int[] items = new int[4];
		private int head, count;

		synchronized void put(int v) throws InterruptedException {
			while (count == items.length) {
				wait();
			}
			items[(head + count) % items.length] = v;
			count++;
			notifyAll();
		}

		synchronized int take() throws InterruptedException {
			while (count == 0) {
				wait();
			}
			int v = items[head];
			head = (head + 1) % items.length;
			count--;
			notifyAll();
			return v;
		}
	}

	public static void main(String[] args) throws Exception {
		Thread[] ts = new Thread[4];
		for (int i = 0; i < ts.length; i++) {
			ts[i] = new Thread(new Runnable() {
				public void run() {
					for (int j = 0; j < 1000; j++) {
						synchronized (lock) {
							counter++;
						}
					}
				}
			});
			ts[i].start();
		}
		for (int i = 0; i < ts.length; i++) {
			ts[i].join();
		}
		System.out.println("counter " + counter);

		final Queue q = new Queue();
		final long[] total = new long[1];
		Thread consumer = new Thread("consumer") {
			public void run() {
				try {
					for (int i = 0; i < 100; i++) {
						total[0] += q.take();
					}
				} catch (InterruptedException e) {
					System.out.println("consumer interrupted");
				}
			}
		};
		consumer.start();
		for (int i = 1; i <= 100; i++) {
			q.put(i);
		}
		consumer.join();
		System.out.println("total " + total[0] + " " + consumer.getName() + " " + consumer.isAlive());

		final Object gate = new Object();
		final boolean[] state = new boolean[2];
		Thread sleeper = new Thread() {
			public void run() {
				synchronized (gate) {
					state[0] = true;
					gate.notifyAll();
				}
				try {
					Thread.sleep(60000);
					System.out.println("sleep finished");
				} catch (InterruptedException e) {
					state[1] = Thread.currentThread().isInterrupted();
					System.out.println("sleeper interrupted, flag " + state[1]);
				}
			}
		};
		synchronized (gate) {
			sleeper.start();
			while (!state[0]) {
				gate.wait();
			}
		}
		sleeper.interrupt();
		sleeper.join();

		Thread.currentThread().interrupt();
		System.out.println(Thread.interrupted() + " " + Thread.interrupted());
		synchronized (lock) {
			System.out.println(Thread.holdsLock(lock) + " " + Thread.holdsLock(gate));
		}
		try {
			lock.notify();
		} catch (IllegalMonitorStateException e) {
			System.out.println("IllegalMonitorStateException");
		}
		try {
			sleeper.start();
		} catch (IllegalThreadStateException e) {
			System.out.println("IllegalThreadStateException");
		}
		System.out.println(Thread.currentThread().getName());

		Thread daemon = new Thread() {
			public void run() {
				synchronized (this) {
					while (true) {
						try {
							wait();
						} catch (InterruptedException e) {
							// keep waiting until the VM exits
						}
					}
				}
			}
		};
		daemon.setDaemon(true);
		daemon.start();

		Thread last = new Thread() {
			public void run() {
				System.out.println("last thread ran");
			}
		};
		System.out.println("main done");
		last.start();
	}
}
