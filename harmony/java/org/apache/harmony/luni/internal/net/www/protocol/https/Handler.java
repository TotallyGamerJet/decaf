// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package org.apache.harmony.luni.internal.net.www.protocol.https;

import java.io.IOException;
import java.net.Proxy;
import java.net.URL;
import java.net.URLConnection;
import java.net.URLStreamHandler;

/**
 * The handler of https: URLs. They parse and compare as usual, but the VM
 * has no network access, so connecting fails.
 */
public class Handler extends URLStreamHandler {
    protected URLConnection openConnection(URL u) throws IOException {
        throw new IOException("network access is not supported: " + u);
    }

    protected URLConnection openConnection(URL u, Proxy proxy) throws IOException {
        if (u == null || proxy == null) {
            throw new IllegalArgumentException();
        }
        return openConnection(u);
    }

    protected int getDefaultPort() {
        return 443;
    }
}
