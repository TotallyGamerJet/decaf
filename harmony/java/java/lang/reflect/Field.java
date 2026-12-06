// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang.reflect;

import java.lang.annotation.Annotation;

import org.apache.harmony.kernel.vm.Annotations;
import org.apache.harmony.kernel.vm.Generics;

/**
 * A field of a class. The VM makes Field objects with the constructor and
 * attaches the field they stand for.
 */
public final class Field extends AccessibleObject implements Member {
    private final Class<?> declaringClass;

    private final String name;

    private final Class<?> type;

    private final int modifiers;

    private Field(Class<?> declaringClass, String name, Class<?> type, int modifiers) {
        this.declaringClass = declaringClass;
        this.name = name;
        this.type = type;
        this.modifiers = modifiers;
    }

    public Class<?> getDeclaringClass() {
        return declaringClass;
    }

    public String getName() {
        return name;
    }

    public int getModifiers() {
        return modifiers & (Modifier.PUBLIC | Modifier.PRIVATE | Modifier.PROTECTED | Modifier.STATIC
                | Modifier.FINAL | Modifier.TRANSIENT | Modifier.VOLATILE);
    }

    public boolean isSynthetic() {
        return (modifiers & 0x1000) != 0;
    }

    public boolean isEnumConstant() {
        return (modifiers & 0x4000) != 0;
    }

    public Class<?> getType() {
        return type;
    }

    public Type getGenericType() {
        String sig = getSignature0();
        return sig == null ? type : Generics.fieldSignature(declaringClass, sig);
    }

    private native String getSignature0();

    public Annotation[] getDeclaredAnnotations() {
        return Annotations.of(this);
    }

    public boolean equals(Object object) {
        if (!(object instanceof Field)) {
            return false;
        }
        Field f = (Field) object;
        return declaringClass == f.declaringClass && name.equals(f.name) && type == f.type;
    }

    public int hashCode() {
        return declaringClass.getName().hashCode() ^ name.hashCode();
    }

    public String toString() {
        StringBuilder sb = new StringBuilder();
        int mod = getModifiers();
        if (mod != 0) {
            sb.append(Modifier.toString(mod)).append(' ');
        }
        sb.append(Widen.typeName(type)).append(' ');
        sb.append(Widen.typeName(declaringClass)).append('.').append(name);
        return sb.toString();
    }

    public String toGenericString() {
        StringBuilder sb = new StringBuilder();
        int mod = getModifiers();
        if (mod != 0) {
            sb.append(Modifier.toString(mod)).append(' ');
        }
        sb.append(Widen.genericName(getGenericType())).append(' ');
        sb.append(Widen.typeName(declaringClass)).append('.').append(name);
        return sb.toString();
    }

    // value checks access for the caller two frames up and returns the
    // field's value in obj, boxed.
    private Object value(Object obj) throws IllegalAccessException {
        checkAccess(declaringClass, modifiers, Modifier.isStatic(modifiers) ? null : obj, 2);
        return get0(obj);
    }

    private native Object get0(Object obj);

    // store checks access for the caller two frames up and sets the field
    // in obj to value, unboxed and widened as needed.
    private void store(Object obj, Object value) throws IllegalAccessException {
        checkAccess(declaringClass, modifiers, Modifier.isStatic(modifiers) ? null : obj, 2);
        if (Modifier.isFinal(modifiers) && (!flag || Modifier.isStatic(modifiers))) {
            throw new IllegalAccessException("Can not set final " + Widen.typeName(type) + " field "
                    + declaringClass.getName() + "." + name);
        }
        set0(obj, value);
    }

    private native void set0(Object obj, Object value);

    public Object get(Object object) throws IllegalAccessException, IllegalArgumentException {
        return value(object);
    }

    public boolean getBoolean(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toBoolean(value(object));
    }

    public byte getByte(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toByte(value(object));
    }

    public char getChar(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toChar(value(object));
    }

    public short getShort(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toShort(value(object));
    }

    public int getInt(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toInt(value(object));
    }

    public long getLong(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toLong(value(object));
    }

    public float getFloat(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toFloat(value(object));
    }

    public double getDouble(Object object) throws IllegalAccessException, IllegalArgumentException {
        return Widen.toDouble(value(object));
    }

    public void set(Object object, Object value) throws IllegalAccessException, IllegalArgumentException {
        store(object, value);
    }

    public void setBoolean(Object object, boolean value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Boolean.valueOf(value));
    }

    public void setByte(Object object, byte value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Byte.valueOf(value));
    }

    public void setChar(Object object, char value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Character.valueOf(value));
    }

    public void setShort(Object object, short value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Short.valueOf(value));
    }

    public void setInt(Object object, int value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Integer.valueOf(value));
    }

    public void setLong(Object object, long value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Long.valueOf(value));
    }

    public void setFloat(Object object, float value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Float.valueOf(value));
    }

    public void setDouble(Object object, double value) throws IllegalAccessException, IllegalArgumentException {
        store(object, Double.valueOf(value));
    }
}
