// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class Class<T> implements java.io.Serializable {
	private static native void registerNatives();

	static {
		registerNatives();
	}

	private Class() {
	}

	public String toString() {
		return (isInterface() ? "interface " : (isPrimitive() ? "" : "class ")) + getName();
	}

	public native boolean isInstance(Object obj);

	public native boolean isAssignableFrom(Class<?> cls);

	public native boolean isInterface();

	public native boolean isArray();

	public native boolean isPrimitive();

	public String getName() {
		return getName0();
	}

	private native String getName0();

	public native Class<? super T> getSuperclass();

	public native Class<?> getComponentType();

	public native int getModifiers();

	public String getSimpleName() {
		if (isArray()) {
			return getComponentType().getSimpleName() + "[]";
		}
		String name = getName();
		int dot = name.lastIndexOf('.');
		int dollar = name.lastIndexOf('$');
		return name.substring(Math.max(dot, dollar) + 1);
	}

	public static Class<?> forName(String name) throws ClassNotFoundException {
		return forName0(name, true, ClassLoader.getCallerClassLoader());
	}

	public static Class<?> forName(String name, boolean initialize, ClassLoader loader) throws ClassNotFoundException {
		return forName0(name, initialize, loader);
	}

	private static native Class<?> forName0(String name, boolean initialize, ClassLoader loader) throws ClassNotFoundException;

	public ClassLoader getClassLoader() {
		return getClassLoader0();
	}

	native ClassLoader getClassLoader0();

	public boolean desiredAssertionStatus() {
		return desiredAssertionStatus0(this);
	}

	private static native boolean desiredAssertionStatus0(Class<?> clazz);

	public T cast(Object obj) {
		if (obj != null && !isInstance(obj)) {
			throw new ClassCastException("Cannot cast " + obj.getClass().getName() + " to " + getName());
		}
		return (T) obj;
	}

	static native Class<?> getPrimitiveClass(String name);
}
