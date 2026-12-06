// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run;

// Contend runs many threads against shared monitors: counting under a
// lock, a bounded buffer with wait and notifyAll, timed waits and joins,
// and interrupts of threads sleeping, waiting and blocked on monitor entry.
// Its output does not depend on scheduling.
public class Contend {
	static final Object lock = new Object();
	static int counter;

	public static void main(String[] args) throws Exception {
		counting();
		buffer();
		notifyAllWaiters();
		timedWait();
		joinTimeout();
		interruptMonitorEntry();
		interruptSleepAndWait();
		reentrantWait();
	}

	static void startAll(Thread[] ts) {
		for (Thread t : ts) {
			t.start();
		}
	}

	static void joinAll(Thread[] ts) throws InterruptedException {
		for (Thread t : ts) {
			t.join();
		}
	}

	static void counting() throws InterruptedException {
		final Counter shared = new Counter();
		Thread[] ts = new Thread[16];
		for (int i = 0; i < ts.length; i++) {
			ts[i] = new Thread() {
				public void run() {
					for (int j = 0; j < 5000; j++) {
						synchronized (lock) {
							counter++;
						}
						shared.add(2);
					}
				}
			};
		}
		startAll(ts);
		joinAll(ts);
		System.out.println("counter " + counter + ", shared " + shared.get());
	}

	static final class Counter {
		private long n;

		synchronized void add(int d) {
			n += d;
		}

		synchronized long get() {
			return n;
		}
	}

	static final class Buffer {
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

	static void buffer() throws InterruptedException {
		final Buffer b = new Buffer();
		final Counter total = new Counter();
		Thread[] ts = new Thread[16];
		for (int i = 0; i < ts.length; i++) {
			final boolean producer = i % 2 == 0;
			ts[i] = new Thread() {
				public void run() {
					try {
						for (int j = 1; j <= 1000; j++) {
							if (producer) {
								b.put(j);
							} else {
								total.add(b.take());
							}
						}
					} catch (InterruptedException e) {
						System.out.println("unexpected " + e);
					}
				}
			};
		}
		startAll(ts);
		joinAll(ts);
		System.out.println("buffer total " + total.get());
	}

	static void notifyAllWaiters() throws InterruptedException {
		final Object m = new Object();
		final int[] state = new int[3]; // ready, go, woken
		Thread[] ts = new Thread[8];
		for (int i = 0; i < ts.length; i++) {
			ts[i] = new Thread() {
				public void run() {
					synchronized (m) {
						state[0]++;
						m.notifyAll();
						while (state[1] == 0) {
							try {
								m.wait();
							} catch (InterruptedException e) {
								return;
							}
						}
						state[2]++;
					}
				}
			};
		}
		startAll(ts);
		synchronized (m) {
			while (state[0] < ts.length) {
				m.wait();
			}
			state[1] = 1;
			m.notifyAll();
		}
		joinAll(ts);
		System.out.println("woken " + state[2] + " of " + ts.length);
	}

	static void timedWait() throws InterruptedException {
		long start = System.nanoTime();
		synchronized (lock) {
			lock.wait(50);
		}
		long ms = (System.nanoTime() - start) / 1000000;
		System.out.println("wait(50) returned after the timeout: " + (ms >= 45));
	}

	static void joinTimeout() throws InterruptedException {
		final Object gate = new Object();
		Thread t = new Thread() {
			public void run() {
				synchronized (gate) {
					try {
						gate.wait();
						System.out.println("waiter woke");
					} catch (InterruptedException e) {
						System.out.println("waiter interrupted, flag " + isInterrupted());
					}
				}
			}
		};
		t.start();
		long start = System.nanoTime();
		t.join(30);
		long ms = (System.nanoTime() - start) / 1000000;
		System.out.println("join(30) returned after the timeout: " + (ms >= 25) + ", alive " + t.isAlive());
		t.interrupt();
		t.join();
		System.out.println("after interrupt: alive " + t.isAlive());
	}

	static void interruptMonitorEntry() throws InterruptedException {
		final Object m = new Object();
		Thread t = new Thread() {
			public void run() {
				synchronized (m) {
					System.out.println("entered, interrupted " + Thread.interrupted());
				}
			}
		};
		synchronized (m) {
			t.start();
			Thread.sleep(20);
			t.interrupt();
			Thread.sleep(20);
			System.out.println("blocked on entry after interrupt: alive " + t.isAlive());
		}
		t.join();
	}

	static void interruptSleepAndWait() throws InterruptedException {
		Thread.currentThread().interrupt();
		try {
			Thread.sleep(1000);
			System.out.println("slept");
		} catch (InterruptedException e) {
			System.out.println("sleep interrupted, flag " + Thread.currentThread().isInterrupted());
		}
		Thread.currentThread().interrupt();
		synchronized (lock) {
			try {
				lock.wait();
				System.out.println("waited");
			} catch (InterruptedException e) {
				System.out.println("wait interrupted, flag " + Thread.currentThread().isInterrupted() + ", holds lock " + Thread.holdsLock(lock));
			}
		}
		final Thread main = Thread.currentThread();
		Thread t = new Thread() {
			public void run() {
				try {
					Thread.sleep(10);
				} catch (InterruptedException e) {
					return;
				}
				main.interrupt();
			}
		};
		t.start();
		try {
			Thread.sleep(60000);
			System.out.println("slept a minute");
		} catch (InterruptedException e) {
			System.out.println("sleep interrupted by another thread");
		}
		t.join();
	}

	static void reentrantWait() throws InterruptedException {
		final Object m = new Object();
		final int[] seen = new int[1];
		Thread t = new Thread() {
			public void run() {
				synchronized (m) {
					seen[0] = 1;
					m.notifyAll();
				}
			}
		};
		synchronized (m) {
			synchronized (m) {
				t.start();
				while (seen[0] == 0) {
					m.wait();
				}
				System.out.println("other thread entered during wait, holds lock " + Thread.holdsLock(m));
			}
			System.out.println("after inner exit, holds lock " + Thread.holdsLock(m));
		}
		System.out.println("after outer exit, holds lock " + Thread.holdsLock(m));
		t.join();
	}
}
