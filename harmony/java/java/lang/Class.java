// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

import java.io.InputStream;
import java.io.Serializable;
import java.lang.annotation.Annotation;
import java.lang.annotation.Inherited;
import java.lang.reflect.AnnotatedElement;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.GenericDeclaration;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.Type;
import java.lang.reflect.TypeVariable;
import java.net.URL;
import java.security.AllPermission;
import java.security.CodeSource;
import java.security.Permissions;
import java.security.ProtectionDomain;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.apache.harmony.kernel.vm.Annotations;
import org.apache.harmony.kernel.vm.Generics;
import org.apache.harmony.kernel.vm.VM;

/**
 * A class, interface, array type or primitive type. The VM makes the one
 * Class object of each type, without running a constructor, so every
 * field is set lazily.
 */
public final class Class<T> implements Serializable, AnnotatedElement, GenericDeclaration, Type {
    private static final long serialVersionUID = 3206093459760846163L;

    private static final int ANNOTATION = 0x2000;

    private static final int ENUM = 0x4000;

    private static final int SYNTHETIC = 0x1000;

    private static ProtectionDomain allPermissions;

    private transient String name;

    private transient ProtectionDomain protectionDomain;

    private transient Object[] signers;

    private transient T[] enumConstants;

    private Class() {
    }

    /**
     * Returns the classes of the methods on the stack, at most maxDepth (-1:
     * all), starting with the caller of the caller of this method. If
     * stopAtPrivileged is set, the walk ends before a frame of
     * AccessController.doPrivileged.
     */
    static native Class<?>[] getStackClasses(int maxDepth, boolean stopAtPrivileged);

    public static Class<?> forName(String className) throws ClassNotFoundException {
        Class<?> caller = VM.getStackClass(1);
        return forName0(className, true, caller == null ? null : caller.getClassLoaderImpl());
    }

    public static Class<?> forName(String className, boolean initializeBoolean, ClassLoader classLoader)
            throws ClassNotFoundException {
        if (classLoader == null) {
            SecurityManager sm = System.getSecurityManager();
            if (sm != null) {
                Class<?> caller = VM.getStackClass(1);
                ClassLoader cl = caller == null ? null : caller.getClassLoaderImpl();
                if (cl != null) {
                    sm.checkPermission(new RuntimePermission("getClassLoader"));
                }
            }
        }
        return forName0(className, initializeBoolean, classLoader);
    }

    private static native Class<?> forName0(String name, boolean initialize, ClassLoader loader)
            throws ClassNotFoundException;

    static native Class<?> getPrimitiveClass(String name);

    public String getName() {
        String n = name;
        if (n == null) {
            name = n = getName0();
        }
        return n;
    }

    private native String getName0();

    public native boolean isInstance(Object object);

    public native boolean isAssignableFrom(Class<?> cls);

    public native boolean isInterface();

    public native boolean isArray();

    public native boolean isPrimitive();

    public native Class<? super T> getSuperclass();

    public native Class<?> getComponentType();

    public native int getModifiers();

    public Class<?>[] getInterfaces() {
        return getInterfaces0();
    }

    private native Class<?>[] getInterfaces0();

    public ClassLoader getClassLoader() {
        ClassLoader cl = getClassLoaderImpl();
        if (cl != null) {
            SecurityManager sm = System.getSecurityManager();
            if (sm != null) {
                ClassLoader caller = ClassLoader.callerClassLoader();
                if (caller != null && caller != cl && !caller.isAncestorOf(cl)) {
                    sm.checkPermission(new RuntimePermission("getClassLoader"));
                }
            }
        }
        return cl;
    }

    ClassLoader getClassLoaderImpl() {
        return getClassLoader0();
    }

    native ClassLoader getClassLoader0();

    public boolean desiredAssertionStatus() {
        if (isArray() || isPrimitive()) {
            return false;
        }
        ClassLoader cl = getClassLoaderImpl();
        if (cl == null) {
            return desiredAssertionStatus0(this);
        }
        Class<?> top = this;
        for (Class<?> c = getDeclaringClass(); c != null; c = c.getDeclaringClass()) {
            top = c;
        }
        return cl.desiredAssertionStatus(top.getName());
    }

    private static native boolean desiredAssertionStatus0(Class<?> clazz);

