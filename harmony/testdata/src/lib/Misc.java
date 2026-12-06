// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package lib;

import java.io.*;
import java.lang.ref.*;
import java.net.*;
import java.security.*;
import java.util.*;
import java.util.logging.*;

// Misc exercises system services: properties, resources, exceptions and
// their stack traces, security, logging, URIs and hashing.
public class Misc {
	static class Resource {
		String name;

		Resource(String name) {
			this.name = name;
		}
	}

	static void deep(int n) {
		if (n == 0) {
			throw new IllegalStateException("bottom");
		}
		deep(n - 1);
	}

	static void wrap() {
		try {
			deep(3);
		} catch (IllegalStateException e) {
			throw new RuntimeException("wrapped", e);
		}
	}

	public static void main(String[] args) throws Exception {
		System.out.println(System.getProperty("line.separator").length() + " " + System.getProperty("file.separator") + " " + System.getProperty("path.separator") + " " + System.getProperty("nope", "default") + " " + System.getProperty("java.specification.version").startsWith("1.")
				+ " " + System.getProperty("user.language") + " " + System.getProperty("file.encoding"));
		System.setProperty("custom.key", "v");
		System.out.println(System.getProperty("custom.key") + " " + System.clearProperty("custom.key") + " " + System.getProperty("custom.key") + " " + Boolean.getBoolean("custom.key") + " " + Integer.getInteger("custom.int", 7));
		long t0 = System.currentTimeMillis();
		long n0 = System.nanoTime();
		System.out.println((t0 > 1700000000000L) + " " + (System.nanoTime() >= n0));
		int[] src = { 1, 2, 3, 4, 5 };
		System.arraycopy(src, 0, src, 1, 4);
		System.out.println(Arrays.toString(src));
		try {
			System.arraycopy(src, 0, new long[5], 0, 1);
		} catch (ArrayStoreException e) {
			System.out.println("ArrayStoreException");
		}
		Object[] objs = new Integer[1];
		try {
			objs[0] = "s";
		} catch (ArrayStoreException e) {
			System.out.println("ArrayStoreException " + e.getMessage());
		}

		InputStream in = Misc.class.getResourceAsStream("resource.txt");
		BufferedReader r = new BufferedReader(new InputStreamReader(in, "UTF-8"));
		System.out.println(r.readLine() + " | " + r.readLine());
		r.close();
		URL url = Misc.class.getResource("/lib/resource.txt");
		System.out.println((url != null) + " " + (Misc.class.getResource("missing.txt") == null) + " " + Misc.class.getClassLoader().getResource("lib/resource.txt").getPath().endsWith("lib/resource.txt"));
		InputStream viaURL = url.openStream();
		System.out.println(viaURL.read() + " " + Collections.list(Misc.class.getClassLoader().getResources("lib/resource.txt")).size() + " " + (ClassLoader.getSystemResource("lib/resource.txt") != null));
		viaURL.close();
		Properties props = new Properties();
		props.load(Misc.class.getResourceAsStream("app.properties"));
		System.out.println(new TreeMap<Object, Object>(props));
		ResourceBundle rb = ResourceBundle.getBundle("lib.Messages", Locale.US);
		System.out.println(rb.getString("greeting") + " " + rb.getString("only.base") + " " + rb.getLocale());

		try {
			wrap();
		} catch (RuntimeException e) {
			StringWriter sw = new StringWriter();
			e.printStackTrace(new PrintWriter(sw));
			System.out.print(sw);
			StackTraceElement top = e.getStackTrace()[0];
			System.out.println(top.getClassName() + " " + top.getMethodName() + " " + top.getFileName() + " " + top.getLineNumber() + " " + e.getCause().getStackTrace().length);
		}
		Throwable custom = new Throwable("custom");
		custom.setStackTrace(new StackTraceElement[] { new StackTraceElement("a.B", "c", "B.java", 10), new StackTraceElement("d.E", "f", null, -2) });
		custom.printStackTrace(System.out);
		try {
			Object o = "string";
			Integer i = (Integer) o;
		} catch (ClassCastException e) {
			System.out.println("ClassCastException");
		}
		try {
			int[] a = new int[-1];
		} catch (NegativeArraySizeException e) {
			System.out.println("NegativeArraySizeException");
		}
		try {
			Object o = null;
			o.toString();
		} catch (NullPointerException e) {
			System.out.println("NullPointerException " + e.getMessage());
		}
		try {
			System.out.println(10 / (src.length - 5));
		} catch (ArithmeticException e) {
			System.out.println("ArithmeticException " + e.getMessage());
		}
		try {
			"abc".charAt(5);
		} catch (StringIndexOutOfBoundsException e) {
			System.out.println("StringIndexOutOfBoundsException");
		}
		try {
			new ArrayList<String>().get(0);
		} catch (IndexOutOfBoundsException e) {
			System.out.println("IndexOutOfBoundsException");
		}
		try {
			throw new Error("an error");
		} catch (Error e) {
			System.out.println(e + " " + e.getLocalizedMessage() + " " + new Exception((String) null) + " " + new Exception(new IOException("io")).getMessage());
		}

		MessageDigest md5 = MessageDigest.getInstance("MD5");
		MessageDigest sha = MessageDigest.getInstance("SHA-1");
		byte[] msg = "The quick brown fox jumps over the lazy dog".getBytes("UTF-8");
		System.out.println(hex(md5.digest(msg)) + " " + hex(sha.digest(msg)) + " " + md5.getAlgorithm() + " " + sha.getDigestLength());
		try {
			MessageDigest.getInstance("NOPE");
		} catch (NoSuchAlgorithmException e) {
			System.out.println("NoSuchAlgorithmException");
		}
		SecureRandom sr = new SecureRandom();
		byte[] rnd = new byte[16];
		sr.nextBytes(rnd);
		System.out.println("secure random " + rnd.length);
		String priv = AccessController.doPrivileged(new PrivilegedAction<String>() {
			public String run() {
				return "privileged";
			}
		});
		System.out.println(priv + " " + (System.getSecurityManager() == null));

		URI uri = new URI("http://user@example.com:8080/a/b/../c/./d.html?q=1&r=%20#frag");
		System.out.println(uri.getScheme() + " " + uri.getHost() + " " + uri.getPort() + " " + uri.getPath() + " " + uri.getQuery() + " " + uri.getRawQuery() + " " + uri.getFragment() + " " + uri.normalize() + " " + uri.resolve("../x?y").toString()
				+ " " + new URI("mailto:a@b.c").isOpaque());
		URL u = new URL("http://example.com:81/path/file.txt?x=y#ref");
		System.out.println(u.getProtocol() + " " + u.getHost() + " " + u.getPort() + " " + u.getDefaultPort() + " " + u.getFile() + " " + u.getRef() + " " + new URL(u, "other.txt") + " " + URLEncoder.encode("a b&c=é", "UTF-8") + " " + URLDecoder.decode("a+b%26c", "UTF-8"));
		try {
			new URL("nosuch://x");
		} catch (MalformedURLException e) {
			System.out.println("MalformedURLException");
		}
		System.out.println(InetAddress.getByAddress(new byte[] { 127, 0, 0, 1 }).getHostAddress() + " " + InetAddress.getByName("10.1.2.3").getHostAddress());

		Logger log = Logger.getLogger("lib.misc");
		log.setUseParentHandlers(false);
		final StringBuilder logged = new StringBuilder();
		log.addHandler(new Handler() {
			public void publish(LogRecord rec) {
				logged.append(rec.getLevel()).append(':').append(rec.getMessage()).append(';');
			}

			public void flush() {
			}

			public void close() {
			}
		});
		log.setLevel(Level.FINE);
		log.info("info");
		log.fine("fine");
		log.finest("finest");
		log.log(Level.WARNING, "warn {0}", 1);
		System.out.println(logged + " " + log.getParent().getName().isEmpty() + " " + Level.parse("SEVERE").intValue());

		ReferenceQueue<Resource> rq = new ReferenceQueue<Resource>();
		Resource strong = new Resource("kept");
		WeakReference<Resource> wr = new WeakReference<Resource>(strong, rq);
		SoftReference<Resource> soft = new SoftReference<Resource>(new Resource("soft"));
		System.out.println(wr.get().name + " " + soft.get().name + " " + rq.poll() + " " + wr.isEnqueued());
		wr.clear();
		System.out.println(wr.get() + " " + strong.name);
		WeakHashMap<String, Integer> whm = new WeakHashMap<String, Integer>();
		String key = new String("k");
		whm.put(key, 1);
		System.out.println(whm.get("k") + " " + whm.size());
		IdentityHashMap<String, Integer> ihm = new IdentityHashMap<String, Integer>();
		ihm.put(new String("a"), 1);
		ihm.put(new String("a"), 2);
		System.out.println(ihm.size() + " " + ("a" == "a".intern()) + " " + (new String("b").intern() == "b"));

		Timer timer = new Timer(true);
		final Object fired = new Object();
		final boolean[] done = new boolean[1];
		timer.schedule(new TimerTask() {
			public void run() {
				synchronized (fired) {
					done[0] = true;
					fired.notifyAll();
				}
			}
		}, 5);
		synchronized (fired) {
			while (!done[0]) {
				fired.wait();
			}
		}
		timer.cancel();
		System.out.println("timer fired");
		Runtime rt = Runtime.getRuntime();
		System.out.println((rt.availableProcessors() > 0) + " " + (rt.maxMemory() > 0) + " " + (rt.totalMemory() >= rt.freeMemory()));
		System.out.println(Integer.valueOf(1000) == Integer.valueOf(1000) ? "same" : "different");
		System.out.println(Integer.valueOf(100) == Integer.valueOf(100) ? "cached" : "uncached");
		System.err.println("to stderr");
		throw new UnsupportedOperationException("uncaught at the end");
	}

	static String hex(byte[] b) {
		StringBuilder sb = new StringBuilder();
		for (byte x : b) {
			sb.append(Integer.toHexString((x & 0xff) | 0x100).substring(1));
		}
		return sb.toString();
	}
}
