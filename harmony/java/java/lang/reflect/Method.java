// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang.reflect;

import java.lang.annotation.Annotation;

import org.apache.harmony.kernel.vm.Annotations;
import org.apache.harmony.kernel.vm.Generics;

/**
 * A method of a class or interface. The VM makes Method objects with the
 * constructor and attaches the method they stand for.
 */
public final class Method extends AccessibleObject implements GenericDeclaration, Member {
    private static final int LANGUAGE_MODIFIERS = Modifier.PUBLIC | Modifier.PROTECTED | Modifier.PRIVATE
            | Modifier.ABSTRACT | Modifier.STATIC | Modifier.FINAL | Modifier.SYNCHRONIZED | Modifier.NATIVE;

    private final Class<?> declaringClass;

    private final String name;

    private final Class<?>[] parameterTypes;

    private final Class<?> returnType;

    private final Class<?>[] exceptionTypes;

    private final int modifiers;

    private Generics.MethodSignature signature;

    private Method(Class<?> declaringClass, String name, Class<?>[] parameterTypes, Class<?> returnType,
            Class<?>[] exceptionTypes, int modifiers) {
        this.declaringClass = declaringClass;
        this.name = name;
        this.parameterTypes = parameterTypes;
        this.returnType = returnType;
        this.exceptionTypes = exceptionTypes;
        this.modifiers = modifiers;
    }

    public Class<?> getDeclaringClass() {
        return declaringClass;
    }

    public String getName() {
        return name;
    }

    public int getModifiers() {
        return modifiers & (LANGUAGE_MODIFIERS | Modifier.STRICT);
    }

    public boolean isBridge() {
        return (modifiers & 0x40) != 0;
    }

    public boolean isVarArgs() {
        return (modifiers & 0x80) != 0;
    }

    public boolean isSynthetic() {
        return (modifiers & 0x1000) != 0;
    }

    public Class<?> getReturnType() {
        return returnType;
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
    public TypeVariable<Method>[] getTypeParameters() {
        Generics.MethodSignature s = signature();
        return s == null ? new TypeVariable[0] : (TypeVariable<Method>[]) s.typeParameters.clone();
    }

    public Type[] getGenericParameterTypes() {
        Generics.MethodSignature s = signature();
        return s == null ? getParameterTypes() : s.parameterTypes(parameterTypes.length).clone();
    }

    public Type[] getGenericExceptionTypes() {
        Generics.MethodSignature s = signature();
        return s == null || s.exceptionTypes.length == 0 ? getExceptionTypes() : s.exceptionTypes.clone();
    }

    public Type getGenericReturnType() {
        Generics.MethodSignature s = signature();
        return s == null ? returnType : s.returnType;
    }

    public Annotation[] getDeclaredAnnotations() {
        return Annotations.of(this);
    }

    public Annotation[][] getParameterAnnotations() {
        return Annotations.ofParameters(this, parameterTypes.length);
    }

    public Object getDefaultValue() {
        return Annotations.defaultValue(this);
    }

    public Object invoke(Object receiver, Object... args) throws IllegalAccessException,
            IllegalArgumentException, InvocationTargetException {
        checkAccess(declaringClass, modifiers, Modifier.isStatic(modifiers) ? null : receiver, 1);
        return invoke0(receiver, args);
    }

    private native Object invoke0(Object receiver, Object[] args) throws InvocationTargetException;

    public boolean equals(Object object) {
        if (!(object instanceof Method)) {
            return false;
        }
        Method m = (Method) object;
        if (declaringClass != m.declaringClass || !name.equals(m.name) || returnType != m.returnType
                || parameterTypes.length != m.parameterTypes.length) {
            return false;
        }
        for (int i = 0; i < parameterTypes.length; i++) {
            if (parameterTypes[i] != m.parameterTypes[i]) {
                return false;
            }
        }
        return true;
    }

    public int hashCode() {
        return declaringClass.getName().hashCode() ^ name.hashCode();
    }

    public String toString() {
        StringBuilder sb = new StringBuilder();
        int mod = modifiers & LANGUAGE_MODIFIERS;
        if (mod != 0) {
            sb.append(Modifier.toString(mod)).append(' ');
        }
        sb.append(Widen.typeName(returnType)).append(' ');
        sb.append(Widen.typeName(declaringClass)).append('.').append(name).append('(');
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
        int mod = modifiers & LANGUAGE_MODIFIERS;
        if (mod != 0) {
            sb.append(Modifier.toString(mod)).append(' ');
        }
        Widen.appendTypeParameters(sb, getTypeParameters());
        sb.append(Widen.genericName(getGenericReturnType())).append(' ');
        sb.append(Widen.typeName(declaringClass)).append('.').append(name).append('(');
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
