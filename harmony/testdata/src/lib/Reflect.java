// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package lib;

import java.lang.annotation.*;
import java.lang.reflect.*;
import java.util.*;

// Reflect exercises reflection, annotations, proxies and enums.
public class Reflect {
	@Retention(RetentionPolicy.RUNTIME)
	@Target({ ElementType.TYPE, ElementType.METHOD, ElementType.FIELD, ElementType.PARAMETER })
	@interface Info {
		String value() default "none";
		int[] numbers() default { 1, 2 };
		ElementType kind() default ElementType.TYPE;
		Class<?> type() default Object.class;
	}

	@Retention(RetentionPolicy.CLASS)
	@interface Invisible {
	}

	interface Shape {
		double area();
		String name();
	}

	@Info(value = "a circle", numbers = { 3 }, kind = ElementType.FIELD, type = String.class)
	static class Circle implements Shape, Comparable<Circle> {
		@Info("radius field") protected double radius;
		private static int count;
		public final String label = "c";

		public Circle() {
			this(1);
		}

		public Circle(double radius) {
			this.radius = radius;
			count++;
		}

		@Info
		@Invisible
		public double area() {
			return Math.PI * radius * radius;
		}

		public String name() {
			return "circle";
		}

		private String secret(int n, @Info("param") String s) {
			return s + n;
		}

		public int compareTo(Circle o) {
			return Double.compare(radius, o.radius);
		}

		public static int count() {
			return count;
		}

		void fail() throws java.io.IOException {
			throw new java.io.IOException("from fail");
		}
	}

	enum Planet {
		MERCURY(3.303e+23), EARTH(5.976e+24) {
			public String toString() {
				return "home";
			}
		};

		final double mass;

		Planet(double mass) {
			this.mass = mass;
		}
	}

	static <T extends Comparable<T>> List<T> generic(Map<String, ? super T> m, T... values) {
		return null;
	}

