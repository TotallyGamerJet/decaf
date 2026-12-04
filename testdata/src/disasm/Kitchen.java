// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package disasm;

import java.io.Serializable;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;

// Kitchen uses as many kinds of instruction, constant and attribute as
// javac emits, for comparing the disassembler with javap.
@Kitchen.Tag(name = "kitchen", values = {1, 2}, kind = Kitchen.Kind.B, type = String.class)
public abstract class Kitchen<T extends Comparable<T>> implements Serializable, Runnable {
    @Retention(RetentionPolicy.RUNTIME)
    public @interface Tag {
        String name() default "x";
        int[] values() default {};
        Kind kind() default Kind.A;
        Class<?> type() default Object.class;
        Deprecated nested() default @Deprecated;
    }

    public enum Kind { A, B, C }

    private static final long serialVersionUID = 42L;
    public static final int I = 123456;
    public static final long L = 1234567890123L;
    public static final float F = 1.5f;
    public static final double D = 2.25;
    public static final String S = "café \u0000 😀";
    protected volatile int counter;
    transient T value;
    static int[][] grid = new int[3][4];
    char c = 'x';
    short sh = -300;
    byte by = -5;
    boolean flag;

    public abstract void run();

    @Deprecated
    protected native int nativeMethod(long a, double b);

    public synchronized int arithmetic(int a, long b, float c, double d) {
        int i = a + 1 - 2 * 3 / 4 % 5;
        i <<= 2; i >>= 1; i >>>= 3; i &= 0xff; i |= 0x100; i ^= 7;
        long l = b * 1000000L / 3 + i - (b % 7);
        l <<= i; l >>= 2; l >>>= 1; l = l & 0xffL | 0x10L ^ ~l;
        float f = c * 2.5f / 0.5f - 1f + -c % 3f;
        double x = d * 1e300 / 2.0 - 0.0 + -d % 1.5;
        i += (int) l + (int) f + (int) x;
        l += (long) f + (long) x + (long) i;
        f += (float) l + (float) x + (float) i;
        x += (double) l + (double) f + (double) i;
        byte bb = (byte) i; char cc = (char) i; short ss = (short) i;
        return i + bb + cc + ss + (l > 0 ? 1 : 0) + (f < 1 ? 1 : 0) + (x >= 2 ? 1 : 0) + (f > x ? 3 : 4);
    }

    public int switches(int k, String s) {
        int r = 0;
        switch (k) {
        case 1: r = 10; break;
        case 2: r = 20; break;
        case 3: r = 30; break;
        case 4: r = 40; break;
        default: r = -1;
        }
        switch (k) {
        case -1000: r += 1; break;
        case 0: r += 2; break;
        case 1000000: r += 3; break;
        }
        for (int i = 0; i < k; i++) {
            if (i == 3) continue;
            if (s == null || s.length() < i) break;
            r += i;
        }
        while (r > 100) { r -= 7; }
        do { r++; } while (r < 0);
        return r;
    }

    public Object objects(Object o) throws Exception {
        if (o instanceof String) {
            return ((String) o).trim();
        }
        Object[] arr = new Object[2];
        arr[0] = o;
        String[][] sa = new String[2][3];
        long[] la = new long[4];
        la[1] = la[0] + 1;
        double[] da = {1.0, 2.0};
        float[] fa = {1f};
        char[] ca = {'a'};
        short[] sha = {1};
        byte[] ba = {1};
        boolean[] za = {true};
        int[][][] multi = new int[2][3][];
        synchronized (this) {
            counter++;
        }
        try {
            arr[1] = sa[1][2];
        } catch (ArrayIndexOutOfBoundsException e) {
            throw new IllegalStateException(e);
        } catch (RuntimeException e) {
            return e;
        } finally {
            counter--;
        }
        Class<?> k = String[].class;
        Class<?> p = int.class;
        return arr.length + la.length + da.length + fa.length + ca.length + sha.length + ba.length + (za[0] ? 1 : 0) + multi.length + k.getName() + p;
    }

    public static String strings(String a, int b) {
        String s = a + b + 'c' + 1.5 + 2L + true + null;
        return s + S + I + L + F + D;
    }

    public void wide() {
        long a0=0,a1=0,a2=0,a3=0,a4=0,a5=0,a6=0,a7=0,a8=0,a9=0,b0=0,b1=0,b2=0,b3=0,b4=0,b5=0,b6=0,b7=0,b8=0,b9=0;
        long c0=0,c1=0,c2=0,c3=0,c4=0,c5=0,c6=0,c7=0,c8=0,c9=0,d0=0,d1=0,d2=0,d3=0,d4=0,d5=0,d6=0,d7=0,d8=0,d9=0;
        long e0=0,e1=0,e2=0,e3=0,e4=0,e5=0,e6=0,e7=0,e8=0,e9=0,f0=0,f1=0,f2=0,f3=0,f4=0,f5=0,f6=0,f7=0,f8=0,f9=0;
        long g0=0,g1=0,g2=0,g3=0,g4=0,g5=0,g6=0,g7=0,g8=0,g9=0,h0=0,h1=0,h2=0,h3=0,h4=0,h5=0,h6=0,h7=0,h8=0,h9=0;
        long i0=0,i1=0,i2=0,i3=0,i4=0,i5=0,i6=0,i7=0,i8=0,i9=0,j0=0,j1=0,j2=0,j3=0,j4=0,j5=0,j6=0,j7=0,j8=0,j9=0;
        long k0=0,k1=0,k2=0,k3=0,k4=0,k5=0,k6=0,k7=0,k8=0,k9=0,l0=0,l1=0,l2=0,l3=0,l4=0,l5=0,l6=0,l7=0,l8=0,l9=0;
        long m0=0,m1=0,m2=0,m3=0,m4=0,m5=0,m6=0,m7=0,m8=0,m9=0;
        int big = 1;
        big += 1000;
        double dd = big;
        Object oo = this;
        float ff = big;
        counter = big + (int) dd + (int) ff + (oo == null ? 0 : 1) + (int) (a0 + m9);
    }

    class Inner {
        int get() { return counter; }
    }

    static class Nested implements Comparable<Nested> {
        public int compareTo(Nested o) { return 0; }
    }

    Runnable anonymous() {
        return new Runnable() {
            public void run() { counter = 1; }
        };
    }

    void interfaces(Runnable r, Comparable<String> c) {
        r.run();
        c.compareTo("x");
        Kitchen.Kind k = Kind.valueOf("A");
        Object o = k.ordinal() == 0 ? new Inner() : new Nested();
        new Nested().compareTo(null);
    }

    static {
        grid[1][2] = 3;
    }
}
