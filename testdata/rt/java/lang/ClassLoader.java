// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

import java.security.ProtectionDomain;

public abstract class ClassLoader {
	private static native void registerNatives();

	static {
		registerNatives();
	}

	private final ClassLoader parent;

	protected ClassLoader(ClassLoader parent) {
		this.parent = parent;
	}

	protected ClassLoader() {
		this(getSystemClassLoader());
	}

	public Class<?> loadClass(String name) throws ClassNotFoundException {
		return loadClass(name, false);
	}

	protected synchronized Class<?> loadClass(String name, boolean resolve) throws ClassNotFoundException {
		Class<?> c = findLoadedClass(name);
		if (c == null) {
			try {
				if (parent != null) {
					c = parent.loadClass(name, false);
				} else {
					c = findBootstrapClassOrNull(name);
				}
			} catch (ClassNotFoundException e) {
				// Not found by the parent: look here.
			}
			if (c == null) {
				c = findClass(name);
			}
		}
		if (resolve) {
			resolveClass(c);
		}
		return c;
	}

	protected Class<?> findClass(String name) throws ClassNotFoundException {
		throw new ClassNotFoundException(name);
	}

	protected final Class<?> defineClass(String name, byte[] b, int off, int len) throws ClassFormatError {
		return defineClass(name, b, off, len, null);
	}

	protected final Class<?> defineClass(String name, byte[] b, int off, int len, ProtectionDomain pd) throws ClassFormatError {
		checkDefine(name);
		return defineClass1(name, b, off, len, pd, null);
	}

	private static void checkDefine(String name) {
		if (name == null) {
			return;
		}
		if (name.indexOf('/') >= 0 || name.startsWith("[")) {
			throw new NoClassDefFoundError("IllegalName: " + name);
		}
		if (name.startsWith("java.")) {
			throw new SecurityException("Prohibited package name: " + name.substring(0, name.lastIndexOf('.')));
		}
	}

	protected final void resolveClass(Class<?> c) {
		resolveClass0(c);
	}

	protected final Class<?> findSystemClass(String name) throws ClassNotFoundException {
		return getSystemClassLoader().loadClass(name);
	}

	protected final Class<?> findLoadedClass(String name) {
		if (name == null || name.indexOf('/') >= 0) {
			return null;
		}
		return findLoadedClass0(name);
	}

	private Class<?> findBootstrapClassOrNull(String name) {
		if (name == null || name.indexOf('/') >= 0) {
			return null;
		}
		return findBootstrapClass(name);
	}

	public final ClassLoader getParent() {
		return parent;
	}

	public static ClassLoader getSystemClassLoader() {
		return getSystemClassLoader0();
	}

	// getCallerClassLoader returns the loader of the class whose method
	// called the method that called this one.
	static ClassLoader getCallerClassLoader() {
		// 0 is getCallerClass, 1 this method, 2 its caller, 3 the caller's.
		Class<?> caller = sun.reflect.Reflection.getCallerClass(3);
		if (caller == null) {
			return null;
		}
		return caller.getClassLoader0();
	}

	private native Class<?> defineClass1(String name, byte[] b, int off, int len, ProtectionDomain pd, String source);

	private native void resolveClass0(Class<?> c);

	private native Class<?> findBootstrapClass(String name);

	private native Class<?> findLoadedClass0(String name);

	private static native ClassLoader getSystemClassLoader0();
}
