// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

import java.io.BufferedInputStream;
import java.io.BufferedOutputStream;
import java.io.FileDescriptor;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.PrintStream;
import java.nio.channels.Channel;
import java.nio.channels.spi.SelectorProvider;
import java.security.Policy;
import java.util.Collections;
import java.util.Map;
import java.util.Properties;
import java.util.PropertyPermission;

/**
 * The standard streams, system properties and other services of the VM.
 *
 * System properties start from the library's defaults, then those the VM
 * reports (its own and the embedder's Options.Properties), which win. The
 * environment seen through getenv is empty: the VM does not expose the
 * host's.
 */
public final class System {
    public static final InputStream in;

    public static final PrintStream out;

    public static final PrintStream err;

    private static Properties systemProperties;

    private static volatile SecurityManager security;

    static {
        systemProperties = initProperties();
        in = new BufferedInputStream(new FileInputStream(FileDescriptor.in));
        out = newPrintStream(FileDescriptor.out, "sun.stdout.encoding");
        err = newPrintStream(FileDescriptor.err, "sun.stderr.encoding");
    }

    private System() {
    }

    // newPrintStream makes System.out or System.err as the JDK does: a
    // small buffer flushed on every write, in the encoding the property
    // encodingProperty names if it is set and supported.
    private static PrintStream newPrintStream(FileDescriptor fd, String encodingProperty) {
        BufferedOutputStream bos = new BufferedOutputStream(new FileOutputStream(fd), 128);
        String enc = systemProperties.getProperty(encodingProperty);
        if (enc != null) {
            try {
                return new PrintStream(bos, true, enc);
            } catch (java.io.UnsupportedEncodingException e) {
                // Fall back to the default encoding.
            }
        }
        return new PrintStream(bos, true);
    }

    private static Properties initProperties() {
        Properties p = new Properties();
        p.put("java.version", "1.6.0");
        p.put("java.vendor", "The Media Authors");
        p.put("java.vendor.url", "https://codeberg.org/totallygamerjet/media");
        p.put("java.class.version", "50.0");
        p.put("java.specification.version", "1.6");
        p.put("java.specification.vendor", "Sun Microsystems Inc.");
        p.put("java.specification.name", "Java Platform API Specification");
        p.put("java.vm.specification.version", "1.0");
        p.put("java.vm.specification.vendor", "Sun Microsystems Inc.");
        p.put("java.vm.specification.name", "Java Virtual Machine Specification");
        p.put("java.runtime.name", "Apache Harmony class library on the media jvm package");
        p.put("java.runtime.version", "1.6.0");
        p.put("java.home", "/");
        p.put("java.class.path", "");
        p.put("java.library.path", "");
        p.put("java.io.tmpdir", "/tmp");
        p.put("java.ext.dirs", "");
        p.put("file.separator", "/");
        p.put("path.separator", ":");
        p.put("line.separator", "\n");
        p.put("file.encoding", "UTF-8");
        p.put("user.name", "");
        p.put("user.home", "/");
        p.put("user.dir", "/");
        p.put("user.language", "en");
        p.put("user.country", "US");
        p.put("user.timezone", "");
        String[] list = getPropertyList();
        for (int i = 0; i + 1 < list.length; i += 2) {
            p.put(list[i], list[i + 1]);
        }
        return p;
    }

    // getPropertyList returns the properties the VM sets, as name, value
    // pairs.
    private static native String[] getPropertyList();

    public static void setIn(InputStream newIn) {
        checkIO();
        setIn0(newIn);
    }

    public static void setOut(PrintStream newOut) {
        checkIO();
        setOut0(newOut);
    }

    public static void setErr(PrintStream newErr) {
        checkIO();
        setErr0(newErr);
    }

    private static void checkIO() {
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("setIO"));
        }
    }

    private static native void setIn0(InputStream in);

    private static native void setOut0(PrintStream out);

    private static native void setErr0(PrintStream err);

    public static native void arraycopy(Object src, int srcPos, Object dest, int destPos, int length);

    public static native long currentTimeMillis();

    public static native long nanoTime();

    public static native int identityHashCode(Object anObject);

    public static void exit(int code) {
        Runtime.getRuntime().exit(code);
    }

    public static void gc() {
        Runtime.getRuntime().gc();
    }

    public static String getenv(String name) {
        if (name == null) {
            throw new NullPointerException();
        }
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("getenv." + name));
        }
        return null;
    }

    public static Map<String, String> getenv() {
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("getenv.*"));
        }
        return Collections.emptyMap();
    }

    public static Channel inheritedChannel() throws IOException {
        return SelectorProvider.provider().inheritedChannel();
    }

    public static Properties getProperties() {
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPropertiesAccess();
        }
        return systemProperties;
    }

    static Properties internalGetProperties() {
        return systemProperties;
    }

    public static String getProperty(String prop) {
        return getProperty(prop, null);
    }

    public static String getProperty(String prop, String defaultValue) {
        checkKey(prop);
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPropertyAccess(prop);
        }
        return systemProperties.getProperty(prop, defaultValue);
    }

    public static String setProperty(String prop, String value) {
        checkKey(prop);
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPermission(new PropertyPermission(prop, "write"));
        }
        return (String) systemProperties.setProperty(prop, value);
    }

    public static String clearProperty(String key) {
        checkKey(key);
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPermission(new PropertyPermission(key, "write"));
        }
        return (String) systemProperties.remove(key);
    }

    private static void checkKey(String key) {
        if (key == null) {
            throw new NullPointerException("key can't be null");
        }
        if (key.length() == 0) {
            throw new IllegalArgumentException("key can't be empty");
        }
    }

    public static void setProperties(Properties p) {
        SecurityManager sm = security;
        if (sm != null) {
            sm.checkPropertiesAccess();
        }
        systemProperties = p == null ? initProperties() : p;
    }

    public static SecurityManager getSecurityManager() {
        return security;
    }

    public static void setSecurityManager(SecurityManager sm) {
        if (sm != null) {
            // Load the policy before the manager is in place, so that
            // loading it is not itself checked.
            Policy.getPolicy();
        }
        SecurityManager old = security;
        if (old != null) {
            old.checkPermission(new RuntimePermission("setSecurityManager"));
        }
        security = sm;
    }

    public static void load(String pathName) {
        Runtime.getRuntime().load(pathName, ClassLoader.callerClassLoader());
    }

    public static void loadLibrary(String libName) {
        Runtime.getRuntime().loadLibrary(libName, ClassLoader.callerClassLoader());
    }

    public static String mapLibraryName(String userLibName) {
        if (userLibName == null) {
            throw new NullPointerException();
        }
        String os = getProperty("os.name", "");
        if (os.startsWith("Windows")) {
            return userLibName + ".dll";
        }
        if (os.startsWith("Mac")) {
            return "lib" + userLibName + ".dylib";
        }
        return "lib" + userLibName + ".so";
    }

    public static void runFinalization() {
        Runtime.getRuntime().runFinalization();
    }

    @Deprecated
    public static void runFinalizersOnExit(boolean flag) {
        Runtime.runFinalizersOnExit(flag);
    }
}
