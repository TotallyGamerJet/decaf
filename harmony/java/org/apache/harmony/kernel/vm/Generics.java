// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package org.apache.harmony.kernel.vm;

import java.lang.reflect.Constructor;
import java.lang.reflect.GenericArrayType;
import java.lang.reflect.GenericDeclaration;
import java.lang.reflect.GenericSignatureFormatError;
import java.lang.reflect.Method;
import java.lang.reflect.MalformedParameterizedTypeException;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.lang.reflect.TypeVariable;
import java.lang.reflect.WildcardType;
import java.util.Arrays;

/**
 * Generic signatures (JVMS §4.4.4, the Signature attribute) as
 * java.lang.reflect types. Types print as the JDK 8 prints them.
 */
public final class Generics {
    private Generics() {
    }

    /** The parts of a class's generic signature. */
    public static final class ClassSignature {
        public final TypeVariable<?>[] typeParameters;

        public final Type superclass;

        public final Type[] interfaces;

        ClassSignature(TypeVariable<?>[] typeParameters, Type superclass, Type[] interfaces) {
            this.typeParameters = typeParameters;
            this.superclass = superclass;
            this.interfaces = interfaces;
        }
    }

    /** The parts of a method's or constructor's generic signature. */
    public static final class MethodSignature {
        public final TypeVariable<?>[] typeParameters;

        private final Type[] parameterTypes;

        public final Type returnType;

        public final Type[] exceptionTypes;

        MethodSignature(TypeVariable<?>[] typeParameters, Type[] parameterTypes, Type returnType,
                Type[] exceptionTypes) {
            this.typeParameters = typeParameters;
            this.parameterTypes = parameterTypes;
            this.returnType = returnType;
            this.exceptionTypes = exceptionTypes;
        }

        /**
         * Returns the parameter types. The signature may leave out
         * parameters the compiler added (such as an inner class
         * constructor's outer instance); it is used only if it has n.
         */
        public Type[] parameterTypes(int n) {
            return parameterTypes;
        }
    }

    public static ClassSignature classSignature(Class<?> c, String sig) {
        Parser p = new Parser(sig, c, c.getClassLoader());
        try {
            TypeVariable<?>[] tps = p.formalTypeParameters();
            Type sup = p.classTypeSignature();
            Type[] is = new Type[0];
            while (!p.done()) {
                is = append(is, p.classTypeSignature());
            }
            return new ClassSignature(tps, sup, is);
        } catch (StringIndexOutOfBoundsException e) {
            throw p.malformed();
        }
    }

    public static MethodSignature methodSignature(GenericDeclaration m, String sig) {
        Class<?> c = m instanceof Method ? ((Method) m).getDeclaringClass() : ((Constructor<?>) m).getDeclaringClass();
        Parser p = new Parser(sig, m, c.getClassLoader());
        try {
            TypeVariable<?>[] tps = p.formalTypeParameters();
            p.expect('(');
            Type[] params = new Type[0];
            while (p.peek() != ')') {
                params = append(params, p.typeSignature());
            }
            p.expect(')');
            Type ret = p.peek() == 'V' ? void.class : p.typeSignature();
            if (ret == void.class) {
                p.pos++;
            }
            Type[] ex = new Type[0];
            while (!p.done()) {
                p.expect('^');
                ex = append(ex, p.peek() == 'T' ? p.typeVariableSignature() : p.classTypeSignature());
            }
            return new MethodSignature(tps, params, ret, ex);
        } catch (StringIndexOutOfBoundsException e) {
            throw p.malformed();
        }
    }

    public static Type fieldSignature(Class<?> c, String sig) {
        Parser p = new Parser(sig, c, c.getClassLoader());
        try {
            Type t = p.typeSignature();
            if (!p.done()) {
                throw p.malformed();
            }
            return t;
        } catch (StringIndexOutOfBoundsException e) {
            throw p.malformed();
        }
    }

    private static Type[] append(Type[] ts, Type t) {
        Type[] n = new Type[ts.length + 1];
        System.arraycopy(ts, 0, n, 0, ts.length);
        n[ts.length] = t;
        return n;
    }

