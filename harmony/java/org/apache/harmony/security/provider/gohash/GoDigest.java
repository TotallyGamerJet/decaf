// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package org.apache.harmony.security.provider.gohash;

import java.security.DigestException;
import java.security.MessageDigestSpi;

/**
 * A message digest computed by Go's hash implementation of the algorithm,
 * which the native methods keep with the object. The nested classes are
 * what GoHashProvider registers.
 */
public abstract class GoDigest extends MessageDigestSpi implements Cloneable {
    private final int length;

    GoDigest(String algorithm) {
        length = init(algorithm);
    }

    /** Starts a hash of the algorithm, returning its digest length. */
    private native int init(String algorithm);

    private native void update(byte[] input, int offset, int len);

    /** Writes the digest to buf at offset and resets the hash. */
    private native void finish(byte[] buf, int offset);

    private native void reset();

    /** Makes this object's hash a copy of the state of from's. */
    private native void copy(GoDigest from);

    protected int engineGetDigestLength() {
        return length;
    }

    protected void engineUpdate(byte input) {
        update(new byte[] { input }, 0, 1);
    }

    protected void engineUpdate(byte[] input, int offset, int len) {
        if (input == null) {
            throw new NullPointerException();
        }
        if (offset < 0 || len < 0 || offset > input.length - len) {
            throw new IllegalArgumentException();
        }
        update(input, offset, len);
    }

    protected byte[] engineDigest() {
        byte[] d = new byte[length];
        finish(d, 0);
        return d;
    }

    protected int engineDigest(byte[] buf, int offset, int len) throws DigestException {
        if (buf == null) {
            throw new IllegalArgumentException("No output buffer given");
        }
        if (len < length || offset < 0 || offset > buf.length - length) {
            throw new DigestException("partial digests not returned");
        }
        finish(buf, offset);
        return length;
    }

    protected void engineReset() {
        reset();
    }

    public Object clone() throws CloneNotSupportedException {
        GoDigest d = (GoDigest) super.clone();
        d.copy(this);
        return d;
    }

    public static final class MD5 extends GoDigest {
        public MD5() {
            super("MD5");
        }
    }

    public static final class SHA1 extends GoDigest {
        public SHA1() {
            super("SHA-1");
        }
    }

    public static final class SHA224 extends GoDigest {
        public SHA224() {
            super("SHA-224");
        }
    }

    public static final class SHA256 extends GoDigest {
        public SHA256() {
            super("SHA-256");
        }
    }

    public static final class SHA384 extends GoDigest {
        public SHA384() {
            super("SHA-384");
        }
    }

    public static final class SHA512 extends GoDigest {
        public SHA512() {
            super("SHA-512");
        }
    }
}
