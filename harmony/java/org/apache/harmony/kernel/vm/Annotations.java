// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package org.apache.harmony.kernel.vm;

import java.io.Serializable;
import java.lang.annotation.Annotation;
import java.lang.annotation.AnnotationTypeMismatchException;
import java.lang.annotation.IncompleteAnnotationException;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.security.AccessController;
import java.security.PrivilegedAction;
import java.util.Arrays;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Runtime-visible annotations as Java objects. The VM decodes the
 * annotations of a class or member into their types and member values;
 * here they become proxy instances of the annotation types.
 */
public final class Annotations {
    private Annotations() {
    }

    /** Returns the annotations of a class, field, method or constructor. */
    public static Annotation[] of(Object element) {
        return build(raw(element));
    }

    /** Returns the annotations of each of the n parameters of a method or constructor. */
    public static Annotation[][] ofParameters(Object member, int n) {
        Object[][] raw = rawParameters(member);
        Annotation[][] as = new Annotation[n][];
        for (int i = 0; i < n; i++) {
            // As the JDK does, parameters missing from the attribute (such
            // as an inner class constructor's outer instance) come first.
            int j = i - (n - (raw == null ? 0 : raw.length));
            as[i] = raw == null || j < 0 ? new Annotation[0] : build(raw[j]);
        }
        return as;
    }

    /** Returns the default value of an annotation type's member, or null. */
    public static Object defaultValue(Method m) {
        Object[] v = rawDefault(m);
        if (v == null) {
            return null;
        }
        Object value = v[0];
        if (value instanceof Thrower) {
            ((Thrower) value).fail();
        }
        return copy(value);
    }

    // raw returns the annotations of element as {type, names, values} for
    // each: names a String[], values the members' values, as annotation
    // methods return them, or Thrower for values in error.
    private static native Object[] raw(Object element);

    private static native Object[][] rawParameters(Object member);

    // rawDefault returns {value}, or null if m has no default.
    private static native Object[] rawDefault(Method m);

    private static Annotation[] build(Object[] raw) {
        if (raw == null) {
            return new Annotation[0];
        }
        Annotation[] as = new Annotation[raw.length / 3];
        for (int i = 0; i < as.length; i++) {
            @SuppressWarnings("unchecked")
            Class<? extends Annotation> type = (Class<? extends Annotation>) raw[3 * i];
            as[i] = create(type, (String[]) raw[3 * i + 1], (Object[]) raw[3 * i + 2]);
        }
        return as;
    }

