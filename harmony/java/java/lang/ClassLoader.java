// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

import java.io.IOException;
import java.io.InputStream;
import java.net.URL;
import java.nio.ByteBuffer;
import java.security.ProtectionDomain;
import java.util.Collections;
import java.util.Enumeration;
import java.util.HashMap;
import java.util.Map;
import java.util.Vector;

import org.apache.harmony.kernel.vm.VM;

/**
 * Loads classes. The bootstrap loader is null; the application loader and
 * the other loaders made in Go are instances of a final subclass the VM
 * defines, which it allocates without running a constructor, so every
 * field but parent is set lazily.
 */
public abstract class ClassLoader {
    private ClassLoader parent;

    // Packages defined by this loader, by name.
    private HashMap<String, Package> packages;

    // Assertion status: null until set; the maps are guarded by this.
    private Boolean defaultAssertionStatus;

    private Map<String, Boolean> packageAssertionStatus;

    private Map<String, Boolean> classAssertionStatus;

    protected ClassLoader() {
        this(getSystemClassLoader(), true);
    }

    protected ClassLoader(ClassLoader parentLoader) {
        this(parentLoader, true);
    }

    private ClassLoader(ClassLoader parentLoader, boolean check) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkCreateClassLoader();
        }
        parent = parentLoader;
    }

    public static ClassLoader getSystemClassLoader() {
        ClassLoader cl = getSystemClassLoader0();
        SecurityManager sm = System.getSecurityManager();
        if (sm != null && cl != null) {
            ClassLoader caller = callerClassLoader();
            if (caller != null && caller != cl && !caller.isAncestorOf(cl)) {
                sm.checkPermission(new RuntimePermission("getClassLoader"));
            }
        }
        return cl;
    }

    public static URL getSystemResource(String resName) {
        ClassLoader cl = getSystemClassLoader0();
        return cl == null ? bootResource(resName) : cl.getResource(resName);
    }

    public static Enumeration<URL> getSystemResources(String resName) throws IOException {
        ClassLoader cl = getSystemClassLoader0();
        return cl == null ? bootResources(resName) : cl.getResources(resName);
    }

    public static InputStream getSystemResourceAsStream(String resName) {
        URL url = getSystemResource(resName);
        if (url == null) {
            return null;
        }
        try {
            return url.openStream();
        } catch (IOException e) {
            return null;
        }
    }

    public Class<?> loadClass(String className) throws ClassNotFoundException {
        return loadClass(className, false);
    }

    protected synchronized Class<?> loadClass(String className, boolean resolve) throws ClassNotFoundException {
        Class<?> c = findLoadedClass(className);
        if (c == null) {
            try {
                if (parent != null) {
                    c = parent.loadClass(className, false);
                } else if (className != null && className.indexOf('/') < 0) {
                    c = findBootstrapClass(className);
                }
            } catch (ClassNotFoundException e) {
                // Not found by the parent: look here.
            }
            if (c == null) {
                c = findClass(className);
            }
        }
        if (resolve) {
            resolveClass(c);
        }
        return c;
    }

    protected Class<?> findClass(String className) throws ClassNotFoundException {
        throw new ClassNotFoundException(className);
    }

    @Deprecated
    protected final Class<?> defineClass(byte[] classRep, int offset, int length) throws ClassFormatError {
        return defineClass(null, classRep, offset, length, null);
    }

    protected final Class<?> defineClass(String className, byte[] classRep, int offset, int length)
            throws ClassFormatError {
        return defineClass(className, classRep, offset, length, null);
    }

    protected final Class<?> defineClass(String className, byte[] classRep, int offset, int length,
            ProtectionDomain protectionDomain) throws ClassFormatError {
        checkName(className);
        Class<?> c = defineClass1(className, classRep, offset, length, protectionDomain, null);
        c.setProtectionDomain(protectionDomain);
        return c;
    }

    protected final Class<?> defineClass(String name, ByteBuffer b, ProtectionDomain protectionDomain)
            throws ClassFormatError {
        int len = b.remaining();
        byte[] bytes = new byte[len];
        b.get(bytes);
        return defineClass(name, bytes, 0, len, protectionDomain);
    }

    private static void checkName(String name) {
        if (name == null) {
            return;
        }
        if (name.indexOf('/') >= 0 || name.startsWith("[")) {
            throw new NoClassDefFoundError("IllegalName: " + name);
        }
        if (name.startsWith("java.")) {
            throw new SecurityException("Prohibited package name: " + name.substring(0, name.lastIndexOf('.')));
        }
    }

    protected final void resolveClass(Class<?> clazz) {
        if (clazz == null) {
            throw new NullPointerException();
        }
        resolveClass0(clazz);
    }

    protected final Class<?> findSystemClass(String className) throws ClassNotFoundException {
        ClassLoader cl = getSystemClassLoader0();
        if (cl == null) {
            Class<?> c = className == null || className.indexOf('/') >= 0 ? null : findBootstrapClass0(className);
            if (c == null) {
                throw new ClassNotFoundException(className);
            }
            return c;
        }
        return cl.loadClass(className);
    }

    protected final Class<?> findLoadedClass(String className) {
        if (className == null || className.indexOf('/') >= 0) {
            return null;
        }
        return findLoadedClass0(className);
    }

    public final ClassLoader getParent() {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null && parent != null) {
            ClassLoader caller = callerClassLoader();
            if (caller != null && caller != parent && !caller.isAncestorOf(parent)) {
                sm.checkPermission(new RuntimePermission("getClassLoader"));
            }
        }
        return parent;
    }

    public URL getResource(String resName) {
        URL url = parent == null ? bootResource(resName) : parent.getResource(resName);
        return url != null ? url : findResource(resName);
    }

    public Enumeration<URL> getResources(String resName) throws IOException {
        Enumeration<URL> first = parent == null ? bootResources(resName) : parent.getResources(resName);
        Enumeration<URL> own = findResources(resName);
        Vector<URL> all = new Vector<URL>();
        while (first.hasMoreElements()) {
            all.add(first.nextElement());
        }
        while (own != null && own.hasMoreElements()) {
            all.add(own.nextElement());
        }
        return all.elements();
    }

    public InputStream getResourceAsStream(String resName) {
        URL url = getResource(resName);
        if (url == null) {
            return null;
        }
        try {
            return url.openStream();
        } catch (IOException e) {
            return null;
        }
    }

    protected URL findResource(String resName) {
        return null;
    }

    protected Enumeration<URL> findResources(String resName) throws IOException {
        return Collections.enumeration(Collections.<URL>emptyList());
    }

    static URL bootResource(String name) {
        return VM.bootResource(name);
    }

    static Enumeration<URL> bootResources(String name) {
        URL url = VM.bootResource(name);
        Vector<URL> v = new Vector<URL>(1);
        if (url != null) {
            v.add(url);
        }
        return v.elements();
    }

    protected String findLibrary(String libName) {
        return null;
    }

    protected Package definePackage(String name, String specTitle, String specVersion, String specVendor,
            String implTitle, String implVersion, String implVendor, URL sealBase)
            throws IllegalArgumentException {
        synchronized (this) {
            if (packages == null) {
                packages = new HashMap<String, Package>();
            }
            if (packages.containsKey(name)) {
                throw new IllegalArgumentException("Package " + name + " already defined");
            }
            Package p = new Package(name, specTitle, specVersion, specVendor, implTitle, implVersion,
                    implVendor, sealBase);
            p.setLoader(this);
            packages.put(name, p);
            return p;
        }
    }

    protected Package getPackage(String name) {
        Package p = parent == null ? Package.bootPackage(name) : parent.getPackage(name);
        if (p != null) {
            return p;
        }
        synchronized (this) {
            return packages == null ? null : packages.get(name);
        }
    }

    protected Package[] getPackages() {
        HashMap<String, Package> all = new HashMap<String, Package>();
        Package[] inherited = parent == null ? Package.bootPackages() : parent.getPackages();
        for (int i = 0; i < inherited.length; i++) {
            all.put(inherited[i].getName(), inherited[i]);
        }
        synchronized (this) {
            if (packages != null) {
                for (Package p : packages.values()) {
                    if (!all.containsKey(p.getName())) {
                        all.put(p.getName(), p);
                    }
                }
            }
        }
        return all.values().toArray(new Package[all.size()]);
    }

    // packageFor returns the package of a class this loader defined,
    // defining an empty one the first time, as for classes loaded without
    // a manifest.
    Package packageFor(String name) {
        Package p = getPackage(name);
        if (p != null) {
            return p;
        }
        synchronized (this) {
            if (packages == null) {
                packages = new HashMap<String, Package>();
            }
            p = packages.get(name);
            if (p == null) {
                p = new Package(name, null, null, null, null, null, null, null);
                p.setLoader(this);
                packages.put(name, p);
            }
            return p;
        }
    }

    final Object[] getSigners(Class<?> c) {
        return c.getSignersImpl();
    }

    protected final void setSigners(Class<?> c, Object[] signers) {
        c.setSignersImpl(signers);
    }

    final boolean isSystemClassLoader() {
        return this == getSystemClassLoader0();
    }

    // isAncestorOf reports whether this loader is child or an ancestor of
    // it.
    final boolean isAncestorOf(ClassLoader child) {
        for (ClassLoader cl = child; cl != null; cl = cl.parent) {
            if (cl == this) {
                return true;
            }
        }
        return false;
    }

    // getStackClassLoader returns the loader of the class of the method
    // depth frames up from the caller of this method (0 is the caller).
    static ClassLoader getStackClassLoader(int depth) {
        Class<?> c = VM.getStackClass(depth + 1);
        return c == null ? null : c.getClassLoaderImpl();
    }

    // callerClassLoader returns the loader of the class whose method
    // called the method that called this one.
    static ClassLoader callerClassLoader() {
        Class<?> c = VM.getStackClass(2);
        return c == null ? null : c.getClassLoaderImpl();
    }

    static void loadLibraryWithClassLoader(String libName, ClassLoader loader) {
        Runtime.getRuntime().loadLibrary(libName, loader);
    }

    public void setDefaultAssertionStatus(boolean enable) {
        synchronized (this) {
            defaultAssertionStatus = Boolean.valueOf(enable);
        }
    }

    public void setPackageAssertionStatus(String pname, boolean enable) {
        synchronized (this) {
            if (packageAssertionStatus == null) {
                packageAssertionStatus = new HashMap<String, Boolean>();
            }
            packageAssertionStatus.put(pname, Boolean.valueOf(enable));
        }
    }

    public void setClassAssertionStatus(String cname, boolean enable) {
        synchronized (this) {
            if (classAssertionStatus == null) {
                classAssertionStatus = new HashMap<String, Boolean>();
            }
            classAssertionStatus.put(cname, Boolean.valueOf(enable));
        }
    }

    public void clearAssertionStatus() {
        synchronized (this) {
            defaultAssertionStatus = Boolean.FALSE;
            packageAssertionStatus = null;
            classAssertionStatus = null;
        }
    }

    // desiredAssertionStatus is Class.desiredAssertionStatus for a class
    // this loader defined: the class's setting, else its package's or an
    // enclosing package's, else the default.
    synchronized boolean desiredAssertionStatus(String className) {
        if (classAssertionStatus != null) {
            Boolean b = classAssertionStatus.get(className);
            if (b != null) {
                return b.booleanValue();
            }
        }
        if (packageAssertionStatus != null) {
            String p = className;
            int dot;
            while ((dot = p.lastIndexOf('.')) >= 0) {
                p = p.substring(0, dot);
                Boolean b = packageAssertionStatus.get(p);
                if (b != null) {
                    return b.booleanValue();
                }
            }
            Boolean b = packageAssertionStatus.get(null);
            if (b != null) {
                return b.booleanValue();
            }
        }
        return defaultAssertionStatus != null && defaultAssertionStatus.booleanValue();
    }

    // Bootstrap classes, for findSystemClass when there is no system
    // loader.
    private static Class<?> findBootstrapClass0(String name) {
        return VM.findBootstrapClass(name);
    }

    private native Class<?> defineClass1(String name, byte[] b, int off, int len, ProtectionDomain pd, String source);

    private native void resolveClass0(Class<?> c);

    private native Class<?> findBootstrapClass(String name);

    private native Class<?> findLoadedClass0(String name);

    private static native ClassLoader getSystemClassLoader0();
}
