// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package bench;

import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Workloads for the Go benchmarks in bench_test.go. Each takes a repeat
 * count and returns a checksum of its results.
 */
public class Bench {
    // Interpreter loop: int and long arithmetic, locals and branches.
    public static int loop(int n) {
        int a = 1, b = 0;
        long c = 7;
        for (int i = 0; i < n; i++) {
            a = a * 31 + i;
            b ^= a >>> 3;
            c += a & 0xff;
            if ((i & 7) == 0) {
                b++;
            }
        }
        return a + b + (int) c;
    }

    static int add(int x, int y) {
        return x + y;
    }

    // Static calls.
    public static int calls(int n) {
        int s = 0;
        for (int i = 0; i < n; i++) {
            s = add(s, i);
        }
        return s;
    }

    abstract static class Shape {
        abstract int area();
    }

    static final class Square extends Shape {
        final int side;

        Square(int side) {
            this.side = side;
        }

        int area() {
            return side * side;
        }
    }

    static final class Rect extends Shape {
        final int w, h;

        Rect(int w, int h) {
            this.w = w;
            this.h = h;
        }

        int area() {
            return w * h;
        }
    }

    // Virtual calls at a call site that sees two classes.
    public static int virtual(int n) {
        Shape[] shapes = {new Square(3), new Rect(2, 5)};
        int s = 0;
        for (int i = 0; i < n; i++) {
            s += shapes[i & 1].area();
        }
        return s;
    }

    interface Counter {
        int next();
    }

    static final class Up implements Counter {
        int v;

        public int next() {
            return ++v;
        }
    }

    // Interface calls and field updates.
    public static int iface(int n) {
        Counter c = new Up();
        int s = 0;
        for (int i = 0; i < n; i++) {
            s += c.next();
        }
        return s;
    }

    static final class Point {
        int x, y;
        Point next;

        Point(int x, int y, Point next) {
            this.x = x;
            this.y = y;
            this.next = next;
        }
    }

    // Small objects: allocation, constructors and field reads.
    public static int alloc(int n) {
        Point p = null;
        int s = 0;
        for (int i = 0; i < n; i++) {
            p = new Point(i, s, (i & 63) == 0 ? null : p);
            s += p.x - p.y + (p.next == null ? 1 : 0);
        }
        return s;
    }

    // Arrays: a sieve of Eratosthenes, repeated.
    public static int sieve(int n) {
        int count = 0;
        boolean[] composite = new boolean[8192];
        for (int r = 0; r < n; r++) {
            java.util.Arrays.fill(composite, false);
            count = 0;
            for (int i = 2; i < composite.length; i++) {
                if (!composite[i]) {
                    count++;
                    for (int j = i * 2; j < composite.length; j += i) {
                        composite[j] = true;
                    }
                }
            }
        }
        return count;
    }

    // Strings: StringBuilder, Integer.toString and String.hashCode.
    public static int strings(int n) {
        int h = 0;
        for (int i = 0; i < n; i++) {
            StringBuilder sb = new StringBuilder();
            sb.append("item-").append(i).append(':').append(i * 7L);
            String s = sb.toString();
            h = h * 31 + s.hashCode() + s.length();
        }
        return h;
    }

    // Collections: boxed HashMap puts and gets, an ArrayList sort.
    public static int collections(int n) {
        int s = 0;
        for (int r = 0; r < n; r++) {
            Map<Integer, Integer> m = new HashMap<Integer, Integer>();
            List<Integer> l = new ArrayList<Integer>();
            for (int i = 0; i < 100; i++) {
                int k = (i * 37) % 101;
                m.put(k, i);
                l.add(k);
            }
            Collections.sort(l);
            for (Integer k : l) {
                s += m.get(k);
            }
        }
        return s;
    }

    static final Pattern WORD = Pattern.compile("([a-z]+)@([a-z]+)\\.(com|org)");
    static final String TEXT = "mail alice@example.com or bob@test.org, not carol@nowhere.net; dave@mail.com";

    // Regular expressions.
    public static int regex(int n) {
        int s = 0;
        for (int i = 0; i < n; i++) {
            Matcher m = WORD.matcher(TEXT);
            while (m.find()) {
                s += m.group(1).length() + m.start(2);
            }
        }
        return s;
    }

    // Exceptions thrown and caught one frame up.
    static int thrower(int i) {
        if ((i & 1) == 0) {
            throw new IllegalStateException();
        }
        return i;
    }

    public static int exceptions(int n) {
        int s = 0;
        for (int i = 0; i < n; i++) {
            try {
                s += thrower(i);
            } catch (IllegalStateException e) {
                s--;
            }
        }
        return s;
    }

    static int count;

    static synchronized void bump() {
        count++;
    }

    // Uncontended locking: synchronized methods and blocks.
    public static int sync(int n) {
        Object lock = new Object();
        int s = 0;
        for (int i = 0; i < n; i++) {
            bump();
            synchronized (lock) {
                s++;
            }
        }
        return s + count;
    }

    public static void main(String[] args) {
        System.out.println("bench " + loop(10) + " " + strings(3));
    }
}