    public boolean isAnnotation() {
        return (getModifiers0() & ANNOTATION) != 0;
    }

    public boolean isEnum() {
        return (getModifiers0() & ENUM) != 0 && getSuperclass() == Enum.class;
    }

    public boolean isSynthetic() {
        return (getModifiers0() & SYNTHETIC) != 0;
    }

    // getModifiers0 returns the access flags of the class file, with the
    // annotation, enum and synthetic bits getModifiers leaves out.
    private native int getModifiers0();

    // Inner classes, from the InnerClasses and EnclosingMethod attributes.

    // getInnerClassInfo0 returns, if the class's own InnerClasses attribute
    // describes it, {outer class or null, simple name or null}; else null.
    private native Object[] getInnerClassInfo0();

    // getEnclosingMethodInfo0 returns, from the EnclosingMethod attribute,
    // {enclosing class, method name or null, method descriptor or null};
    // else null.
    private native Object[] getEnclosingMethodInfo0();

    private native Class<?>[] getDeclaredClasses0();

    public Class<?> getDeclaringClass() {
        Object[] info = getInnerClassInfo0();
        return info == null ? null : (Class<?>) info[0];
    }

    public Class<?> getEnclosingClass() {
        Object[] em = getEnclosingMethodInfo0();
        if (em != null) {
            return (Class<?>) em[0];
        }
        return getDeclaringClass();
    }

    public Method getEnclosingMethod() {
        Object[] em = getEnclosingMethodInfo0();
        if (em == null || em[1] == null || "<init>".equals(em[1])) {
            return null;
        }
        Class<?> c = (Class<?>) em[0];
        Method[] ms = c.getDeclaredMethods0(false);
        for (int i = 0; i < ms.length; i++) {
            if (ms[i].getName().equals(em[1]) && VM.descriptorOf(ms[i]).equals(em[2])) {
                return ms[i];
            }
        }
        throw new InternalError("Enclosing method not found");
    }

    public Constructor<?> getEnclosingConstructor() {
        Object[] em = getEnclosingMethodInfo0();
        if (em == null || !"<init>".equals(em[1])) {
            return null;
        }
        Class<?> c = (Class<?>) em[0];
        Constructor<?>[] cs = c.getDeclaredConstructors0(false);
        for (int i = 0; i < cs.length; i++) {
            if (VM.descriptorOf(cs[i]).equals(em[2])) {
                return cs[i];
            }
        }
        throw new InternalError("Enclosing constructor not found");
    }

    public boolean isAnonymousClass() {
        Object[] info = getInnerClassInfo0();
        return info != null && info[1] == null;
    }

    public boolean isLocalClass() {
        return getEnclosingMethodInfo0() != null && !isAnonymousClass();
    }

    public boolean isMemberClass() {
        return getEnclosingMethodInfo0() == null && getDeclaringClass() != null;
    }

    public String getSimpleName() {
        if (isArray()) {
            return getComponentType().getSimpleName() + "[]";
        }
        Object[] info = getInnerClassInfo0();
        if (info != null) {
            return info[1] == null ? "" : (String) info[1];
        }
        String n = getName();
        return n.substring(n.lastIndexOf('.') + 1);
    }

    public String getCanonicalName() {
        if (isArray()) {
            String c = getComponentType().getCanonicalName();
            return c == null ? null : c + "[]";
        }
        if (isLocalClass() || isAnonymousClass()) {
            return null;
        }
        Class<?> outer = getDeclaringClass();
        if (outer == null) {
            return getName();
        }
        String o = outer.getCanonicalName();
        return o == null ? null : o + "." + getSimpleName();
    }

    public Class<?>[] getDeclaredClasses() throws SecurityException {
        checkMemberAccess(Member.DECLARED);
        return getDeclaredClasses0();
    }

    public Class<?>[] getClasses() {
        checkMemberAccess(Member.PUBLIC);
        List<Class<?>> list = new ArrayList<Class<?>>();
        for (Class<?> c = this; c != null; c = c.getSuperclass()) {
            Class<?>[] cs = c.getDeclaredClasses0();
            for (int i = 0; i < cs.length; i++) {
                if (Modifier.isPublic(cs[i].getModifiers())) {
                    list.add(cs[i]);
                }
            }
        }
        return list.toArray(new Class<?>[list.size()]);
    }

