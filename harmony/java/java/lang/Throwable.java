// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.lang;

import java.io.IOException;
import java.io.ObjectOutputStream;
import java.io.PrintStream;
import java.io.PrintWriter;
import java.io.Serializable;

/**
 * The superclass of every error and exception. The VM records the stack
 * when one is made (fillInStackTrace) and reads detailMessage and cause
 * for the exceptions it reports to Go.
 */
public class Throwable implements Serializable {
    private static final long serialVersionUID = -3042686055658047285L;

    private String detailMessage;

    // cause is this until initCause or a constructor sets it.
    private Throwable cause = this;

    private StackTraceElement[] stackTrace;

    public Throwable() {
        fillInStackTrace();
    }

    public Throwable(String detailMessage) {
        fillInStackTrace();
        this.detailMessage = detailMessage;
    }

    public Throwable(String detailMessage, Throwable throwable) {
        fillInStackTrace();
        this.detailMessage = detailMessage;
        cause = throwable;
    }

    public Throwable(Throwable throwable) {
        fillInStackTrace();
        detailMessage = throwable == null ? null : throwable.toString();
        cause = throwable;
    }

    public native Throwable fillInStackTrace();

    public String getMessage() {
        return detailMessage;
    }

    public String getLocalizedMessage() {
        return getMessage();
    }

    public Throwable getCause() {
        return cause == this ? null : cause;
    }

    public synchronized Throwable initCause(Throwable throwable) {
        if (cause != this) {
            // The messages are those of later Java versions.
            throw new IllegalStateException("Can't overwrite cause with "
                    + (throwable == null ? "a null" : throwable.toString()), this);
        }
        if (throwable == this) {
            throw new IllegalArgumentException("Self-causation not permitted", this);
        }
        cause = throwable;
        return this;
    }

    public StackTraceElement[] getStackTrace() {
        return getInternalStackTrace().clone();
    }

    public void setStackTrace(StackTraceElement[] trace) {
        StackTraceElement[] copy = trace.clone();
        for (int i = 0; i < copy.length; i++) {
            if (copy[i] == null) {
                throw new NullPointerException();
            }
        }
        synchronized (this) {
            stackTrace = copy;
        }
    }

    private synchronized StackTraceElement[] getInternalStackTrace() {
        if (stackTrace == null) {
            int depth = getStackTraceDepth();
            StackTraceElement[] trace = new StackTraceElement[depth];
            for (int i = 0; i < depth; i++) {
                trace[i] = getStackTraceElement(i);
            }
            stackTrace = trace;
        }
        return stackTrace;
    }

    private native int getStackTraceDepth();

    private native StackTraceElement getStackTraceElement(int index);

    public void printStackTrace() {
        printStackTrace(System.err);
    }

    public void printStackTrace(PrintStream err) {
        synchronized (err) {
            err.println(this);
            StackTraceElement[] trace = getInternalStackTrace();
            for (int i = 0; i < trace.length; i++) {
                err.println("\tat " + trace[i]);
            }
            Throwable c = getCause();
            if (c != null) {
                c.printCause(err, null, trace);
            }
        }
    }

    public void printStackTrace(PrintWriter err) {
        synchronized (err) {
            err.println(this);
            StackTraceElement[] trace = getInternalStackTrace();
            for (int i = 0; i < trace.length; i++) {
                err.println("\tat " + trace[i]);
            }
            Throwable c = getCause();
            if (c != null) {
                c.printCause(null, err, trace);
            }
        }
    }

    // printCause prints this throwable as the cause of one whose stack is
    // enclosing, to ps or pw, leaving out the frames the two share.
    private void printCause(PrintStream ps, PrintWriter pw, StackTraceElement[] enclosing) {
        StackTraceElement[] trace = getInternalStackTrace();
        int m = trace.length - 1;
        int n = enclosing.length - 1;
        while (m >= 0 && n >= 0 && trace[m].equals(enclosing[n])) {
            m--;
            n--;
        }
        int common = trace.length - 1 - m;
        println(ps, pw, "Caused by: " + this);
        for (int i = 0; i <= m; i++) {
            println(ps, pw, "\tat " + trace[i]);
        }
        if (common != 0) {
            println(ps, pw, "\t... " + common + " more");
        }
        Throwable c = getCause();
        if (c != null) {
            c.printCause(ps, pw, trace);
        }
    }

    private static void println(PrintStream ps, PrintWriter pw, String s) {
        if (ps != null) {
            ps.println(s);
        } else {
            pw.println(s);
        }
    }

    public String toString() {
        String msg = getLocalizedMessage();
        String name = getClass().getName();
        return msg == null ? name : name + ": " + msg;
    }

    private synchronized void writeObject(ObjectOutputStream s) throws IOException {
        getInternalStackTrace();
        s.defaultWriteObject();
    }
}
