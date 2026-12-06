// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package org.apache.harmony.kernel.vm;

import java.lang.reflect.Field;

/**
 * Atomic and volatile access to fields and array elements, for
 * sun.misc.Unsafe and java.util.concurrent. An offset is a field's slot,
 * from getFieldOffset, or for an array the element index (the base offset
 * is 0 and the scale 1). Only bootstrap classes may have the instance.
 */
public final class Objects {
    private static final Objects INSTANCE = new Objects();

    private Objects() {
    }

    public static Objects getInstance() {
        if (VM.callerClassLoader() != null) {
            throw new SecurityException();
        }
        return INSTANCE;
    }

    public native long getFieldOffset(Field field);

    public int getArrayBaseOffset(Class<?> clazz) {
        if (!clazz.isArray()) {
            throw new IllegalArgumentException(clazz.getName());
        }
        return 0;
    }

    public int getArrayIndexScale(Class<?> clazz) {
        if (!clazz.isArray()) {
            throw new IllegalArgumentException(clazz.getName());
        }
        return 1;
    }

    public native boolean compareAndSwapInt(Object object, long fieldOffset, int expected, int newValue);

    public native boolean compareAndSwapLong(Object object, long fieldOffset, long expected, long newValue);

    public native boolean compareAndSwapObject(Object object, long fieldOffset, Object expected, Object newValue);

    public native void putIntVolatile(Object object, long fieldOffset, int newValue);

    public native int getIntVolatile(Object object, long fieldOffset);

    public native void putLongVolatile(Object object, long fieldOffset, long newValue);

    public native long getLongVolatile(Object object, long fieldOffset);

    public native void putObjectVolatile(Object object, long fieldOffset, Object newValue);

    public native Object getObjectVolatile(Object object, long fieldOffset);

    public native void putLong(Object object, long fieldOffset, long newValue);

    public native long getLong(Object object, long fieldOffset);
}
