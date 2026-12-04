// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package disasm;

import java.util.List;

// Misc covers declarations and constants that Kitchen does not.
public strictfp class Misc implements Multi {
    interface A {}
    interface B {}
    public interface Both extends A, B {}

    static final float NAN = 0f / 0f;
    static final double MIN = Double.MIN_VALUE;

    public static <T extends Number & Comparable<? super T>> T max(List<? extends T> list, T... more)
            throws IllegalArgumentException, java.io.IOException {
        return more[0];
    }

    static String escapes() {
        return "tab\t nl\n cr\r quote\" back\\ apos' \u0001 \u007f";
    }

    static double constants(float f, double d) {
        f += Float.MIN_VALUE + Float.MAX_VALUE + 1e-3f + 1e7f + 9999999f + 0.001f + 123.456f + NAN;
        d += Double.MAX_VALUE + MIN + 1e-3 + 1e7 + 9999999.0 + 1.0E-300 - 2.5e-5 + Double.POSITIVE_INFINITY;
        long l = Long.MIN_VALUE + Long.MAX_VALUE + Integer.MIN_VALUE;
        int i = 65536 + -32769 + 32767 + -129;
        return f + d + l + i;
    }

    final void varargs(String fmt, Object... args) {}

    public void run() {}

    private transient volatile List<String>[] arr;
}

interface Multi extends Runnable, Cloneable, java.io.Serializable {}
