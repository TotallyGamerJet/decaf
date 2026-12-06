// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package org.apache.harmony.security.provider.gohash;

import java.security.AccessController;
import java.security.PrivilegedAction;
import java.security.Provider;

/**
 * The message digests of Go's standard library: MD5, SHA-1, SHA-224,
 * SHA-256, SHA-384 and SHA-512, under the names and aliases the JDK uses.
 */
public final class GoHashProvider extends Provider {
    private static final long serialVersionUID = 1L;

    private static final String[][] DIGESTS = {
        // name, class, aliases (including OIDs)
        { "MD5", "MD5", "1.2.840.113549.2.5" },
        { "SHA-1", "SHA1", "SHA1", "SHA", "1.3.14.3.2.26" },
        { "SHA-224", "SHA224", "2.16.840.1.101.3.4.2.4" },
        { "SHA-256", "SHA256", "2.16.840.1.101.3.4.2.1" },
        { "SHA-384", "SHA384", "2.16.840.1.101.3.4.2.2" },
        { "SHA-512", "SHA512", "2.16.840.1.101.3.4.2.3" },
    };

    public GoHashProvider() {
        super("GoHash", 1.0, "Message digests of the Go standard library");
        AccessController.doPrivileged(new PrivilegedAction<Void>() {
            public Void run() {
                for (String[] d : DIGESTS) {
                    put("MessageDigest." + d[0], GoDigest.class.getName() + "$" + d[1]);
                    put("MessageDigest." + d[0] + " ImplementedIn", "Software");
                    for (int i = 2; i < d.length; i++) {
                        put("Alg.Alias.MessageDigest." + d[i], d[0]);
                        if (Character.isDigit(d[i].charAt(0))) {
                            put("Alg.Alias.MessageDigest.OID." + d[i], d[0]);
                        }
                    }
                }
                return null;
            }
        });
    }
}
