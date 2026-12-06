// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run;

// Loaders defines classes with Java class loaders from the class files in
// Blobs (compiled by gentestdata from src/blob) and checks loading, delegation,
// definition errors, class circularity, loader constraints, the access
// checks of linking and handlers for missing exception classes, which
// need class files compiled against other versions of the classes they
// use.
public class Loaders {
	// A BlobLoader defines the classes it is given, each from the class file
	// of version v1 unless given as "v2:name". It hands the names in
	// delegated to another loader and asks its parent for the rest.
	static final class BlobLoader extends ClassLoader {
		private final String[] names;
		private final ClassLoader other;
		private final String[] delegated;

		BlobLoader(ClassLoader parent, String[] names, ClassLoader other, String[] delegated) {
			super(parent);
			this.names = names;
			this.other = other;
			this.delegated = delegated;
		}

		BlobLoader(ClassLoader parent, String... names) {
			this(parent, names, null, new String[0]);
		}

		private String version(String name) {
			for (String n : names) {
				if (n.equals(name)) {
					return "v1";
				}
				if (n.equals("v2:" + name)) {
					return "v2";
				}
			}
			return null;
		}

		protected synchronized Class<?> loadClass(String name, boolean resolve) throws ClassNotFoundException {
			for (String n : delegated) {
				if (n.equals(name)) {
					return other.loadClass(name);
				}
			}
			if (version(name) == null) {
				return super.loadClass(name, resolve);
			}
			Class<?> c = findLoadedClass(name);
			if (c == null) {
				c = findClass(name);
			}
			if (resolve) {
				resolveClass(c);
			}
			return c;
		}

		protected Class<?> findClass(String name) throws ClassNotFoundException {
			String v = version(name);
			if (v == null) {
				throw new ClassNotFoundException(name);
			}
			byte[] b = Blobs.get(v, name);
			return defineClass(name, b, 0, b.length);
		}

		Class<?> loaded(String name) {
			return findLoadedClass(name);
		}

		Class<?> define(String name, byte[] b, int off, int len) {
			return defineClass(name, b, off, len);
		}
	}

	static String[] list(String... s) {
		return s;
	}

	public static void main(String[] args) throws Exception {
		ClassLoader app = Loaders.class.getClassLoader();
		System.out.println("app loader: " + (app != null));
		System.out.println("system loader: " + (ClassLoader.getSystemClassLoader() == app));
		System.out.println("String loader: " + String.class.getClassLoader());

		define(app);
		delegate(app);
		defineErrors(app);
		circularity(app);
		constraints(app);
		access(app);
		catchTypes(app);
	}

	static void define(ClassLoader app) throws Exception {
		BlobLoader l1 = new BlobLoader(app, "blob.Greeter", "blob.Init");
		System.out.println("loaded before: " + l1.loaded("blob.Greeter"));
		Class<?> g1 = Class.forName("blob.Greeter", true, l1);
		System.out.println(g1.getName() + " defined by l1: " + (g1.getClassLoader() == l1));
		System.out.println("loaded after: " + (l1.loaded("blob.Greeter") == g1));
		System.out.println("loadClass again: " + (l1.loadClass("blob.Greeter") == g1));

		BlobLoader l2 = new BlobLoader(app, "blob.Greeter");
		Class<?> g2 = l2.loadClass("blob.Greeter");
		System.out.println("other loader: same " + (g1 == g2) + ", assignable " + g1.isAssignableFrom(g2) + ", name " + g2.getName());
		Class.forName("blob.Greeter", true, l2);

		Class.forName("blob.Init", false, l1);
		System.out.println("Init loaded, not initialized");
		Class.forName("blob.Init", true, l1);
		Class.forName("blob.Init", true, l1);
	}

	static void delegate(ClassLoader app) throws Exception {
		BlobLoader l = new BlobLoader(app, "blob.Greeter");
		System.out.println("parent: " + (l.getParent() == app));
		System.out.println("delegates app classes: " + (l.loadClass("run.Loaders") == Loaders.class));
		System.out.println("delegates boot classes: " + (l.loadClass("java.lang.String") == String.class));
		System.out.println("forName from app code: " + (Class.forName("run.Loaders") == Loaders.class));
		System.out.println("app loader loadClass: " + (app.loadClass("run.Loaders") == Loaders.class));
		notFound(new Find() {
			public void find() throws Exception {
				Class.forName("blob.Greeter");
			}
		});
		final BlobLoader l1 = l;
		notFound(new Find() {
			public void find() throws Exception {
				Class.forName("no.Such", true, l1);
			}
		});
		notFound(new Find() {
			public void find() throws Exception {
				l1.loadClass("blob.Missing");
			}
		});
		final BlobLoader orphan = new BlobLoader(null, "blob.Greeter");
		System.out.println("no parent: boot class " + (orphan.loadClass("java.lang.Object") == Object.class));
		notFound(new Find() {
			public void find() throws Exception {
				orphan.loadClass("run.Loaders");
			}
		});
	}

	interface Find {
		void find() throws Exception;
	}

	static void notFound(Find f) throws Exception {
		try {
			f.find();
			System.out.println("found");
		} catch (ClassNotFoundException e) {
			System.out.println(e);
		}
	}

