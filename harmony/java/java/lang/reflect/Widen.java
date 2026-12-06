// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang.reflect;

/**
 * Unboxing with the widening primitive conversions reflection allows, for
 * the typed getters of Field and Array.
 */
final class Widen {
    private Widen() {
    }

    private static IllegalArgumentException mismatch(Object v, String type) {
        return new IllegalArgumentException("Cannot convert " + (v == null ? "null" : v.getClass().getName())
                + " to " + type);
    }

    static boolean toBoolean(Object v) {
        if (v instanceof Boolean) {
            return ((Boolean) v).booleanValue();
        }
        throw mismatch(v, "boolean");
    }

    static byte toByte(Object v) {
        if (v instanceof Byte) {
            return ((Byte) v).byteValue();
        }
        throw mismatch(v, "byte");
    }

    static char toChar(Object v) {
        if (v instanceof Character) {
            return ((Character) v).charValue();
        }
        throw mismatch(v, "char");
    }

    static short toShort(Object v) {
        if (v instanceof Short || v instanceof Byte) {
            return ((Number) v).shortValue();
        }
        throw mismatch(v, "short");
    }

    static int toInt(Object v) {
        if (v instanceof Integer || v instanceof Short || v instanceof Byte) {
            return ((Number) v).intValue();
        }
        if (v instanceof Character) {
            return ((Character) v).charValue();
        }
        throw mismatch(v, "int");
    }

    static long toLong(Object v) {
        if (v instanceof Long) {
            return ((Long) v).longValue();
        }
        return toInt(v);
    }

    static float toFloat(Object v) {
        if (v instanceof Float) {
            return ((Float) v).floatValue();
        }
        return toLong(v);
    }

    static double toDouble(Object v) {
        if (v instanceof Double) {
            return ((Double) v).doubleValue();
        }
        return toFloat(v);
    }

    // typeName is a type as Field.toString and Method.toString show it.
    static String typeName(Class<?> c) {
        if (c.isArray()) {
            int dims = 0;
            while (c.isArray()) {
                dims++;
                c = c.getComponentType();
            }
            StringBuilder sb = new StringBuilder(c.getName());
            for (int i = 0; i < dims; i++) {
                sb.append("[]");
            }
            return sb.toString();
        }
        return c.getName();
    }

    static void appendTypes(StringBuilder sb, Class<?>[] types) {
        for (int i = 0; i < types.length; i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(typeName(types[i]));
        }
    }

    static void appendGenericTypes(StringBuilder sb, Type[] types) {
        for (int i = 0; i < types.length; i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(types[i] instanceof Class<?> ? typeName((Class<?>) types[i]) : types[i].toString());
        }
    }

    static String genericName(Type t) {
        return t instanceof Class<?> ? typeName((Class<?>) t) : t.toString();
    }

    static void appendTypeParameters(StringBuilder sb, TypeVariable<?>[] vars) {
        if (vars.length == 0) {
            return;
        }
        sb.append('<');
        for (int i = 0; i < vars.length; i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(vars[i].getName());
            Type[] bounds = vars[i].getBounds();
            if (bounds.length != 1 || bounds[0] != Object.class) {
                sb.append(" extends ");
                for (int j = 0; j < bounds.length; j++) {
                    if (j > 0) {
                        sb.append(" & ");
                    }
                    sb.append(genericName(bounds[j]));
                }
            }
        }
        sb.append("> ");
    }
}