    // typeName is t as Type.getTypeName (Java 8) gives it.
    static String typeName(Type t) {
        if (t instanceof Class<?>) {
            Class<?> c = (Class<?>) t;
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
        return t.toString();
    }

    // The parser. Its scope is the generic declaration whose type variables
    // the signature may name, besides those of enclosing declarations.
    private static final class Parser {
        final String sig;

        final GenericDeclaration scope;

        final ClassLoader loader;

        int pos;

        Parser(String sig, GenericDeclaration scope, ClassLoader loader) {
            this.sig = sig;
            this.scope = scope;
            this.loader = loader;
        }

        GenericSignatureFormatError malformed() {
            return new GenericSignatureFormatError();
        }

        boolean done() {
            return pos == sig.length();
        }

        char peek() {
            return sig.charAt(pos);
        }

        void expect(char c) {
            if (sig.charAt(pos) != c) {
                throw malformed();
            }
            pos++;
        }

        String identifier() {
            int start = pos;
            while (pos < sig.length()) {
                char c = sig.charAt(pos);
                if (c == ';' || c == '.' || c == '/' || c == '[' || c == ':' || c == '>' || c == '<') {
                    break;
                }
                pos++;
            }
            if (pos == start) {
                throw malformed();
            }
            return sig.substring(start, pos);
        }

        // declared holds the type parameters formalTypeParameters parsed.
        TypeVariable<?>[] declared = new TypeVariable<?>[0];

        TypeVariable<?>[] formalTypeParameters() {
            if (done() || peek() != '<') {
                return new TypeVariable<?>[0];
            }
            pos++;
            TypeVariable<?>[] tps = new TypeVariable<?>[0];
            do {
                String name = identifier();
                int start = pos;
                // Skip the bounds; they are parsed when asked for.
                expect(':');
                if (peek() != ':') {
                    fieldTypeSignatureSkip();
                }
                while (peek() == ':') {
                    pos++;
                    fieldTypeSignatureSkip();
                }
                TypeVariable<?>[] n = new TypeVariable<?>[tps.length + 1];
                System.arraycopy(tps, 0, n, 0, tps.length);
                n[tps.length] = new TypeVariableImpl<GenericDeclaration>(scope, name, sig.substring(start, pos), loader);
                tps = n;
            } while (peek() != '>');
            pos++;
            declared = tps;
            return tps;
        }

        // fieldTypeSignatureSkip skips a field type signature.
        void fieldTypeSignatureSkip() {
            int depth = 0;
            char c = sig.charAt(pos);
            while (c == '[') {
                c = sig.charAt(++pos);
            }
            if (c != 'L' && c != 'T') {
                pos++; // a base type, in an array type
                return;
            }
            do {
                c = sig.charAt(pos++);
                if (c == '<') {
                    depth++;
                } else if (c == '>') {
                    depth--;
                }
            } while (c != ';' || depth != 0);
        }

        Type typeSignature() {
            char c = peek();
            switch (c) {
            case 'B':
                pos++;
                return byte.class;
            case 'C':
                pos++;
                return char.class;
            case 'D':
                pos++;
                return double.class;
            case 'F':
                pos++;
                return float.class;
            case 'I':
                pos++;
                return int.class;
            case 'J':
                pos++;
                return long.class;
            case 'S':
                pos++;
                return short.class;
            case 'Z':
                pos++;
                return boolean.class;
            default:
                return fieldTypeSignature();
            }
        }

        Type fieldTypeSignature() {
            switch (peek()) {
            case 'L':
                return classTypeSignature();
            case 'T':
                return typeVariableSignature();
            case '[':
                pos++;
                Type component = typeSignature();
                if (component instanceof Class<?>) {
                    return java.lang.reflect.Array.newInstance((Class<?>) component, 0).getClass();
                }
                return new GenericArrayTypeImpl(component);
            default:
                throw malformed();
            }
        }

        Type typeVariableSignature() {
            expect('T');
            String name = identifier();
            expect(';');
            // The variables of the signature being parsed come first: the
            // declaration cannot return them while its signature is parsed.
            for (int i = 0; i < declared.length; i++) {
                if (declared[i].getName().equals(name)) {
                    return declared[i];
                }
            }
            return findVariable(scope, name);
        }

        Type classTypeSignature() {
            expect('L');
            StringBuilder name = new StringBuilder();
            // The package and first simple name.
            while (true) {
                String id = identifier();
                name.append(id);
                if (peek() == '/') {
                    pos++;
                    name.append('.');
                    continue;
                }
                break;
            }
            Type owner = null;
            while (true) {
                Class<?> raw = load(name.toString());
                Type[] args = null;
                if (peek() == '<') {
                    args = typeArguments();
                }
                Type t;
                if (args == null && (owner == null || owner instanceof Class<?>)) {
                    t = raw;
                } else {
                    t = new ParameterizedTypeImpl(raw, args == null ? new Type[0] : args,
                            owner != null ? owner : raw.getDeclaringClass());
                }
                if (peek() == '.') {
                    pos++;
                    name.append('$').append(identifier());
                    owner = t;
                    continue;
                }
                expect(';');
                return t;
            }
        }

        Type[] typeArguments() {
            expect('<');
            Type[] args = new Type[0];
            while (peek() != '>') {
                char c = peek();
                Type t;
                if (c == '*') {
                    pos++;
                    t = new WildcardTypeImpl(new Type[] { Object.class }, new Type[0]);
                } else if (c == '+') {
                    pos++;
                    t = new WildcardTypeImpl(new Type[] { fieldTypeSignature() }, new Type[0]);
                } else if (c == '-') {
                    pos++;
                    t = new WildcardTypeImpl(new Type[] { Object.class }, new Type[] { fieldTypeSignature() });
                } else {
                    t = fieldTypeSignature();
                }
                args = append(args, t);
            }
            pos++;
            return args;
        }

        Class<?> load(String name) {
            try {
                return Class.forName(name, false, loader);
            } catch (ClassNotFoundException e) {
                throw new TypeNotPresentException(name, e);
            } catch (LinkageError e) {
                throw new TypeNotPresentException(name, e);
            }
        }
    }

    // findVariable finds the type variable name in scope or the
    // declarations enclosing it.
    static TypeVariable<?> findVariable(GenericDeclaration scope, String name) {
        for (GenericDeclaration d = scope; d != null; d = enclosing(d)) {
            TypeVariable<?>[] vs = d.getTypeParameters();
            for (int i = 0; i < vs.length; i++) {
                if (vs[i].getName().equals(name)) {
                    return vs[i];
                }
            }
        }
        throw new MalformedParameterizedTypeException();
    }

    private static GenericDeclaration enclosing(GenericDeclaration d) {
        Class<?> c;
        if (d instanceof Method) {
            return ((Method) d).getDeclaringClass();
        }
        if (d instanceof Constructor<?>) {
            return ((Constructor<?>) d).getDeclaringClass();
        }
        c = (Class<?>) d;
        if (java.lang.reflect.Modifier.isStatic(c.getModifiers())) {
            return null;
        }
        Method m = c.getEnclosingMethod();
        if (m != null) {
            return m;
        }
        Constructor<?> k = c.getEnclosingConstructor();
        if (k != null) {
            return k;
        }
        return c.getEnclosingClass();
    }

    static final class TypeVariableImpl<D extends GenericDeclaration> implements TypeVariable<D> {
        private final D decl;

        private final String name;

        private final String boundsSig;

        private final ClassLoader loader;

        private Type[] bounds;

        TypeVariableImpl(D decl, String name, String boundsSig, ClassLoader loader) {
            this.decl = decl;
            this.name = name;
            this.boundsSig = boundsSig;
            this.loader = loader;
        }

        public Type[] getBounds() {
            Type[] b = bounds;
            if (b == null) {
                Parser p = new Parser(boundsSig, decl, loader);
                b = new Type[0];
                try {
                    p.expect(':');
                    if (p.peek() != ':') {
                        b = append(b, p.fieldTypeSignature());
                    }
                    while (!p.done()) {
                        p.expect(':');
                        b = append(b, p.fieldTypeSignature());
                    }
                } catch (StringIndexOutOfBoundsException e) {
                    throw p.malformed();
                }
                if (b.length == 0) {
                    b = new Type[] { Object.class };
                }
                bounds = b;
            }
            return b.clone();
        }

        public D getGenericDeclaration() {
            return decl;
        }

        public String getName() {
            return name;
        }

        public boolean equals(Object o) {
            if (!(o instanceof TypeVariable<?>)) {
                return false;
            }
            TypeVariable<?> v = (TypeVariable<?>) o;
            return decl.equals(v.getGenericDeclaration()) && name.equals(v.getName());
        }

        public int hashCode() {
            return decl.hashCode() ^ name.hashCode();
        }

        public String toString() {
            return name;
        }
    }

    static final class ParameterizedTypeImpl implements ParameterizedType {
        private final Class<?> raw;

        private final Type[] args;

        private final Type owner;

        ParameterizedTypeImpl(Class<?> raw, Type[] args, Type owner) {
            this.raw = raw;
            this.args = args;
            this.owner = owner;
            if (raw.getTypeParameters().length != args.length) {
                throw new MalformedParameterizedTypeException();
            }
        }

        public Type[] getActualTypeArguments() {
            return args.clone();
        }

        public Type getRawType() {
            return raw;
        }

        public Type getOwnerType() {
            return owner;
        }

        public boolean equals(Object o) {
            if (!(o instanceof ParameterizedType)) {
                return false;
            }
            ParameterizedType p = (ParameterizedType) o;
            Type po = p.getOwnerType();
            return raw.equals(p.getRawType()) && (owner == null ? po == null : owner.equals(po))
                    && Arrays.equals(args, p.getActualTypeArguments());
        }

        public int hashCode() {
            return Arrays.hashCode(args) ^ (owner == null ? 0 : owner.hashCode()) ^ raw.hashCode();
        }

        public String toString() {
            StringBuilder sb = new StringBuilder();
            if (owner != null) {
                sb.append(typeName(owner)).append('$');
                if (owner instanceof ParameterizedTypeImpl) {
                    String outer = ((ParameterizedTypeImpl) owner).raw.getName() + "$";
                    sb.append(raw.getName().replace(outer, ""));
                } else {
                    sb.append(raw.getSimpleName());
                }
            } else {
                sb.append(raw.getName());
            }
            if (args.length > 0) {
                sb.append('<');
                for (int i = 0; i < args.length; i++) {
                    if (i > 0) {
                        sb.append(", ");
                    }
                    sb.append(typeName(args[i]));
                }
                sb.append('>');
            }
            return sb.toString();
        }
    }

    static final class WildcardTypeImpl implements WildcardType {
        private final Type[] upper;

        private final Type[] lower;

        WildcardTypeImpl(Type[] upper, Type[] lower) {
            this.upper = upper;
            this.lower = lower;
        }

        public Type[] getUpperBounds() {
            return upper.clone();
        }

        public Type[] getLowerBounds() {
            return lower.clone();
        }

        public boolean equals(Object o) {
            if (!(o instanceof WildcardType)) {
                return false;
            }
            WildcardType w = (WildcardType) o;
            return Arrays.equals(upper, w.getUpperBounds()) && Arrays.equals(lower, w.getLowerBounds());
        }

        public int hashCode() {
            return Arrays.hashCode(upper) ^ Arrays.hashCode(lower);
        }

        public String toString() {
            Type[] bounds;
            StringBuilder sb;
            if (lower.length > 0) {
                bounds = lower;
                sb = new StringBuilder("? super ");
            } else if (upper.length > 0 && !upper[0].equals(Object.class)) {
                bounds = upper;
                sb = new StringBuilder("? extends ");
            } else {
                return "?";
            }
            for (int i = 0; i < bounds.length; i++) {
                if (i > 0) {
                    sb.append(" & ");
                }
                sb.append(typeName(bounds[i]));
            }
            return sb.toString();
        }
    }

    static final class GenericArrayTypeImpl implements GenericArrayType {
        private final Type component;

        GenericArrayTypeImpl(Type component) {
            this.component = component;
        }

        public Type getGenericComponentType() {
            return component;
        }

        public boolean equals(Object o) {
            return o instanceof GenericArrayType && component.equals(((GenericArrayType) o).getGenericComponentType());
        }

        public int hashCode() {
            return component.hashCode();
        }

        public String toString() {
            return typeName(component) + "[]";
        }
    }
}