    /** Called by the VM for a nested annotation value. */
    static Annotation create(Class<? extends Annotation> type, String[] names, Object[] values) {
        final LinkedHashMap<String, Object> members = new LinkedHashMap<String, Object>();
        Method[] ms = declaredMethods(type);
        for (int i = 0; i < ms.length; i++) {
            Object[] d = rawDefault(ms[i]);
            if (d != null) {
                members.put(ms[i].getName(), d[0]);
            }
        }
        for (int i = 0; i < names.length; i++) {
            members.put(names[i], values[i]);
        }
        Handler h = new Handler(type, members, ms);
        return (Annotation) Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[] { type }, h);
    }

    private static Method[] declaredMethods(final Class<?> type) {
        return AccessController.doPrivileged(new PrivilegedAction<Method[]>() {
            public Method[] run() {
                Method[] ms = type.getDeclaredMethods();
                java.lang.reflect.AccessibleObject.setAccessible(ms, true);
                return ms;
            }
        });
    }

    // A member value in error: reading it throws.
    abstract static class Thrower implements Serializable {
        private static final long serialVersionUID = 1L;

        abstract void fail();
    }

    /** Called by the VM for a class member value whose class is missing. */
    static Object missingType(final String name, final Throwable cause) {
        return new Thrower() {
            private static final long serialVersionUID = 1L;

            void fail() {
                throw new TypeNotPresentException(name, cause);
            }
        };
    }

    /** Called by the VM for an enum member value whose constant is missing. */
    @SuppressWarnings({ "rawtypes", "unchecked" })
    static Object missingEnum(final Class enumType, final String constName) {
        return new Thrower() {
            private static final long serialVersionUID = 1L;

            void fail() {
                throw new EnumConstantNotPresentException(enumType, constName);
            }
        };
    }

    /** Called by the VM for a member value that does not fit the member's type. */
    static Object mismatch(final Method member, final String found) {
        return new Thrower() {
            private static final long serialVersionUID = 1L;

            void fail() {
                throw new AnnotationTypeMismatchException(member, found);
            }
        };
    }

    // copy returns a member value as an annotation method returns it:
    // arrays are copied.
    static Object copy(Object v) {
        if (v instanceof Object[]) {
            return ((Object[]) v).clone();
        } else if (v instanceof int[]) {
            return ((int[]) v).clone();
        } else if (v instanceof long[]) {
            return ((long[]) v).clone();
        } else if (v instanceof byte[]) {
            return ((byte[]) v).clone();
        } else if (v instanceof char[]) {
            return ((char[]) v).clone();
        } else if (v instanceof short[]) {
            return ((short[]) v).clone();
        } else if (v instanceof boolean[]) {
            return ((boolean[]) v).clone();
        } else if (v instanceof float[]) {
            return ((float[]) v).clone();
        } else if (v instanceof double[]) {
            return ((double[]) v).clone();
        }
        return v;
    }

    static final class Handler implements InvocationHandler, Serializable {
        private static final long serialVersionUID = 1L;

        private final Class<? extends Annotation> type;

        private final LinkedHashMap<String, Object> members;

        private final transient Method[] methods;

        Handler(Class<? extends Annotation> type, LinkedHashMap<String, Object> members, Method[] methods) {
            this.type = type;
            this.members = members;
            this.methods = methods;
        }

        public Object invoke(Object proxy, Method m, Object[] args) throws Throwable {
            String name = m.getName();
            Class<?>[] params = m.getParameterTypes();
            if (name.equals("equals") && params.length == 1 && params[0] == Object.class) {
                return Boolean.valueOf(equalTo(proxy, args[0]));
            }
            if (params.length != 0) {
                throw new AssertionError("Too many parameters for an annotation method");
            }
            if (name.equals("toString")) {
                return toStringImpl();
            }
            if (name.equals("hashCode")) {
                return Integer.valueOf(hashCodeImpl());
            }
            if (name.equals("annotationType")) {
                return type;
            }
            Object v = members.get(name);
            if (v == null) {
                throw new IncompleteAnnotationException(type, name);
            }
            if (v instanceof Thrower) {
                ((Thrower) v).fail();
            }
            return copy(v);
        }

        private boolean equalTo(Object proxy, Object o) {
            if (o == proxy) {
                return true;
            }
            if (!type.isInstance(o)) {
                return false;
            }
            for (int i = 0; i < methods.length; i++) {
                Method m = methods[i];
                if (m.getParameterTypes().length != 0) {
                    continue;
                }
                Object mine = members.get(m.getName());
                Object theirs;
                if (Proxy.isProxyClass(o.getClass()) && Proxy.getInvocationHandler(o) instanceof Handler) {
                    theirs = ((Handler) Proxy.getInvocationHandler(o)).members.get(m.getName());
                } else {
                    try {
                        theirs = m.invoke(o);
                    } catch (InvocationTargetException e) {
                        return false;
                    } catch (IllegalAccessException e) {
                        throw new AssertionError(e);
                    }
                }
                if (!valueEquals(mine, theirs)) {
                    return false;
                }
            }
            return true;
        }

        private int hashCodeImpl() {
            int h = 0;
            for (Iterator<Map.Entry<String, Object>> it = members.entrySet().iterator(); it.hasNext();) {
                Map.Entry<String, Object> e = it.next();
                h += (127 * e.getKey().hashCode()) ^ valueHashCode(e.getValue());
            }
            return h;
        }

        private String toStringImpl() {
            StringBuilder sb = new StringBuilder(128);
            sb.append('@').append(type.getName()).append('(');
            boolean first = true;
            for (Iterator<Map.Entry<String, Object>> it = members.entrySet().iterator(); it.hasNext();) {
                Map.Entry<String, Object> e = it.next();
                if (!first) {
                    sb.append(", ");
                }
                first = false;
                sb.append(e.getKey()).append('=').append(valueString(e.getValue()));
            }
            return sb.append(')').toString();
        }
    }

    static boolean valueEquals(Object a, Object b) {
        if (a instanceof Object[] && b instanceof Object[]) {
            return Arrays.equals((Object[]) a, (Object[]) b);
        } else if (a instanceof int[] && b instanceof int[]) {
            return Arrays.equals((int[]) a, (int[]) b);
        } else if (a instanceof long[] && b instanceof long[]) {
            return Arrays.equals((long[]) a, (long[]) b);
        } else if (a instanceof byte[] && b instanceof byte[]) {
            return Arrays.equals((byte[]) a, (byte[]) b);
        } else if (a instanceof char[] && b instanceof char[]) {
            return Arrays.equals((char[]) a, (char[]) b);
        } else if (a instanceof short[] && b instanceof short[]) {
            return Arrays.equals((short[]) a, (short[]) b);
        } else if (a instanceof boolean[] && b instanceof boolean[]) {
            return Arrays.equals((boolean[]) a, (boolean[]) b);
        } else if (a instanceof float[] && b instanceof float[]) {
            return Arrays.equals((float[]) a, (float[]) b);
        } else if (a instanceof double[] && b instanceof double[]) {
            return Arrays.equals((double[]) a, (double[]) b);
        }
        return a == null ? b == null : a.equals(b);
    }

    static int valueHashCode(Object v) {
        if (v instanceof Object[]) {
            return Arrays.hashCode((Object[]) v);
        } else if (v instanceof int[]) {
            return Arrays.hashCode((int[]) v);
        } else if (v instanceof long[]) {
            return Arrays.hashCode((long[]) v);
        } else if (v instanceof byte[]) {
            return Arrays.hashCode((byte[]) v);
        } else if (v instanceof char[]) {
            return Arrays.hashCode((char[]) v);
        } else if (v instanceof short[]) {
            return Arrays.hashCode((short[]) v);
        } else if (v instanceof boolean[]) {
            return Arrays.hashCode((boolean[]) v);
        } else if (v instanceof float[]) {
            return Arrays.hashCode((float[]) v);
        } else if (v instanceof double[]) {
            return Arrays.hashCode((double[]) v);
        }
        return v.hashCode();
    }

    static String valueString(Object v) {
        if (v instanceof Object[]) {
            return Arrays.toString((Object[]) v);
        } else if (v instanceof int[]) {
            return Arrays.toString((int[]) v);
        } else if (v instanceof long[]) {
            return Arrays.toString((long[]) v);
        } else if (v instanceof byte[]) {
            return Arrays.toString((byte[]) v);
        } else if (v instanceof char[]) {
            return Arrays.toString((char[]) v);
        } else if (v instanceof short[]) {
            return Arrays.toString((short[]) v);
        } else if (v instanceof boolean[]) {
            return Arrays.toString((boolean[]) v);
        } else if (v instanceof float[]) {
            return Arrays.toString((float[]) v);
        } else if (v instanceof double[]) {
            return Arrays.toString((double[]) v);
        }
        return String.valueOf(v);
    }
}
