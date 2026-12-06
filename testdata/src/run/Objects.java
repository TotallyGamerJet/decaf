// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package run;

// Objects exercises objects, arrays, strings and method dispatch.
public class Objects {
	interface Shape {
		double area();

		String name();
	}

	interface Named {
		String name();
	}

	static abstract class Base implements Shape, Named {
		static int created;
		protected int id;

		Base() {
			id = ++created;
		}

		public String name() {
			return getClass().getName() + "#" + id;
		}

		public String describe() {
			return name() + " area=" + (long) area() + " " + kind();
		}

		String kind() {
			return "base";
		}

		private String secret() {
			return "base-secret";
		}

		String callSecret() {
			return secret();
		}
	}

	static class Rect extends Base {
		final int w, h;

		Rect(int w, int h) {
			this.w = w;
			this.h = h;
		}

		public double area() {
			return w * h;
		}

		String kind() {
			return "rect";
		}

		private String secret() {
			return "rect-secret";
		}
	}

	static class Square extends Rect {
		Square(int s) {
			super(s, s);
		}

		String kind() {
			return "square/" + super.kind();
		}
	}

	static class Point implements Cloneable {
		int x, y;
		long z;
		double w;
		Point next;

		Point(int x, int y) {
			this.x = x;
			this.y = y;
		}

		public Point clone() {
			try {
				return (Point) super.clone();
			} catch (CloneNotSupportedException e) {
				throw new InternalError(e.toString());
			}
		}

		public boolean equals(Object o) {
			if (!(o instanceof Point)) {
				return false;
			}
			Point p = (Point) o;
			return p.x == x && p.y == y;
		}

		public int hashCode() {
			return x * 31 + y;
		}

		public String toString() {
			return "(" + x + "," + y + ")";
		}
	}

	static class Counter {
		private int n;

		Runnable incrementer() {
			return new Runnable() {
				public void run() {
					n++;
				}
			};
		}
	}

	static int staticCounter;
	static final String CONST = "constant";
	static long staticLong = 1234567890123L;
	static Object staticRef;

