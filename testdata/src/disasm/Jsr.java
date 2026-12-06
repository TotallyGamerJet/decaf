// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package disasm;

// Jsr is compiled for an old class-file version so that javac writes
// finally blocks as jsr/ret subroutines.
public class Jsr {
    static int f(int x) {
        try {
            if (x > 5) return x;
            x++;
        } finally {
            x *= 2;
        }
        return x;
    }

    static synchronized int g(Object o) {
        synchronized (o) {
            try {
                return o.hashCode();
            } finally {
                o.toString();
            }
        }
    }
}
