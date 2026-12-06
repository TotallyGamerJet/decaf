// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

import java.util.Random;

// Gen prints the results of JDK 8's StrictMath (fdlibm 5.3) for special
// and random arguments, one "name x y result" line each, as hex bits.
public class Gen {
    static final double[] SPECIAL = {
        0.0, -0.0, 1.0, -1.0, 0.5, -0.5, 2.0, -2.0, 3.0, -3.0, 0.1, 1e-300, -1e-300,
        Double.MIN_VALUE, -Double.MIN_VALUE, Double.MIN_NORMAL, Double.MAX_VALUE, -Double.MAX_VALUE,
        Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.NaN,
        Math.PI, -Math.PI, Math.PI / 2, Math.PI / 4, 3 * Math.PI / 4, Math.E,
        709.78, 709.79, -745.1, -745.2, 710.4, 22.0, 1e22, 1e300, 0.41422, -0.2929,
        1.0000001, 0.9999999, 1e-20, 1e10, 1e15, 1e100, 2.4375, 1.1875, 0.4375,
    };
    static Random rnd = new Random(20261204L);

    static double random() {
        switch (rnd.nextInt(4)) {
        case 0: return Double.longBitsToDouble(rnd.nextLong());
        case 1: return (rnd.nextDouble() - 0.5) * 20;
        case 2: return (rnd.nextDouble() - 0.5) * Math.pow(2, rnd.nextInt(120) - 60);
        default: return rnd.nextDouble() * 1000 - 500;
        }
    }

    interface F1 { double f(double x); }
    interface F2 { double f(double x, double y); }

    static String hex(double d) { return Long.toHexString(Double.doubleToRawLongBits(d)); }

    static void one(String name, F1 f) {
        for (double x : SPECIAL) System.out.println(name + " " + hex(x) + " 0 " + hex(f.f(x)));
        for (int i = 0; i < 300; i++) {
            double x = random();
            System.out.println(name + " " + hex(x) + " 0 " + hex(f.f(x)));
        }
    }

    static void two(String name, F2 f) {
        for (double x : SPECIAL)
            for (double y : SPECIAL)
                System.out.println(name + " " + hex(x) + " " + hex(y) + " " + hex(f.f(x, y)));
        for (int i = 0; i < 300; i++) {
            double x = random(), y = random();
            if (name.equals("pow") && i % 2 == 0) {
                x = Math.abs(x) % 1000;
                y = (rnd.nextDouble() - 0.5) * 200;
            }
            System.out.println(name + " " + hex(x) + " " + hex(y) + " " + hex(f.f(x, y)));
        }
    }

    public static void main(String[] args) {
        one("sin", StrictMath::sin);
        one("cos", StrictMath::cos);
        one("tan", StrictMath::tan);
        one("asin", StrictMath::asin);
        one("acos", StrictMath::acos);
        one("atan", StrictMath::atan);
        one("exp", StrictMath::exp);
        one("log", StrictMath::log);
        one("log10", StrictMath::log10);
        one("log1p", StrictMath::log1p);
        one("expm1", StrictMath::expm1);
        one("sinh", StrictMath::sinh);
        one("cosh", StrictMath::cosh);
        one("tanh", StrictMath::tanh);
        one("cbrt", StrictMath::cbrt);
        one("sqrt", StrictMath::sqrt);
        one("ceil", StrictMath::ceil);
        one("floor", StrictMath::floor);
        one("rint", StrictMath::rint);
        two("atan2", StrictMath::atan2);
        two("hypot", StrictMath::hypot);
        two("pow", StrictMath::pow);
        two("IEEEremainder", StrictMath::IEEEremainder);
    }
}
