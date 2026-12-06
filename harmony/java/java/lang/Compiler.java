// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

/**
 * Controls a just-in-time compiler. The VM is an interpreter and has none,
 * so every request does nothing and reports failure, as the API allows.
 */
public final class Compiler {
    private Compiler() {
    }

    public static Object command(Object cmd) {
        if (cmd == null) {
            throw new NullPointerException();
        }
        return null;
    }

    public static boolean compileClass(Class<?> classToCompile) {
        if (classToCompile == null) {
            throw new NullPointerException();
        }
        return false;
    }

    public static boolean compileClasses(String nameRoot) {
        if (nameRoot == null) {
            throw new NullPointerException();
        }
        return false;
    }

    public static void disable() {
    }

    public static void enable() {
    }
}
