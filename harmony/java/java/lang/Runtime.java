// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package java.lang;

import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.StringTokenizer;

/**
 * The application's view of the VM.
 *
 * The VM starts no host processes: exec always fails with an IOException.
 * It loads no native libraries either; the library names that load are
 * those whose natives the VM's embedder provides in Go.
 */
public class Runtime {
    private static final Runtime runtime = new Runtime();

    private Runtime() {
    }

    public static Runtime getRuntime() {
        return runtime;
    }

    public void exit(int code) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkExit(code);
        }
        Shutdown.exit(code);
    }

    public void halt(int code) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkExit(code);
        }
        Shutdown.halt(code);
    }

    public void addShutdownHook(Thread hook) {
        if (hook == null) {
            throw new NullPointerException();
        }
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("shutdownHooks"));
        }
        Shutdown.add(hook);
    }

    public boolean removeShutdownHook(Thread hook) {
        if (hook == null) {
            throw new NullPointerException();
        }
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkPermission(new RuntimePermission("shutdownHooks"));
        }
        return Shutdown.remove(hook);
    }

    public native int availableProcessors();

    public native long freeMemory();

    public native long totalMemory();

    public native long maxMemory();

    public native void gc();

    /** Does nothing: the VM does not run finalizers. */
    public void runFinalization() {
    }

    /** Does nothing: the VM does not run finalizers. */
    @Deprecated
    public static void runFinalizersOnExit(boolean run) {
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkExit(0);
        }
    }

    public void traceInstructions(boolean enable) {
    }

    public void traceMethodCalls(boolean enable) {
    }

    public Process exec(String prog) throws IOException {
        return exec(prog, null, null);
    }

    public Process exec(String prog, String[] envp) throws IOException {
        return exec(prog, envp, null);
    }

    public Process exec(String prog, String[] envp, File directory) throws IOException {
        if (prog == null) {
            throw new NullPointerException();
        }
        if (prog.length() == 0) {
            throw new IllegalArgumentException("Empty command");
        }
        StringTokenizer st = new StringTokenizer(prog);
        String[] progArray = new String[st.countTokens()];
        for (int i = 0; st.hasMoreTokens(); i++) {
            progArray[i] = st.nextToken();
        }
        return exec(progArray, envp, directory);
    }

    public Process exec(String[] progArray) throws IOException {
        return exec(progArray, null, null);
    }

    public Process exec(String[] progArray, String[] envp) throws IOException {
        return exec(progArray, envp, null);
    }

    public Process exec(String[] progArray, String[] envp, File directory) throws IOException {
        if (progArray == null) {
            throw new NullPointerException();
        }
        if (progArray.length == 0) {
            throw new IndexOutOfBoundsException();
        }
        for (int i = 0; i < progArray.length; i++) {
            if (progArray[i] == null) {
                throw new NullPointerException();
            }
        }
        if (envp != null) {
            for (int i = 0; i < envp.length; i++) {
                if (envp[i] == null) {
                    throw new NullPointerException();
                }
            }
        }
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkExec(progArray[0]);
        }
        throw new IOException("Cannot run program \"" + progArray[0] + "\": the VM does not start processes");
    }

    public void load(String pathName) {
        load(pathName, ClassLoader.callerClassLoader());
    }

    void load(String pathName, ClassLoader loader) {
        if (pathName == null) {
            throw new NullPointerException();
        }
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkLink(pathName);
        }
        if (!new File(pathName).isAbsolute()) {
            throw new UnsatisfiedLinkError("Expecting an absolute path of the library: " + pathName);
        }
        throw new UnsatisfiedLinkError("Can't load library: " + pathName + " (the VM loads no native libraries)");
    }

    public void loadLibrary(String libName) {
        loadLibrary(libName, ClassLoader.callerClassLoader());
    }

    void loadLibrary(String libName, ClassLoader loader) {
        if (libName == null) {
            throw new NullPointerException();
        }
        SecurityManager sm = System.getSecurityManager();
        if (sm != null) {
            sm.checkLink(libName);
        }
        if (!builtinLibrary(libName)) {
            throw new UnsatisfiedLinkError("no " + libName + " in java.library.path (the VM loads no native libraries)");
        }
    }

    // builtinLibrary reports whether the natives of the library libName
    // are provided in Go, so that loading it succeeds.
    private static native boolean builtinLibrary(String libName);

    @Deprecated
    public InputStream getLocalizedInputStream(InputStream stream) {
        return stream;
    }

    @Deprecated
    public OutputStream getLocalizedOutputStream(OutputStream stream) {
        return stream;
    }
}