	static void defineErrors(ClassLoader app) {
		byte[] greeter = Blobs.get("v1", "blob.Greeter");
		BlobLoader l = new BlobLoader(app, "blob.Greeter");
		System.out.println("defined: " + l.define(null, greeter, 0, greeter.length).getName());
		tryDefine("duplicate", l, "blob.Greeter", greeter, 0, greeter.length, false);
		BlobLoader fresh = new BlobLoader(app);
		tryDefine("wrong name", fresh, "blob.Other", greeter, 0, greeter.length, true);
		tryDefine("java package", fresh, "java.lang.Greeter", greeter, 0, greeter.length, true);
		tryDefine("slash", fresh, "blob/Greeter", greeter, 0, greeter.length, true);
		tryDefine("not a class file", fresh, "blob.Bad", new byte[] {1, 2, 3}, 0, 3, false);
		tryDefine("truncated", fresh, "blob.Greeter", greeter, 0, greeter.length - 1, false);
		tryDefine("bad range", fresh, "blob.Greeter", greeter, 10, greeter.length, false);
		tryDefine("negative length", fresh, "blob.Greeter", greeter, 0, -1, false);
		tryDefine("null bytes", fresh, "blob.Greeter", null, 0, 0, false);
		System.out.println("still definable: " + fresh.define("blob.Greeter", greeter, 0, greeter.length).getName());
	}

	static void tryDefine(String what, BlobLoader l, String name, byte[] b, int off, int len, boolean message) {
		try {
			l.define(name, b, off, len);
			System.out.println(what + ": defined");
		} catch (Throwable e) {
			System.out.println(what + ": " + (message ? e.toString() : e.getClass().getName()));
		}
	}

	static void circularity(ClassLoader app) throws Exception {
		// A (v1) extends B, and B (v2) extends A.
		BlobLoader l = new BlobLoader(app, "blob.A", "v2:blob.B");
		try {
			l.loadClass("blob.A");
			System.out.println("circularity: loaded");
		} catch (ClassCircularityError e) {
			System.out.println("circularity: " + e.getClass().getName());
		}
		BlobLoader ok = new BlobLoader(app, "blob.A", "blob.B");
		System.out.println("A's superclass: " + ok.loadClass("blob.A").getSuperclass().getName());
	}

	static void constraints(ClassLoader app) throws Exception {
		// lt defines D and T2. C, defined by lc with its own T1, passes a T1
		// to D.m, which takes lt's T2.
		BlobLoader lt = new BlobLoader(app, "blob.D", "v2:blob.T");
		BlobLoader same = new BlobLoader(app, list("blob.C"), lt, list("blob.D", "blob.T"));
		Class.forName("blob.C", true, same);
		lt.loadClass("blob.T");
		BlobLoader lc = new BlobLoader(app, list("blob.C", "blob.T"), lt, list("blob.D"));
		for (int i = 0; i < 2; i++) {
			try {
				Class.forName("blob.C", true, lc);
				System.out.println("constraint: initialized");
			} catch (LinkageError e) {
				System.out.println("constraint: " + (i == 0 ? e.getClass().getName() : e.toString()));
			}
		}
	}

	static void access(ClassLoader app) throws Exception {
		String[] uses = {"blob.UseF", "blob.UseS", "blob.UseM", "blob.UseN", "blob.UsePkg", "blob.UseGone", "blob.other.UseP", "blob.other.UseHidden"};
		String[] v1 = new String[uses.length + 2];
		String[] v2 = new String[uses.length + 2];
		for (int i = 0; i < uses.length; i++) {
			v1[i] = uses[i];
			v2[i] = uses[i];
		}
		v1[uses.length] = "blob.Target";
		v1[uses.length + 1] = "blob.Hidden";
		v2[uses.length] = "v2:blob.Target";
		v2[uses.length + 1] = "v2:blob.Hidden";
		BlobLoader l1 = new BlobLoader(app, v1);
		BlobLoader l2 = new BlobLoader(app, v2);
		for (String use : uses) {
			Class.forName(use, true, l1);
		}
		for (String use : uses) {
			try {
				Class.forName(use, true, l2);
			} catch (LinkageError e) {
				System.out.println(use + ": " + e.getClass().getName());
			}
		}
		// The same package name in two loaders is two runtime packages.
		BlobLoader target = new BlobLoader(app, "blob.Target");
		BlobLoader user = new BlobLoader(app, list("blob.UsePkg"), target, list("blob.Target"));
		try {
			Class.forName("blob.UsePkg", true, user);
		} catch (LinkageError e) {
			System.out.println("other runtime package: " + e.getClass().getName());
		}
	}

	static void catchTypes(ClassLoader app) {
		// Each class has a handler for Oops, which is missing from the
		// first loader and not Throwable in the second.
		String[] uses = {"blob.CatchNothing", "blob.CatchOther"};
		BlobLoader[] loaders = {new BlobLoader(app, uses), new BlobLoader(app, "blob.CatchNothing", "blob.CatchOther", "v2:blob.Oops")};
		for (BlobLoader l : loaders) {
			for (String use : uses) {
				try {
					Class.forName(use, true, l);
					System.out.println(use + ": initialized");
				} catch (Throwable e) {
					// HotSpot's VerifyError messages include a dump of the method.
					System.out.println(use + ": " + (e instanceof VerifyError ? e.getClass().getName() : e + ", cause " + e.getCause()));
				}
			}
		}
		// A handler for a class the code cannot access fails only when an
		// exception reaches it.
		String[] hidden = {"blob.other.CatchHiddenNothing", "blob.other.CatchHiddenOther", "blob.other.CatchHiddenSame"};
		BlobLoader l = new BlobLoader(app, hidden[0], hidden[1], hidden[2], "v2:blob.HiddenOops");
		for (String use : hidden) {
			try {
				Class.forName(use, true, l);
				System.out.println(use + ": initialized");
			} catch (Throwable e) {
				System.out.println(use + ": " + e.getClass().getName() + ", cause " + e.getCause());
			}
		}
	}
}
