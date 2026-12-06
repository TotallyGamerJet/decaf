// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang.reflect;

import java.lang.annotation.Annotation;

import org.apache.harmony.kernel.vm.VM;

/**
 * The superclass of Field, Method and Constructor: whether Java language
 * access checks are suppressed.
 */
public class AccessibleObject implements AnnotatedElement {
    private static final ReflectPermission suppressAccessChecks = new ReflectPermission("suppressAccessChecks");

    boolean flag;

    // The caller of the last successful access check, so that a repeated
    // use is not checked again.
    private volatile Class<?> checked;

    protected AccessibleObject() {
    }

    public boolean isAccessible() {
        return flag;
    }

    public void setAccessible(boolean flag) throws SecurityException {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(suppressAccessChecks);
        }
        setAccessible0(this, flag);
    }

    public static void setAccessible(AccessibleObject[] objects, boolean flag) throws SecurityException {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(suppressAccessChecks);
        }
        for (int i = 0; i < objects.length; i++) {
            setAccessible0(objects[i], flag);
        }
    }

    private static void setAccessible0(AccessibleObject o, boolean flag) {
        if (flag && o instanceof Constructor<?> && ((Constructor<?>) o).getDeclaringClass() == Class.class) {
            throw new SecurityException("Can not make a java.lang.Class constructor accessible");
        }
        o.flag = flag;
    }

    // checkAccess throws IllegalAccessException unless the class of the
    // method depth frames up from checkAccess's caller may use the member
    // on target, by the language's rules, or the member is accessible.
    final void checkAccess(Class<?> declaring, int modifiers, Object target, int depth)
            throws IllegalAccessException {
        if (flag) {
            return;
        }
        Class<?> caller = VM.getStackClass(depth + 1);
        // A protected instance member's check depends on the target too.
        boolean cache = !(Modifier.isProtected(modifiers) && target != null);
        if (cache && checked == caller && caller != null) {
            return;
        }
        if (!VM.canAccess(caller, declaring, modifiers, target)) {
            throw new IllegalAccessException("Class " + (caller == null ? "" : caller.getName())
                    + " can not access a member of class " + declaring.getName() + " with modifiers \""
                    + Modifier.toString(modifiers & (Modifier.PUBLIC | Modifier.PROTECTED | Modifier.PRIVATE
                            | Modifier.STATIC | Modifier.FINAL)) + "\"");
        }
        if (cache) {
            checked = caller;
        }
    }

    public <T extends Annotation> T getAnnotation(Class<T> annotationType) {
        if (annotationType == null) {
            throw new NullPointerException();
        }
        Annotation[] as = getDeclaredAnnotations();
        for (int i = 0; i < as.length; i++) {
            if (as[i].annotationType() == annotationType) {
                return annotationType.cast(as[i]);
            }
        }
        return null;
    }

    public boolean isAnnotationPresent(Class<? extends Annotation> annotationType) {
        return getAnnotation(annotationType) != null;
    }

    public Annotation[] getAnnotations() {
        return getDeclaredAnnotations();
    }

    public Annotation[] getDeclaredAnnotations() {
        return new Annotation[0];
    }
}
