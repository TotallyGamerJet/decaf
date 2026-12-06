// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang.reflect;

/**
 * Creates and accesses arrays reflectively.
 */
public final class Array {
    private Array() {
    }

    public static Object newInstance(Class<?> componentType, int size) throws NegativeArraySizeException {
        if (componentType == null) {
            throw new NullPointerException();
        }
        if (componentType == Void.TYPE) {
            throw new IllegalArgumentException();
        }
        if (size < 0) {
            throw new NegativeArraySizeException();
        }
        return newArray(componentType, size);
    }

    public static Object newInstance(Class<?> componentType, int... dimensions)
            throws IllegalArgumentException, NegativeArraySizeException {
        if (componentType == null || dimensions == null) {
            throw new NullPointerException();
        }
        if (dimensions.length == 0 || dimensions.length > 255 || componentType == Void.TYPE) {
            throw new IllegalArgumentException();
        }
        for (int i = 0; i < dimensions.length; i++) {
            if (dimensions[i] < 0) {
                throw new NegativeArraySizeException();
            }
        }
        return multiNewArray(componentType, dimensions.clone());
    }

    private static native Object newArray(Class<?> componentType, int length);

    private static native Object multiNewArray(Class<?> componentType, int[] dimensions);

    public static native int getLength(Object array) throws IllegalArgumentException;

    public static native Object get(Object array, int index) throws IllegalArgumentException,
            ArrayIndexOutOfBoundsException;

    public static native void set(Object array, int index, Object value) throws IllegalArgumentException,
            ArrayIndexOutOfBoundsException;

    // primitive returns array, which the typed accessors need to be an
    // array of a primitive type.
    private static Object primitive(Object array) {
        Class<?> c = array.getClass().getComponentType();
        if (c == null) {
            throw new IllegalArgumentException("Argument is not an array");
        }
        if (!c.isPrimitive()) {
            throw new IllegalArgumentException("Argument is not an array of a primitive type");
        }
        return array;
    }

    public static boolean getBoolean(Object array, int index) {
        return Widen.toBoolean(get(primitive(array), index));
    }

    public static byte getByte(Object array, int index) {
        return Widen.toByte(get(primitive(array), index));
    }

    public static char getChar(Object array, int index) {
        return Widen.toChar(get(primitive(array), index));
    }

    public static short getShort(Object array, int index) {
        return Widen.toShort(get(primitive(array), index));
    }

    public static int getInt(Object array, int index) {
        return Widen.toInt(get(primitive(array), index));
    }

    public static long getLong(Object array, int index) {
        return Widen.toLong(get(primitive(array), index));
    }

    public static float getFloat(Object array, int index) {
        return Widen.toFloat(get(primitive(array), index));
    }

    public static double getDouble(Object array, int index) {
        return Widen.toDouble(get(primitive(array), index));
    }

    public static void setBoolean(Object array, int index, boolean value) {
        set(primitive(array), index, Boolean.valueOf(value));
    }

    public static void setByte(Object array, int index, byte value) {
        set(primitive(array), index, Byte.valueOf(value));
    }

    public static void setChar(Object array, int index, char value) {
        set(primitive(array), index, Character.valueOf(value));
    }

    public static void setShort(Object array, int index, short value) {
        set(primitive(array), index, Short.valueOf(value));
    }

    public static void setInt(Object array, int index, int value) {
        set(primitive(array), index, Integer.valueOf(value));
    }

    public static void setLong(Object array, int index, long value) {
        set(primitive(array), index, Long.valueOf(value));
    }

    public static void setFloat(Object array, int index, float value) {
        set(primitive(array), index, Float.valueOf(value));
    }

    public static void setDouble(Object array, int index, double value) {
        set(primitive(array), index, Double.valueOf(value));
    }
}
