// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Package harmony is a Java SE 6 class library for the decaf package: a
// subset of the Apache Harmony class library (the java6 branch) with ICU4J
// 4.8.2, compiled to Java 6 class files and embedded, and the natives its
// classes need, written in Go.
//
// Put [BootClassPath] on a VM's boot class path and call [Install] before
// running Java code:
//
//	boot, err := harmony.BootClassPath()
//	...
//	vm, err := decaf.NewVM(decaf.Options{BootClassPath: boot, ClassPath: app, Stdout: os.Stdout})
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
//     decaf.Options.Properties say otherwise.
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
// The Unicode data is that of Unicode 6.0 (ICU4J 4.8.2's), where JDK 8
// has 6.2; Character.isLowerCase and isUpperCase follow Java 7 and later
// in counting the Other_Lowercase and Other_Uppercase properties. Locale,
// Currency and TimeZone display names are English, whatever the locale.
// Time zones are those of Go's time package: the host's tz database
// where it has one, else the copy built into Go (time/tzdata), so offsets
// can differ from a JDK's with older or newer data. As in JDK 8, a local
// time that such a zone's clocks show twice is taken as standard time,
// and one they skip with the offset before the change.
//
// java.lang and java.util do not use ICU4J, so a VM can leave icu4j.jar
// off its boot class path if its Java code uses no java.text, no
// java.util.Formatter (String.format, printf) or Scanner, no
// Date.toLocaleString and no java.net.IDN.
//
// Where Harmony deviated from the specification or from later Java
// versions in ways programs notice, its source is changed, with a
// "Modified for decaf" note: see the classlib directory, which holds the
// Harmony and ICU4J sources the library is built from. The tests run the same programs on this library and on JDK 8
// and compare their output.
//
// # Regenerating
//
// "go generate ./harmony" rebuilds harmony.jar, icu4j.jar and tables.go
// from the sources in the classlib directory and the kernel classes in
// the java directory, written for this VM (internal/genlib), then
// the test programs and their expected output (internal/gentestdata),
// with a JDK 8 named by the JDK8 environment variable or in Docker.
//
// # License
//
// Apache Harmony is under the Apache License 2.0 (LICENSE, NOTICE) and
// ICU4J under the ICU license (ICU-LICENSE.html, ICU-UNICODE-LICENSE.txt);
// these files must accompany copies of the embedded archives.
package harmony
