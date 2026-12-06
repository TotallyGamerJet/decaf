// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import "github.com/TotallyGamerJet/decaf"

// registerNoSockets provides OSNetworkSystem's natives: the VM opens no
// sockets, so each throws noNet, except initialization, which succeeds,
// and the host lookups, which find nothing.
func registerNoSockets(reg func(class, name, desc string, fn decaf.NativeFunc), noNet decaf.NativeFunc) {
	const osn = "org/apache/harmony/luni/platform/OSNetworkSystem"
	noHost := func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Value{}, t.Throw("java/net/UnknownHostException", "the VM does not resolve host names")
	}
	for _, n := range [][2]string{
		{"accept", "(Ljava/io/FileDescriptor;Ljava/net/SocketImpl;Ljava/io/FileDescriptor;I)V"},
		{"acceptStreamSocket", "(Ljava/io/FileDescriptor;Ljava/net/SocketImpl;Ljava/io/FileDescriptor;I)V"},
		{"availableStream", "(Ljava/io/FileDescriptor;)I"},
		{"bind", "(Ljava/io/FileDescriptor;Ljava/net/InetAddress;I)V"},
		{"connect", "(Ljava/io/FileDescriptor;ILjava/net/InetAddress;I)I"},
		{"connectDatagram", "(Ljava/io/FileDescriptor;IILjava/net/InetAddress;)V"},
		{"connectStreamWithTimeoutSocket", "(Ljava/io/FileDescriptor;IIILjava/net/InetAddress;)V"},
		{"connectWithTimeout", "(Ljava/io/FileDescriptor;IILjava/net/InetAddress;IILjava/lang/Long;)I"},
		{"createDatagramSocket", "(Ljava/io/FileDescriptor;Z)V"},
		{"createServerStreamSocket", "(Ljava/io/FileDescriptor;Z)V"},
		{"createStreamSocket", "(Ljava/io/FileDescriptor;Z)V"},
		{"disconnectDatagram", "(Ljava/io/FileDescriptor;)V"},
		{"getHostByAddr", "([B)Ljava/net/InetAddress;"},
		{"getHostByName", "(Ljava/lang/String;Z)Ljava/net/InetAddress;"},
		{"getSocketFlags", "()I"},
		{"getSocketLocalAddress", "(Ljava/io/FileDescriptor;Z)Ljava/net/InetAddress;"},
		{"getSocketLocalPort", "(Ljava/io/FileDescriptor;Z)I"},
		{"getSocketOption", "(Ljava/io/FileDescriptor;I)Ljava/lang/Object;"},
		{"inheritedChannel", "()Ljava/nio/channels/Channel;"},
		{"isReachableByICMPImpl", "(Ljava/net/InetAddress;Ljava/net/InetAddress;II)I"},
		{"listenStreamSocket", "(Ljava/io/FileDescriptor;I)V"},
		{"oneTimeInitializationImpl", "(Z)V"},
		{"peekDatagram", "(Ljava/io/FileDescriptor;Ljava/net/InetAddress;I)I"},
		{"read", "(Ljava/io/FileDescriptor;[BIII)I"},
		{"readDirect", "(Ljava/io/FileDescriptor;JII)I"},
		{"receiveDatagram", "(Ljava/io/FileDescriptor;Ljava/net/DatagramPacket;[BIIIZ)I"},
		{"receiveDatagramDirect", "(Ljava/io/FileDescriptor;Ljava/net/DatagramPacket;JIIIZ)I"},
		{"receiveStream", "(Ljava/io/FileDescriptor;[BIII)I"},
		{"recvConnectedDatagram", "(Ljava/io/FileDescriptor;Ljava/net/DatagramPacket;[BIIIZ)I"},
		{"recvConnectedDatagramDirect", "(Ljava/io/FileDescriptor;Ljava/net/DatagramPacket;JIIIZ)I"},
		{"selectImpl", "([Ljava/io/FileDescriptor;[Ljava/io/FileDescriptor;II[IJ)I"},
		{"sendConnectedDatagram", "(Ljava/io/FileDescriptor;[BIIZ)I"},
		{"sendConnectedDatagramDirect", "(Ljava/io/FileDescriptor;JIIZ)I"},
		{"sendDatagram", "(Ljava/io/FileDescriptor;[BIIIZILjava/net/InetAddress;)I"},
		{"sendDatagram2", "(Ljava/io/FileDescriptor;[BIIILjava/net/InetAddress;)I"},
		{"sendDatagramDirect", "(Ljava/io/FileDescriptor;JIIIZILjava/net/InetAddress;)I"},
		{"sendUrgentData", "(Ljava/io/FileDescriptor;B)V"},
		{"setInetAddress", "(Ljava/net/InetAddress;[B)V"},
		{"setNonBlocking", "(Ljava/io/FileDescriptor;Z)V"},
		{"setSocketOption", "(Ljava/io/FileDescriptor;ILjava/lang/Object;)V"},
		{"shutdownInput", "(Ljava/io/FileDescriptor;)V"},
		{"shutdownOutput", "(Ljava/io/FileDescriptor;)V"},
		{"socketClose", "(Ljava/io/FileDescriptor;)V"},
		{"supportsUrgentData", "(Ljava/io/FileDescriptor;)Z"},
		{"write", "(Ljava/io/FileDescriptor;[BII)I"},
		{"writeDirect", "(Ljava/io/FileDescriptor;JI)I"},
		{"writev", "(Ljava/io/FileDescriptor;[Ljava/lang/Object;[I[II)J"},
	} {
		fn := noNet
		switch n[0] {
		case "oneTimeInitializationImpl":
			fn = func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Value{}, nil }
		case "getHostByName", "getHostByAddr":
			fn = noHost
		}
		reg(osn, n[0], n[1], fn)
	}
}
