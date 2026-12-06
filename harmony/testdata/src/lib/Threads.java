// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package lib;

import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
import java.util.concurrent.locks.*;

// Threads exercises java.util.concurrent, thread states, interrupts,
// thread locals, uncaught exception handlers and shutdown hooks.
public class Threads {
	static int shared;
	static volatile boolean go;

	public static void main(String[] args) throws Exception {
		ExecutorService pool = Executors.newFixedThreadPool(4);
		List<Future<Long>> futures = new ArrayList<Future<Long>>();
		for (int i = 0; i < 8; i++) {
			final int base = i;
			futures.add(pool.submit(new Callable<Long>() {
				public Long call() {
					long s = 0;
					for (int j = 0; j < 10000; j++) {
						s += (long) j * base;
					}
					return s;
				}
			}));
		}
		long total = 0;
		for (Future<Long> f : futures) {
			total += f.get();
		}
		System.out.println("sum " + total);
		Future<?> failing = pool.submit(new Runnable() {
			public void run() {
				throw new IllegalStateException("task failed");
			}
		});
		try {
			failing.get();
		} catch (ExecutionException e) {
			System.out.println("ExecutionException: " + e.getCause());
		}
		List<Callable<String>> tasks = new ArrayList<Callable<String>>();
		for (final String s : new String[] { "x", "y", "z" }) {
			tasks.add(new Callable<String>() {
				public String call() {
					return s + s;
				}
			});
		}
		StringBuilder all = new StringBuilder();
		for (Future<String> f : pool.invokeAll(tasks)) {
			all.append(f.get());
		}
		System.out.println(all);
		pool.shutdown();
		System.out.println(pool.awaitTermination(10, TimeUnit.SECONDS) + " " + pool.isShutdown() + " " + pool.isTerminated());

		final AtomicInteger atomic = new AtomicInteger();
		final AtomicLong along = new AtomicLong();
		final ConcurrentHashMap<Integer, Integer> chm = new ConcurrentHashMap<Integer, Integer>();
		final CountDownLatch start = new CountDownLatch(1);
		final CountDownLatch done = new CountDownLatch(6);
		final Object lock = new Object();
		final ReentrantLock rl = new ReentrantLock();
		final int[] guarded = new int[1];
		final CyclicBarrier barrier = new CyclicBarrier(6);
		for (int t = 0; t < 6; t++) {
			final int id = t;
			new Thread("worker-" + t) {
				public void run() {
					try {
						start.await();
						for (int i = 0; i < 500; i++) {
							atomic.incrementAndGet();
							along.addAndGet(i);
							synchronized (lock) {
								shared++;
							}
							rl.lock();
							try {
								guarded[0]++;
							} finally {
								rl.unlock();
							}
							Integer old = chm.putIfAbsent(i % 50, id);
							if (old != null) {
								chm.replace(i % 50, old, old);
							}
						}
						barrier.await();
					} catch (Exception e) {
						throw new RuntimeException(e);
					} finally {
						done.countDown();
					}
				}
			}.start();
		}
		start.countDown();
		done.await();
		System.out.println(atomic.get() + " " + along.get() + " " + shared + " " + guarded[0] + " " + chm.size() + " " + atomic.compareAndSet(3000, 1) + " " + atomic.getAndAdd(5) + " " + atomic);

		final BlockingQueue<Integer> q = new ArrayBlockingQueue<Integer>(2);
		Thread producer = new Thread() {
			public void run() {
				try {
					for (int i = 1; i <= 10; i++) {
						q.put(i);
					}
					q.put(-1);
				} catch (InterruptedException e) {
					throw new RuntimeException(e);
				}
			}
		};
		producer.start();
		int sum = 0;
		for (int v; (v = q.take()) != -1;) {
			sum += v;
		}
		producer.join();
		System.out.println("queue sum " + sum + " " + producer.getState() + " " + producer.isAlive());

		final Condition cond = rl.newCondition();
		final boolean[] ready = new boolean[1];
		Thread waiter = new Thread() {
			public void run() {
				rl.lock();
				try {
					while (!ready[0]) {
						cond.await();
					}
				} catch (InterruptedException e) {
					throw new RuntimeException(e);
				} finally {
					rl.unlock();
				}
			}
		};
		waiter.start();
		while (waiter.getState() != Thread.State.WAITING) {
			Thread.yield();
		}
		rl.lock();
		System.out.println("waiter " + waiter.getState() + " " + rl.hasWaiters(cond));
		ready[0] = true;
		cond.signalAll();
		rl.unlock();
		waiter.join();
		System.out.println("waiter " + waiter.getState());

		Thread sleeper = new Thread() {
			public void run() {
				try {
					Thread.sleep(60000);
					System.out.println("not interrupted");
				} catch (InterruptedException e) {
					System.out.println("interrupted " + isInterrupted());
				}
			}
		};
		sleeper.start();
		while (sleeper.getState() != Thread.State.TIMED_WAITING) {
			Thread.yield();
		}
		sleeper.interrupt();
		sleeper.join();
		Thread.currentThread().interrupt();
		System.out.println(Thread.interrupted() + " " + Thread.interrupted());

		final Semaphore sem = new Semaphore(0);
		Thread parker = new Thread() {
			public void run() {
				while (!go) {
					LockSupport.park(); // may return spuriously
				}
				sem.release(2);
			}
		};
		parker.start();
		while (parker.getState() != Thread.State.WAITING) {
			Thread.yield();
		}
		go = true;
		LockSupport.unpark(parker);
		sem.acquire(2);
		parker.join();
		System.out.println("parked and released " + sem.availablePermits());

		final ThreadLocal<String> tl = new ThreadLocal<String>() {
			protected String initialValue() {
				return "init-" + Thread.currentThread().getName();
			}
		};
		final InheritableThreadLocal<String> itl = new InheritableThreadLocal<String>();
		tl.set("main value");
		itl.set("inherited");
		final String[] seen = new String[2];
		Thread child = new Thread("child") {
			public void run() {
				seen[0] = tl.get();
				seen[1] = itl.get();
			}
		};
		child.start();
		child.join();
		System.out.println(tl.get() + " " + seen[0] + " " + seen[1]);

		final StringBuilder order = new StringBuilder();
		final Object mon = new Object();
		Thread notified = new Thread() {
			public void run() {
				synchronized (mon) {
					order.append("w");
					mon.notify();
					try {
						mon.wait();
					} catch (InterruptedException e) {
						throw new RuntimeException(e);
					}
					order.append("n");
				}
			}
		};
		synchronized (mon) {
			notified.start();
			mon.wait();
			order.append("m");
			mon.notifyAll();
		}
		notified.join();
		System.out.println(order + " " + Thread.holdsLock(mon));

		ThreadGroup group = new ThreadGroup("tg");
		Thread inGroup = new Thread(group, new Runnable() {
			public void run() {
				throw new UnsupportedOperationException("in group");
			}
		}, "grouped");
		inGroup.setUncaughtExceptionHandler(new Thread.UncaughtExceptionHandler() {
			public void uncaughtException(Thread t, Throwable e) {
				System.out.println("handler: " + t.getName() + " " + e.getMessage() + " " + t.getThreadGroup().getName());
			}
		});
		inGroup.start();
		inGroup.join();
		System.out.println(group.getName() + " " + group.getParent().getName() + " " + Thread.currentThread().getName() + " " + Thread.currentThread().getPriority() + " " + Thread.currentThread().isDaemon());

		ScheduledExecutorService ses = Executors.newSingleThreadScheduledExecutor();
		ScheduledFuture<String> sf = ses.schedule(new Callable<String>() {
			public String call() {
				return "scheduled";
			}
		}, 10, TimeUnit.MILLISECONDS);
		System.out.println(sf.get());
		ses.shutdownNow();
		CopyOnWriteArrayList<Integer> cow = new CopyOnWriteArrayList<Integer>(Arrays.asList(1, 2, 3));
		for (Integer i : cow) {
			cow.add(i * 10);
		}
		ConcurrentSkipListMap<String, Integer> skip = new ConcurrentSkipListMap<String, Integer>();
		skip.put("b", 2);
		skip.put("a", 1);
		System.out.println(cow + " " + skip + " " + TimeUnit.MINUTES.toSeconds(2) + " " + new LinkedBlockingQueue<Integer>(Arrays.asList(4, 5)).poll(1, TimeUnit.SECONDS) + " " + new Exchanger<String>().getClass().getSimpleName());

		Runtime.getRuntime().addShutdownHook(new Thread() {
			public void run() {
				System.out.println("shutdown hook ran");
			}
		});
		Thread daemon = new Thread() {
			public void run() {
				try {
					Thread.sleep(600000);
				} catch (InterruptedException e) {
				}
			}
		};
		daemon.setDaemon(true);
		daemon.start();
		Thread last = new Thread() {
			public void run() {
				try {
					Thread.sleep(20);
				} catch (InterruptedException e) {
				}
				System.out.println("last non-daemon thread done");
			}
		};
		last.start();
		System.out.println("main done");
	}
}
