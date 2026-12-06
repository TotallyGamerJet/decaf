// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

// Package harmony is a Java SE 6 class library for the jvm package: a
// subset of the Apache Harmony class library (the java6 branch) with ICU4J
// 4.8.2, compiled to Java 6 class files and embedded, and the natives its
// classes need, written in Go.
//
// Put [BootClassPath] on a VM's boot class path and call [Install] before
// running Java code:
//
//	boot, err := harmony.BootClassPath()
//	...
//	vm, err := jvm.NewVM(jvm.Options{BootClassPath: boot, ClassPath: app, Stdout: os.Stdout})
//	...
//	err = harmony.Install(vm, harmony.Options{FS: harmony.RootFS(root)})
//	...
//	err = vm.Run(ctx, "com.example.Main", args)
//
// # What Java code can reach
//
// Java code sees no part of the host but what the embedder gives it:
//
//   - Files are those of [Options.FS]; absolute Java paths start at its
//     root and relative ones at the root too (user.dir is "/"). With no
//     file system Java code has no files; with an fs.FS that is not a
//     [WritableFS] it can only read them.
//   - Standard input, output and error are the VM's.
//   - There is no network: sockets fail with SocketException, host names
//     other than literal addresses and localhost do not resolve, and
//     http: and https: URLs parse but cannot connect.
//   - Processes cannot be started, and the environment is empty.
//   - The default time zone is GMT and the default locale en_US, unless
//     the user.timezone, user.language and user.country properties of
//     jvm.Options.Properties say otherwise.
//   - Direct buffers and memory-mapped files live in a simulated native
//     memory of at most [Options.MaxNativeMemory] bytes; a mapping is a
//     copy of the file, written back when it is forced or unmapped.
//
// This keeps Java code away from the host; it is not a security sandbox.
// Java code can still use all the CPU time and memory the VM's limits
// allow, and the class library's own permission checks are only as
// strong as its implementation.
//
// # Differences from the JDK
//
// The library is Harmony's, not Sun's, so behavior the Java SE 6
// specification leaves open can differ from a JDK: exception messages,
// the toString of some classes, hash iteration orders, and the output of
// java.text (ICU's formatting data rather than the JDK's). Math and
// StrictMath both give the results of fdlibm, as StrictMath must.
// Message digests are MD5, SHA-1 and SHA-2 from Go's standard library;
// there are no ciphers, MACs or signature algorithms beyond Harmony's
// SHA1withDSA.
//
// Where Harmony deviated from the specification or from later Java
// versions in ways programs notice, it is patched: see the patches
// directory. The tests run the same programs on this library and on JDK 8
// and compare their output.
//
// # Regenerating
//
// gen.sh rebuilds harmony.jar and icu4j.jar from the pinned upstream
// sources, the kernel classes in the java directory (written for this VM)
// and the patches, with JDK 8 in Docker. testdata/gen.sh rebuilds the test
// programs and their expected output.
//
// # License
//
// Apache Harmony is under the Apache License 2.0 (LICENSE, NOTICE) and
// ICU4J under the ICU license (ICU-LICENSE.html, ICU-UNICODE-LICENSE.txt);
// these files must accompany copies of the embedded archives.
package harmony
