// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package org.apache.harmony.luni.internal.net.www.protocol.jvm;

import java.io.ByteArrayInputStream;
import java.io.FileNotFoundException;
import java.io.IOException;
import java.io.InputStream;
import java.net.URL;
import java.net.URLConnection;
import java.net.URLStreamHandler;

import org.apache.harmony.kernel.vm.VM;

/**
 * The jvm: URLs of resources of the class loaders the VM provides, as
 * jvm://loader/path: the bootstrap loader's ("boot") and those made in Go.
 */
public class Handler extends URLStreamHandler {
    protected URLConnection openConnection(URL u) throws IOException {
        return new Connection(u);
    }

    static final class Connection extends URLConnection {
        private byte[] data;

        Connection(URL u) {
            super(u);
        }

        public void connect() throws IOException {
            if (connected) {
                return;
            }
            String path = url.getPath();
            if (path.startsWith("/")) {
                path = path.substring(1);
            }
            byte[] b = VM.readResource(url.getHost(), path);
            if (b == null) {
                throw new FileNotFoundException(url.toString());
            }
            data = b;
            connected = true;
        }

        public InputStream getInputStream() throws IOException {
            connect();
            return new ByteArrayInputStream(data);
        }

        public int getContentLength() {
            try {
                connect();
            } catch (IOException e) {
                return -1;
            }
            return data.length;
        }

        public String getContentType() {
            return guessContentTypeFromName(url.getFile());
        }
    }
}