	public static void main(String[] args) {
		Shape[] shapes = {new Rect(2, 3), new Square(4), new Rect(5, 1)};
		for (int i = 0; i < shapes.length; i++) {
			Shape s = shapes[i];
			System.out.println(((Base) s).describe() + " " + s.name() + " " + ((Named) s).name() + " " + ((Base) s).callSecret());
			System.out.println((s instanceof Rect) + " " + (s instanceof Square) + " " + (s instanceof Named)
					+ " " + (s instanceof Cloneable));
		}
		System.out.println("created " + Base.created);

		Point p = new Point(1, 2);
		p.next = new Point(3, 4);
		p.z = -5;
		p.w = 0.5;
		Point q = p.clone();
		System.out.println(q + " " + q.next + " " + (q.next == p.next) + " " + (q == p) + " " + q.equals(p) + " " + q.z + " " + q.w);
		q.x = 9;
		System.out.println(p + " " + q + " " + q.equals(p) + " " + p.hashCode());

		Counter c = new Counter();
		Runnable r = c.incrementer();
		for (int i = 0; i < 5; i++) {
			r.run();
		}
		System.out.println("counter " + c.n);

		staticCounter += 3;
		staticLong++;
		staticRef = "ref";
		System.out.println(staticCounter + " " + staticLong + " " + staticRef + " " + CONST);

		// Arrays of every type.
		boolean[] zs = new boolean[3];
		byte[] bs = new byte[3];
		char[] cs = new char[3];
		short[] ss = new short[3];
		int[] is = new int[3];
		long[] ls = new long[3];
		float[] fs = new float[3];
		double[] ds = new double[3];
		String[] strs = new String[3];
		zs[1] = true;
		bs[1] = (byte) 200;
		cs[1] = 'x';
		ss[1] = (short) 70000;
		is[1] = -9;
		ls[1] = 1L << 40;
		fs[1] = 1.5f;
		ds[1] = 2.5;
		strs[1] = "s";
		System.out.println(zs[0] + " " + zs[1] + " " + bs[1] + " " + cs[1] + " " + ss[1] + " " + is[1] + " " + ls[1] + " "
				+ fs[1] + " " + ds[1] + " " + strs[0] + " " + strs[1]);
		System.out.println(zs.length + bs.length + cs.length + ss.length + is.length + ls.length + fs.length + ds.length);

		int[][] grid = new int[3][4];
		for (int i = 0; i < 3; i++) {
			for (int j = 0; j < 4; j++) {
				grid[i][j] = i * j;
			}
		}
		System.out.println(grid.length + " " + grid[2].length + " " + grid[2][3]);
		long[][][] cube = new long[2][3][];
		System.out.println(cube[1].length + " " + (cube[1][2] == null));
		int[][] ragged = {{1}, {1, 2}, {}};
		System.out.println(ragged[1][1] + ragged[0][0] + " " + ragged[2].length);
		int[] copy = (int[]) is.clone();
		copy[1] = 5;
		System.out.println(is[1] + " " + copy[1]);
		System.arraycopy(new int[] {7, 8, 9}, 1, copy, 0, 2);
		System.out.println(copy[0] + " " + copy[1] + " " + copy[2]);
		char[] overlap = {'a', 'b', 'c', 'd', 'e'};
		System.arraycopy(overlap, 0, overlap, 1, 4);
		System.out.println(new String(overlap));

		Object[] objs = new Integer[2];
		try {
			objs[0] = "not an integer";
		} catch (ArrayStoreException e) {
			System.out.println("ArrayStoreException " + e.getMessage());
		}
		Object o = shapes;
		System.out.println((o instanceof Object[]) + " " + (o instanceof Shape[]) + " " + (o instanceof Rect[])
				+ " " + (o instanceof Cloneable) + " " + (o instanceof java.io.Serializable));
		Object ia = grid;
		System.out.println((ia instanceof Object[]) + " " + (ia instanceof int[][]) + " " + (ia instanceof int[]));
		System.out.println(shapes.getClass().getName() + " " + grid.getClass().getName() + " " + bs.getClass().getName()
				+ " " + shapes.getClass().getComponentType().getName() + " " + int.class.getName() + " " + Objects.class.getName());
		System.out.println(Square.class.getSuperclass().getName() + " " + Shape.class.isInterface()
				+ " " + Rect.class.isAssignableFrom(Square.class) + " " + Shape.class.isInstance(shapes[0]));

		// Strings.
		String s = "Hello";
		String t = s + ", " + "World" + '!' + 42 + 7L + true + null;
		System.out.println(t + " " + t.length() + " " + t.charAt(4) + " " + t.indexOf("World") + " " + t.substring(7, 12));
		System.out.println("abc".compareTo("abd") + " " + "b".compareTo("abc") + " " + "abc".equals("ab" + "c")
				+ " " + "abc".hashCode() + " " + "".hashCode());
		String built = new StringBuilder("ab").append("cd").reverse().toString();
		System.out.println(built + " " + (built == "dcba") + " " + (built.intern() == "dcba") + " " + ("dc" + "ba" == "dcba"));
		System.out.println(Integer.parseInt("-123") + Integer.parseInt("7f", 16) + " " + Long.parseLong("9223372036854775807")
				+ " " + Integer.toHexString(-1) + " " + Integer.toBinaryString(10) + " " + Long.toString(-255, 16));
		try {
			Integer.parseInt("12x");
		} catch (NumberFormatException e) {
			System.out.println(e.getMessage());
		}
		Integer i1 = 127, i2 = 127, i3 = 1000;
		System.out.println((i1 == i2) + " " + i3.equals(1000) + " " + (i1 + i3));
		StringBuilder sb = new StringBuilder();
		for (char ch = 'a'; ch <= 'z'; ch++) {
			sb.append(ch);
		}
		System.out.println(sb + " " + sb.length());
	}
}