    // Reflection.

    private interface Member {
        int PUBLIC = java.lang.reflect.Member.PUBLIC;

        int DECLARED = java.lang.reflect.Member.DECLARED;
    }

    private void checkMemberAccess(int which) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkMemberAccess(this, which);
            ClassLoader caller = ClassLoader.getStackClassLoader(2);
            ClassLoader cl = getClassLoaderImpl();
            if (caller != null && caller != cl && !caller.isAncestorOf(cl)) {
                String n = getName();
                int dot = n.lastIndexOf('.');
                if (dot > 0) {
                    sm.checkPackageAccess(n.substring(0, dot));
                }
            }
        }
    }

    private native Field[] getDeclaredFields0(boolean publicOnly);

    private native Method[] getDeclaredMethods0(boolean publicOnly);

    private native Constructor<T>[] getDeclaredConstructors0(boolean publicOnly);

    public Field[] getDeclaredFields() throws SecurityException {
        checkMemberAccess(Member.DECLARED);
        return getDeclaredFields0(false);
    }

    public Method[] getDeclaredMethods() throws SecurityException {
        checkMemberAccess(Member.DECLARED);
        return getDeclaredMethods0(false);
    }

    public Constructor<?>[] getDeclaredConstructors() throws SecurityException {
        checkMemberAccess(Member.DECLARED);
        return getDeclaredConstructors0(false);
    }

    public Constructor<?>[] getConstructors() throws SecurityException {
        checkMemberAccess(Member.PUBLIC);
        return getDeclaredConstructors0(true);
    }

    public Field getDeclaredField(String name) throws NoSuchFieldException, SecurityException {
        checkMemberAccess(Member.DECLARED);
        if (name == null) {
            throw new NullPointerException();
        }
        Field f = findField(getDeclaredFields0(false), name);
        if (f == null) {
            throw new NoSuchFieldException(name);
        }
        return f;
    }

    public Method getDeclaredMethod(String name, Class<?>... parameterTypes)
            throws NoSuchMethodException, SecurityException {
        checkMemberAccess(Member.DECLARED);
        if (name == null) {
            throw new NullPointerException();
        }
        Method m = findMethod(getDeclaredMethods0(false), name, parameterTypes);
        if (m == null) {
            throw new NoSuchMethodException(methodToString(name, parameterTypes));
        }
        return m;
    }

    public Constructor<T> getDeclaredConstructor(Class<?>... parameterTypes)
            throws NoSuchMethodException, SecurityException {
        checkMemberAccess(Member.DECLARED);
        return findConstructor(getDeclaredConstructors0(false), parameterTypes);
    }

    public Constructor<T> getConstructor(Class<?>... parameterTypes) throws NoSuchMethodException,
            SecurityException {
        checkMemberAccess(Member.PUBLIC);
        return findConstructor(getDeclaredConstructors0(true), parameterTypes);
    }

    private Constructor<T> findConstructor(Constructor<T>[] cs, Class<?>[] parameterTypes)
            throws NoSuchMethodException {
        for (int i = 0; i < cs.length; i++) {
            if (sameTypes(cs[i].getParameterTypes(), parameterTypes)) {
                return cs[i];
            }
        }
        throw new NoSuchMethodException(methodToString("<init>", parameterTypes));
    }

    private String methodToString(String name, Class<?>[] types) {
        StringBuilder sb = new StringBuilder(getName()).append('.').append(name).append('(');
        if (types != null) {
            for (int i = 0; i < types.length; i++) {
                if (i > 0) {
                    sb.append(", ");
                }
                sb.append(types[i] == null ? "null" : types[i].getName());
            }
        }
        return sb.append(')').toString();
    }

    private static boolean sameTypes(Class<?>[] a, Class<?>[] b) {
        int bn = b == null ? 0 : b.length;
        if (a.length != bn) {
            return false;
        }
        for (int i = 0; i < bn; i++) {
            if (a[i] != b[i]) {
                return false;
            }
        }
        return true;
    }

    private static Field findField(Field[] fs, String name) {
        for (int i = 0; i < fs.length; i++) {
            if (fs[i].getName().equals(name)) {
                return fs[i];
            }
        }
        return null;
    }

    // findMethod finds the method with the name and parameter types among
    // ms; of several (differing in return type), the one whose return type
    // is most specific.
    private static Method findMethod(Method[] ms, String name, Class<?>[] parameterTypes) {
        Method found = null;
        for (int i = 0; i < ms.length; i++) {
            Method m = ms[i];
            if (m.getName().equals(name) && sameTypes(m.getParameterTypes(), parameterTypes)) {
                if (found == null || found.getReturnType().isAssignableFrom(m.getReturnType())) {
                    found = m;
                }
            }
        }
        return found;
    }

    public Field getField(String name) throws NoSuchFieldException, SecurityException {
        checkMemberAccess(Member.PUBLIC);
        if (name == null) {
            throw new NullPointerException();
        }
        Field f = getPublicField(name);
        if (f == null) {
            throw new NoSuchFieldException(name);
        }
        return f;
    }

    // getPublicField looks for a public field as field resolution does:
    // this class, its superinterfaces, then its superclass.
    private Field getPublicField(String name) {
        Field f = findField(getDeclaredFields0(true), name);
        if (f != null) {
            return f;
        }
        Class<?>[] is = getInterfaces0();
        for (int i = 0; i < is.length; i++) {
            f = is[i].getPublicField(name);
            if (f != null) {
                return f;
            }
        }
        Class<?> s = getSuperclass();
        return s == null ? null : s.getPublicField(name);
    }

    public Field[] getFields() throws SecurityException {
        checkMemberAccess(Member.PUBLIC);
        List<Field> list = new ArrayList<Field>();
        HashMap<Class<?>, Boolean> seen = new HashMap<Class<?>, Boolean>();
        addPublicFields(list, seen);
        return list.toArray(new Field[list.size()]);
    }

    private void addPublicFields(List<Field> list, HashMap<Class<?>, Boolean> seen) {
        if (seen.put(this, Boolean.TRUE) != null) {
            return;
        }
        Field[] fs = getDeclaredFields0(true);
        for (int i = 0; i < fs.length; i++) {
            list.add(fs[i]);
        }
        Class<?>[] is = getInterfaces0();
        for (int i = 0; i < is.length; i++) {
            is[i].addPublicFields(list, seen);
        }
        Class<?> s = getSuperclass();
        if (s != null) {
            s.addPublicFields(list, seen);
        }
    }

    public Method getMethod(String name, Class<?>... parameterTypes) throws NoSuchMethodException,
            SecurityException {
        checkMemberAccess(Member.PUBLIC);
        if (name == null) {
            throw new NullPointerException();
        }
        Method m = getPublicMethod(name, parameterTypes);
        if (m == null) {
            throw new NoSuchMethodException(methodToString(name, parameterTypes));
        }
        return m;
    }

    // getPublicMethod looks in this class and its superclasses, then in the
    // superinterfaces.
    private Method getPublicMethod(String name, Class<?>[] parameterTypes) {
        for (Class<?> c = this; c != null; c = c.getSuperclass()) {
            Method m = findMethod(c.getDeclaredMethods0(true), name, parameterTypes);
            if (m != null) {
                return m;
            }
        }
        for (Class<?> c = this; c != null; c = c.getSuperclass()) {
            Class<?>[] is = c.getInterfaces0();
            for (int i = 0; i < is.length; i++) {
                Method m = is[i].getPublicMethod(name, parameterTypes);
                if (m != null) {
                    return m;
                }
            }
        }
        return null;
    }

    public Method[] getMethods() throws SecurityException {
        checkMemberAccess(Member.PUBLIC);
        // Keyed by name and descriptor, as the JDK does: the first found,
        // from the most derived class, hides the rest; methods differing
        // in return type (as bridges do) are all members.
        LinkedHashMap<String, Method> all = new LinkedHashMap<String, Method>();
        for (Class<?> c = this; c != null; c = c.getSuperclass()) {
            addPublicMethods(all, c.getDeclaredMethods0(true));
        }
        HashMap<Class<?>, Boolean> seen = new HashMap<Class<?>, Boolean>();
        for (Class<?> c = this; c != null; c = c.getSuperclass()) {
            addInterfaceMethods(all, c.getInterfaces0(), seen);
        }
        return all.values().toArray(new Method[all.size()]);
    }

    private static void addInterfaceMethods(Map<String, Method> all, Class<?>[] is, HashMap<Class<?>, Boolean> seen) {
        for (int i = 0; i < is.length; i++) {
            if (seen.put(is[i], Boolean.TRUE) == null) {
                addPublicMethods(all, is[i].getDeclaredMethods0(true));
                addInterfaceMethods(all, is[i].getInterfaces0(), seen);
            }
        }
    }

    private static void addPublicMethods(Map<String, Method> all, Method[] ms) {
        for (int i = 0; i < ms.length; i++) {
            String key = ms[i].getName() + VM.descriptorOf(ms[i]);
            if (!all.containsKey(key)) {
                all.put(key, ms[i]);
            }
        }
    }

    public T newInstance() throws InstantiationException, IllegalAccessException {
        checkMemberAccess(Member.PUBLIC);
        if (isPrimitive() || isArray() || isInterface() || Modifier.isAbstract(getModifiers()) || this == Class.class) {
            throw new InstantiationException(getName());
        }
        Constructor<T> c;
        try {
            c = findConstructor(getDeclaredConstructors0(false), null);
        } catch (NoSuchMethodException e) {
            throw new InstantiationException(getName());
        }
        Class<?> caller = VM.getStackClass(1);
        if (!VM.canAccess(caller, this, c.getModifiers(), null)) {
            throw new IllegalAccessException("Class " + (caller == null ? "" : caller.getName())
                    + " can not access a member of class " + getName() + " with modifiers \""
                    + Modifier.toString(c.getModifiers()) + "\"");
        }
        setAccessible(c);
        try {
            return c.newInstance();
        } catch (IllegalArgumentException e) {
            throw new InternalError(e.toString());
        } catch (InvocationTargetException e) {
            // newInstance passes on what the constructor throws, checked or
            // not.
            throw Class.<RuntimeException>rethrow(e.getCause());
        }
    }

    // setAccessible makes a reflection object this class made accessible,
    // with this class's permission.
    private static void setAccessible(final java.lang.reflect.AccessibleObject o) {
        java.security.AccessController.doPrivileged(new java.security.PrivilegedAction<Object>() {
            public Object run() {
                o.setAccessible(true);
                return null;
            }
        });
    }

    @SuppressWarnings("unchecked")
    private static <E extends Throwable> E rethrow(Throwable t) throws E {
        throw (E) t;
    }

    @SuppressWarnings("unchecked")
    public T[] getEnumConstants() {
        if (!isEnum()) {
            return null;
        }
        T[] values = enumConstants;
        if (values == null) {
            try {
                Method m = getDeclaredMethod0("values");
                setAccessible(m);
                values = (T[]) m.invoke(null);
            } catch (Exception e) {
                return null;
            }
            enumConstants = values;
        }
        return values.clone();
    }

    private Method getDeclaredMethod0(String name) throws NoSuchMethodException {
        Method m = findMethod(getDeclaredMethods0(false), name, null);
        if (m == null || !Modifier.isStatic(m.getModifiers())) {
            throw new NoSuchMethodException(name);
        }
        return m;
    }

    @SuppressWarnings("unchecked")
    public T cast(Object obj) {
        if (obj != null && !isInstance(obj)) {
            throw new ClassCastException("Cannot cast " + obj.getClass().getName() + " to " + getName());
        }
        return (T) obj;
    }

    @SuppressWarnings("unchecked")
    public <U> Class<? extends U> asSubclass(Class<U> clazz) {
        if (clazz.isAssignableFrom(this)) {
            return (Class<? extends U>) this;
        }
        throw new ClassCastException(toString());
    }

    public Package getPackage() {
        if (isArray() || isPrimitive()) {
            return null;
        }
        String n = getName();
        int dot = n.lastIndexOf('.');
        if (dot < 0) {
            return null;
        }
        String p = n.substring(0, dot);
        ClassLoader cl = getClassLoaderImpl();
        return cl == null ? Package.bootPackageNamed(p) : cl.packageFor(p);
    }

    public ProtectionDomain getProtectionDomain() {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("getProtectionDomain"));
        }
        return getPDImpl();
    }

    ProtectionDomain getPDImpl() {
        ProtectionDomain pd = protectionDomain;
        if (pd != null) {
            return pd;
        }
        synchronized (Class.class) {
            if (allPermissions == null) {
                Permissions ps = new Permissions();
                ps.add(new AllPermission());
                allPermissions = new ProtectionDomain(new CodeSource(null, (java.security.cert.Certificate[]) null), ps);
            }
            return allPermissions;
        }
    }

    void setProtectionDomain(ProtectionDomain pd) {
        protectionDomain = pd;
    }

    public Object[] getSigners() {
        Object[] s = getSignersImpl();
        return s == null ? null : s.clone();
    }

    Object[] getSignersImpl() {
        return signers;
    }

    void setSignersImpl(Object[] s) {
        signers = s;
    }

    public URL getResource(String resName) {
        String n = resolveName(resName);
        ClassLoader cl = getClassLoaderImpl();
        return cl == null ? ClassLoader.getSystemResource(n) : cl.getResource(n);
    }

    public InputStream getResourceAsStream(String resName) {
        String n = resolveName(resName);
        ClassLoader cl = getClassLoaderImpl();
        return cl == null ? ClassLoader.getSystemResourceAsStream(n) : cl.getResourceAsStream(n);
    }

    private String resolveName(String n) {
        if (n == null) {
            return n;
        }
        if (n.startsWith("/")) {
            return n.substring(1);
        }
        Class<?> c = this;
        while (c.isArray()) {
            c = c.getComponentType();
        }
        String cn = c.getName();
        int dot = cn.lastIndexOf('.');
        return dot < 0 ? n : cn.substring(0, dot).replace('.', '/') + "/" + n;
    }

    // Generics.

    private native String getGenericSignature0();

    public Type getGenericSuperclass() {
        Class<?> s = getSuperclass();
        if (s == null || isInterface()) {
            return s;
        }
        String sig = getGenericSignature0();
        return sig == null ? s : Generics.classSignature(this, sig).superclass;
    }

    public Type[] getGenericInterfaces() {
        String sig = getGenericSignature0();
        return sig == null ? getInterfaces0() : Generics.classSignature(this, sig).interfaces.clone();
    }

    @SuppressWarnings("unchecked")
    public TypeVariable<Class<T>>[] getTypeParameters() {
        String sig = getGenericSignature0();
        if (sig == null) {
            return new TypeVariable[0];
        }
        return (TypeVariable<Class<T>>[]) Generics.classSignature(this, sig).typeParameters.clone();
    }

    // Annotations.

    private transient Annotation[] declaredAnnotations;

    public Annotation[] getDeclaredAnnotations() {
        Annotation[] as = declaredAnnotations;
        if (as == null) {
            declaredAnnotations = as = Annotations.of(this);
        }
        return as.clone();
    }

    public Annotation[] getAnnotations() {
        Annotation[] own = getDeclaredAnnotations();
        Class<?> s = getSuperclass();
        if (s == null) {
            return own;
        }
        LinkedHashMap<Class<?>, Annotation> all = new LinkedHashMap<Class<?>, Annotation>();
        for (int i = 0; i < own.length; i++) {
            all.put(own[i].annotationType(), own[i]);
        }
        for (; s != null; s = s.getSuperclass()) {
            Annotation[] as = s.getDeclaredAnnotations();
            for (int i = 0; i < as.length; i++) {
                Class<? extends Annotation> t = as[i].annotationType();
                if (!all.containsKey(t) && t.isAnnotationPresent(Inherited.class)) {
                    all.put(t, as[i]);
                }
            }
        }
        return all.values().toArray(new Annotation[all.size()]);
    }

    public <A extends Annotation> A getAnnotation(Class<A> annotationClass) {
        if (annotationClass == null) {
            throw new NullPointerException();
        }
        Annotation[] as = getAnnotations();
        for (int i = 0; i < as.length; i++) {
            if (as[i].annotationType() == annotationClass) {
                return annotationClass.cast(as[i]);
            }
        }
        return null;
    }

    public boolean isAnnotationPresent(Class<? extends Annotation> annotationClass) {
        return getAnnotation(annotationClass) != null;
    }

    public String toString() {
        if (isPrimitive()) {
            return getName();
        }
        return (isInterface() ? "interface " : "class ") + getName();
    }
}
