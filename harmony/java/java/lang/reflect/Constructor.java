// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang.reflect;

import java.lang.annotation.Annotation;

import org.apache.harmony.kernel.vm.Annotations;
import org.apache.harmony.kernel.vm.Generics;

/**
 * A constructor of a class. The VM makes Constructor objects with the
 * constructor and attaches the method they stand for.
 */
public final class Constructor<T> extends AccessibleObject implements GenericDeclaration, Member {
    private final Class<T> declaringClass;

    private final Class<?>[] parameterTypes;

    private final Class<?>[] exceptionTypes;

    private final int modifiers;

    private Generics.MethodSignature signature;

    private Constructor(Class<T> declaringClass, Class<?>[] parameterTypes, Class<?>[] exceptionTypes,
            int modifiers) {
        this.declaringClass = declaringClass;
        this.parameterTypes = parameterTypes;
        this.exceptionTypes = exceptionTypes;
        this.modifiers = modifiers;
    }

    public Class<T> getDeclaringClass() {
        return declaringClass;
    }

    public String getName() {
        return declaringClass.getName();
    }

    public int getModifiers() {
        return modifiers & (Modifier.PUBLIC | Modifier.PROTECTED | Modifier.PRIVATE);
    }

    public boolean isVarArgs() {
        return (modifiers & 0x80) != 0;
    }

    public boolean isSynthetic() {
        return (modifiers & 0x1000) != 0;
    }

    public Class<?>[] getParameterTypes() {
        return parameterTypes.clone();
    }

    public Class<?>[] getExceptionTypes() {
        return exceptionTypes.clone();
    }

    private native String getSignature0();

    private Generics.MethodSignature signature() {
        Generics.MethodSignature s = signature;
        if (s == null) {
            String sig = getSignature0();
            if (sig == null) {
                return null;
            }
            signature = s = Generics.methodSignature(this, sig);
        }
        return s;
    }

    @SuppressWarnings("unchecked")
    public TypeVariable<Constructor<T>>[] getTypeParameters() {
        Generics.MethodSignature s = signature();
        return s == null ? new TypeVariable[0] : (TypeVariable<Constructor<T>>[]) s.typeParameters.clone();
    }

    public Type[] getGenericParameterTypes() {
        Generics.MethodSignature s = signature();
        return s == null ? getParameterTypes() : s.parameterTypes(parameterTypes.length).clone();
    }

    public Type[] getGenericExceptionTypes() {
        Generics.MethodSignature s = signature();
        return s == null || s.exceptionTypes.length == 0 ? getExceptionTypes() : s.exceptionTypes.clone();
    }

    public Annotation[] getDeclaredAnnotations() {
        return Annotations.of(this);
    }

    public Annotation[][] getParameterAnnotations() {
        return Annotations.ofParameters(this, parameterTypes.length);
    }

    public T newInstance(Object... args) throws InstantiationException, IllegalAccessException,
            IllegalArgumentException, InvocationTargetException {
        if (Modifier.isAbstract(declaringClass.getModifiers())) {
            throw new InstantiationException(declaringClass.getName());
        }
        checkAccess(declaringClass, modifiers, null, 1);
        return newInstance0(args);
    }

    private native T newInstance0(Object[] args) throws InvocationTargetException;

    public boolean equals(Object object) {
        if (!(object instanceof Constructor<?>)) {
            return false;
        }
        Constructor<?> c = (Constructor<?>) object;
        if (declaringClass != c.declaringClass || parameterTypes.length != c.parameterTypes.length) {
            return false;
        }
        for (int i = 0; i < parameterTypes.length; i++) {
            if (parameterTypes[i] != c.parameterTypes[i]) {
                return false;
            }
        }
        return true;
    }

    public int hashCode() {
        return declaringClass.getName().hashCode();
    }

    public String toString() {
        StringBuilder sb = new StringBuilder();
        int mod = getModifiers();
        if (mod != 0) {
            sb.append(Modifier.toString(mod)).append(' ');
        }
        sb.append(Widen.typeName(declaringClass)).append('(');
        Widen.appendTypes(sb, parameterTypes);
        sb.append(')');
        if (exceptionTypes.length > 0) {
            sb.append(" throws ");
            Widen.appendTypes(sb, exceptionTypes);
        }
        return sb.toString();
    }

    public String toGenericString() {
        StringBuilder sb = new StringBuilder();
        int mod = getModifiers();
        if (mod != 0) {
            sb.append(Modifier.toString(mod)).append(' ');
        }
        Widen.appendTypeParameters(sb, getTypeParameters());
        sb.append(Widen.typeName(declaringClass)).append('(');
        Widen.appendGenericTypes(sb, getGenericParameterTypes());
        sb.append(')');
        Type[] ex = getGenericExceptionTypes();
        if (ex.length > 0) {
            sb.append(" throws ");
            Widen.appendGenericTypes(sb, ex);
        }
        return sb.toString();
    }
}
