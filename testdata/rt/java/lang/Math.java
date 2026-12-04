// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

public final class Math {
	public static final double E = 2.7182818284590452354;
	public static final double PI = 3.14159265358979323846;

	private Math() {
	}

	public static double sqrt(double a) {
		return StrictMath.sqrt(a);
	}

	public static int abs(int a) {
		return (a < 0) ? -a : a;
	}

	public static long abs(long a) {
		return (a < 0) ? -a : a;
	}

	public static float abs(float a) {
		return (a <= 0.0F) ? 0.0F - a : a;
	}

	public static double abs(double a) {
		return (a <= 0.0D) ? 0.0D - a : a;
	}

	public static int max(int a, int b) {
		return (a >= b) ? a : b;
	}

	public static long max(long a, long b) {
		return (a >= b) ? a : b;
	}

	public static int min(int a, int b) {
		return (a <= b) ? a : b;
	}

	public static long min(long a, long b) {
		return (a <= b) ? a : b;
	}
}
