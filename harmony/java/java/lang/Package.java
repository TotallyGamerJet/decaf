// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

import java.lang.annotation.Annotation;
import java.lang.reflect.AnnotatedElement;
import java.net.URL;
import java.util.HashMap;

import org.apache.harmony.kernel.vm.VM;

/**
 * A package's name and version information. The bootstrap loader's
 * packages are those of the classes it has loaded, without version
 * information.
 */
public class Package implements AnnotatedElement {
    private static final HashMap<String, Package> bootPackages = new HashMap<String, Package>();

    private final String name;

    private final String specTitle, specVersion, specVendor;

    private final String implTitle, implVersion, implVendor;

    private final URL sealBase;

    // The class loader of the package's classes; null for the bootstrap
    // loader's, and set when the package-info class is first wanted.
    private ClassLoader loader;

    Package(String name, String specTitle, String specVersion, String specVendor, String implTitle,
            String implVersion, String implVendor, URL sealBase) {
        this.name = name;
        this.specTitle = specTitle;
        this.specVersion = specVersion;
        this.specVendor = specVendor;
        this.implTitle = implTitle;
        this.implVersion = implVersion;
        this.implVendor = implVendor;
        this.sealBase = sealBase;
    }

    // bootPackage returns the bootstrap loader's package name, or null if
    // it has loaded no class of it.
    static Package bootPackage(String name) {
        synchronized (bootPackages) {
            Package p = bootPackages.get(name);
            if (p != null) {
                return p;
            }
        }
        String[] names = VM.bootPackageNames();
        for (int i = 0; i < names.length; i++) {
            if (names[i].equals(name)) {
                return bootPackageNamed(name);
            }
        }
        return null;
    }

    static Package[] bootPackages() {
        String[] names = VM.bootPackageNames();
        Package[] ps = new Package[names.length];
        for (int i = 0; i < names.length; i++) {
            ps[i] = bootPackageNamed(names[i]);
        }
        return ps;
    }

    static Package bootPackageNamed(String name) {
        synchronized (bootPackages) {
            Package p = bootPackages.get(name);
            if (p == null) {
                p = new Package(name, null, null, null, null, null, null, null);
                bootPackages.put(name, p);
            }
            return p;
        }
    }

    void setLoader(ClassLoader cl) {
        loader = cl;
    }

    public static Package getPackage(String packageName) {
        ClassLoader cl = ClassLoader.callerClassLoader();
        return cl == null ? bootPackage(packageName) : cl.getPackage(packageName);
    }

    public static Package[] getPackages() {
        ClassLoader cl = ClassLoader.callerClassLoader();
        return cl == null ? bootPackages() : cl.getPackages();
    }

    public String getName() {
        return name;
    }

    public String getSpecificationTitle() {
        return specTitle;
    }

    public String getSpecificationVersion() {
        return specVersion;
    }

    public String getSpecificationVendor() {
        return specVendor;
    }

    public String getImplementationTitle() {
        return implTitle;
    }

    public String getImplementationVersion() {
        return implVersion;
    }

    public String getImplementationVendor() {
        return implVendor;
    }

    public boolean isSealed() {
        return sealBase != null;
    }

    public boolean isSealed(URL url) {
        return sealBase != null && sealBase.sameFile(url);
    }

    public boolean isCompatibleWith(String version) throws NumberFormatException {
        if (specVersion == null || specVersion.length() == 0) {
            throw new NumberFormatException("Empty version");
        }
        int[] want = parseVersion(version);
        int[] have = parseVersion(specVersion);
        for (int i = 0; i < Math.max(want.length, have.length); i++) {
            int w = i < want.length ? want[i] : 0;
            int h = i < have.length ? have[i] : 0;
            if (h != w) {
                return h > w;
            }
        }
        return true;
    }

    private static int[] parseVersion(String v) {
        String[] parts = v.split("\\.", -1);
        int[] n = new int[parts.length];
        for (int i = 0; i < parts.length; i++) {
            n[i] = Integer.parseInt(parts[i]);
            if (n[i] < 0) {
                throw new NumberFormatException(v);
            }
        }
        return n;
    }

    private Class<?> packageInfo() {
        try {
            return Class.forName(name + ".package-info", false, loader);
        } catch (ClassNotFoundException e) {
            return null;
        }
    }

    public <A extends Annotation> A getAnnotation(Class<A> annotationType) {
        Class<?> c = packageInfo();
        return c == null ? null : c.getAnnotation(annotationType);
    }

    public Annotation[] getAnnotations() {
        return getDeclaredAnnotations();
    }

    public Annotation[] getDeclaredAnnotations() {
        Class<?> c = packageInfo();
        return c == null ? new Annotation[0] : c.getDeclaredAnnotations();
    }

    public boolean isAnnotationPresent(Class<? extends Annotation> annotationType) {
        return getAnnotation(annotationType) != null;
    }

    public int hashCode() {
        return name.hashCode();
    }

    public String toString() {
        return "package " + name
                + (specTitle != null ? ", " + specTitle : "")
                + (specVersion != null ? ", version " + specVersion : "");
    }
}