	public static void main(String[] args) throws Exception {
		Class<?> c = Class.forName("lib.Reflect$Circle");
		System.out.println(c.getName() + " " + c.getSimpleName() + " " + c.getSuperclass().getName() + " " + Modifier.toString(c.getModifiers()) + " " + c.isMemberClass() + " " + c.getEnclosingClass().getSimpleName()
				+ " " + c.getDeclaringClass().getName() + " " + c.getPackage().getName() + " " + Shape.class.isAssignableFrom(c) + " " + c.isInterface() + " " + Shape.class.isInterface());
		List<String> names = new ArrayList<String>();
		for (Class<?> i : c.getInterfaces()) {
			names.add(i.getName());
		}
		System.out.println(names);
		names.clear();
		for (Method m : c.getDeclaredMethods()) {
			if (!m.isSynthetic()) {
				names.add(Modifier.toString(m.getModifiers()) + " " + m.getReturnType().getSimpleName() + " " + m.getName() + Arrays.toString(m.getParameterTypes()) + Arrays.toString(m.getExceptionTypes()));
			}
		}
		Collections.sort(names);
		System.out.println(names);
		names.clear();
		for (Field fl : c.getDeclaredFields()) {
			names.add(Modifier.toString(fl.getModifiers()) + " " + fl.getType().getName() + " " + fl.getName());
		}
		Collections.sort(names);
		System.out.println(names);
		names.clear();
		for (Constructor<?> k : c.getConstructors()) {
			names.add(k.getName() + Arrays.toString(k.getParameterTypes()));
		}
		Collections.sort(names);
		System.out.println(names + " " + c.getMethods().length + " " + c.getFields().length);

		Object o = c.getConstructor(double.class).newInstance(2.0);
		Method area = c.getMethod("area");
		System.out.println(area.invoke(o) + " " + c.getMethod("count").invoke(null) + " " + c.newInstance().getClass().getSimpleName() + " " + c.getMethod("count").invoke(null));
		Method secret = c.getDeclaredMethod("secret", int.class, String.class);
		try {
			secret.invoke(o, 1, "x");
		} catch (IllegalAccessException e) {
			System.out.println("private method: IllegalAccessException");
		}
		secret.setAccessible(true);
		System.out.println(secret.invoke(o, 7, "n=") + " " + secret.getAnnotation(Info.class) + " " + ((Info) secret.getParameterAnnotations()[1][0]).value());
		Field radius = c.getDeclaredField("radius");
		radius.setDouble(o, 3);
		System.out.println(radius.get(o) + " " + radius.getDouble(o) + " " + area.invoke(o) + " " + radius.getAnnotation(Info.class).value() + " " + c.getField("label").get(o));
		try {
			radius.set(o, "string");
		} catch (IllegalArgumentException e) {
			System.out.println("IllegalArgumentException");
		}
		try {
			c.getDeclaredMethod("fail").invoke(o);
		} catch (InvocationTargetException e) {
			System.out.println("target: " + e.getCause());
		}
		try {
			area.invoke("not a circle");
		} catch (IllegalArgumentException e) {
			System.out.println("wrong receiver");
		}
		try {
			c.getMethod("nope");
		} catch (NoSuchMethodException e) {
			System.out.println("NoSuchMethodException " + e.getMessage());
		}

		Info info = c.getAnnotation(Info.class);
		System.out.println(info.value() + " " + Arrays.toString(info.numbers()) + " " + info.kind() + " " + info.type().getName() + " " + info.annotationType().getSimpleName() + " " + c.getAnnotations().length + " " + area.getAnnotations().length
				+ " " + area.isAnnotationPresent(Invisible.class));
		Info def = area.getAnnotation(Info.class);
		System.out.println(def.value() + " " + Arrays.toString(def.numbers()) + " " + def.kind() + " " + def.type().getSimpleName() + " " + def.equals(area.getAnnotation(Info.class)) + " " + def.equals(info) + " " + (def.hashCode() == area.getAnnotation(Info.class).hashCode()));
		System.out.println(Info.class.getDeclaredMethod("numbers").getDefaultValue().getClass().getSimpleName() + " " + Info.class.isAnnotation() + " " + Info.class.getAnnotation(Retention.class).value());

		Method g = Reflect.class.getDeclaredMethod("generic", Map.class, Comparable[].class);
		// toGenericString is left out: its form changed after Java 6.
		System.out.println(g.getName() + " " + g.isVarArgs() + " " + Arrays.toString(g.getTypeParameters()) + " " + g.getGenericReturnType());
		System.out.println(Arrays.toString(g.getGenericParameterTypes()) + " " + Arrays.toString(c.getGenericInterfaces()));

		final List<String> calls = new ArrayList<String>();
		Shape proxy = (Shape) Proxy.newProxyInstance(Reflect.class.getClassLoader(), new Class<?>[] { Shape.class }, new InvocationHandler() {
			public Object invoke(Object p, Method m, Object[] a) {
				calls.add(m.getName());
				if (m.getName().equals("area")) {
					return 42.0;
				}
				if (m.getName().equals("name")) {
					return "proxy";
				}
				if (m.getName().equals("hashCode")) {
					return 7;
				}
				if (m.getName().equals("equals")) {
					return a[0] == p;
				}
				return "Proxy!";
			}
		});
		System.out.println(proxy.area() + " " + proxy.name() + " " + proxy + " " + proxy.hashCode() + " " + proxy.equals(proxy) + " " + calls + " " + Proxy.isProxyClass(proxy.getClass()) + " " + Modifier.isFinal(proxy.getClass().getModifiers()));

		System.out.println(Arrays.toString(Planet.values()) + " " + Planet.valueOf("EARTH").name() + " " + Planet.EARTH.getDeclaringClass().getSimpleName() + " " + Planet.EARTH.getClass().isEnum() + " " + Planet.class.isEnum() + " " + Planet.MERCURY.compareTo(Planet.EARTH)
				+ " " + Arrays.toString(Planet.class.getEnumConstants()) + " " + Planet.EARTH.mass);
		try {
			Planet.valueOf("PLUTO");
		} catch (IllegalArgumentException e) {
			System.out.println("no PLUTO");
		}

		Object arr = Array.newInstance(int.class, 3);
		Array.setInt(arr, 1, 5);
		int[][] grid = (int[][]) Array.newInstance(int.class, 2, 3);
		System.out.println(Array.getLength(arr) + " " + Array.get(arr, 1) + " " + arr.getClass().getName() + " " + grid[1].length + " " + grid.getClass().getComponentType().getName() + " " + String[][].class.getName() + " " + String[].class.getSimpleName()
				+ " " + int.class.getName() + " " + Integer.TYPE + " " + void.class + " " + int[].class.isArray() + " " + Object[].class.isAssignableFrom(String[].class));
		try {
			Array.get(arr, 3);
		} catch (ArrayIndexOutOfBoundsException e) {
			System.out.println("AIOOBE");
		}
		Class<?> local = new Object() {
		}.getClass();
		System.out.println(local.getName() + " " + local.isAnonymousClass() + " " + local.getSimpleName().isEmpty() + " " + local.getEnclosingMethod().getName() + " " + Thread.State.class.getEnclosingClass().getName() + " " + Map.Entry.class.getName());
		Class<?>[] inner = Reflect.class.getDeclaredClasses();
		names.clear();
		for (Class<?> k : inner) {
			names.add(k.getSimpleName());
		}
		Collections.sort(names);
		System.out.println(names);
		try {
			Class.forName("lib.Missing");
		} catch (ClassNotFoundException e) {
			System.out.println("CNFE " + e.getMessage());
		}
		System.out.println(Class.forName("[Ljava.lang.String;").getComponentType() + " " + Class.forName("java.util.HashMap").getClassLoader() + " " + (Reflect.class.getClassLoader() != null) + " " + int[].class.getClassLoader());
	}
}
