// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package org.apache.harmony.kernel.vm;

import java.lang.reflect.Member;
import java.net.URL;

/**
 * The services the Harmony class library asks of the VM, and the kernel
 * classes' own. Stack depths count from the caller: depth 0 is the method
 * that called the VM method; frames of the VM's reflection are skipped.
 */
public final class VM {
    private VM() {
    }

    /** Returns the class of the method depth frames up the stack, or null. */
    public static native Class<?> getStackClass(int depth);

    static final ClassLoader getStackClassLoader(int depth) {
        Class<?> c = getStackClass(depth + 1);
        return c == null ? null : loaderOf(c);
    }

    /** Returns the first loader on the stack that is not the bootstrap loader, or null. */
    public static final ClassLoader getNonBootstrapClassLoader() {
        for (int i = 1;; i++) {
            Class<?> c = getStackClass(i);
            if (c == null) {
                return null;
            }
            ClassLoader cl = loaderOf(c);
            if (cl != null) {
                return cl;
            }
        }
    }

    /** Does nothing: loaders need no VM setup. */
    public static final void initializeClassLoader(ClassLoader loader, boolean bootLoader) {
    }

    /** Returns the canonical string equal to string, for String.intern. */
    public static native String intern(String string);

    /** Returns the loader of the class whose method called the caller, or null. */
    public static ClassLoader callerClassLoader() {
        Class<?> c = getStackClass(2);
        return c == null ? null : loaderOf(c);
    }

    /**
     * Returns the loader of the class whose method called the caller, or
     * null for the bootstrap loader, as callerClassLoader does; Harmony
     * uses it to find its message catalogs.
     */
    public static ClassLoader bootCallerClassLoader() {
        Class<?> c = getStackClass(2);
        return c == null ? null : loaderOf(c);
    }

    /** Writes str to the VM's standard error, for debugging. */
    public static native void dumpString(String str);

    public static void addShutdownHook(Thread hook) {
        Runtime.getRuntime().addShutdownHook(hook);
    }

    public static boolean removeShutdownHook(Thread hook) {
        return Runtime.getRuntime().removeShutdownHook(hook);
    }

    /** Does nothing: the VM keeps no open archives of its own. */
    public static void closeJars() {
    }

    /** Does nothing: File.deleteOnExit is done by the library's DeleteOnExit. */
    public static void deleteOnExit() {
    }

    public static String[] getVMArgs() {
        return new String[0];
    }

    public static int getKernelVersion() {
        return 0x01000100;
    }

    // The kernel classes' own.

    // loaderOf returns the defining loader of c, without a security check.
    private static native ClassLoader loaderOf(Class<?> c);

    /** Returns the bootstrap class name (binary name), or null. */
    public static native Class<?> findBootstrapClass(String name);

    /** Returns a jvm: URL of the bootstrap loader's resource name, or null. */
    public static native URL bootResource(String name);

    /** Returns the contents of a resource named by a jvm: URL's host and path. */
    public static native byte[] readResource(String host, String path);

    /** Returns the packages of the classes the bootstrap loader has loaded. */
    public static native String[] bootPackageNames();

    /** Returns the descriptor of a method, constructor or field. */
    public static native String descriptorOf(Member m);

    /**
     * Reports whether a method of caller (null: none) may use a member of
     * declaring with the modifiers, on target (null for a static member or
     * constructor), by the JVM's access rules.
     */
    public static native boolean canAccess(Class<?> caller, Class<?> declaring, int modifiers, Object target);
}
