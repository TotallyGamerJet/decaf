// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Package decaf is a Java Virtual Machine written in Go.
//
// It follows the Java SE 6 edition of The Java Virtual Machine Specification
// and reads class files of versions 45.3 (Java 1.1) through 50.0 (Java 6).
// It uses only the Go standard library: no cgo, no unsafe and no external
// JVM.
//
// # Running Java
//
// A [VM] is made with [NewVM] from [Options]: the boot class path, which
// must hold a Java class library (java/lang/Object and the classes the VM
// needs), the application class path, the standard streams and [Limits].
// Package [github.com/TotallyGamerJet/decaf/harmony] is such a
// library, with its natives.
// Class paths are [io/fs.FS] values, so classes can come from a directory,
// an embedded file system or memory. VMs are independent of each other: each
// has its own loaders, classes, heap, threads and natives.
//
// [VM.Run] runs a program's main method and waits for its other non-daemon
// threads. [VM.LoadClass], [VM.NewObject], [VM.CallStatic],
// [VM.CallVirtual], [Object.Get], [Object.Set] and the rest call Java code
// and use Java objects from Go; [Value] carries Java values. A Java
// exception that reaches Go is an [*Exception], with the Java stack trace.
// [VM.Do] runs a Go function on a Java thread for longer sequences of calls.
//
// Java objects are Go values, collected by Go's garbage collector. Java
// threads are goroutines.
//
// # Class loaders and JARs
//
// The bootstrap loader reads Options.BootClassPath and the application
// loader Options.ClassPath. [VM.NewLoader] makes more loaders over other
// file systems, and [Loader.DefineClass] defines classes from bytes. Java
// code can subclass java.lang.ClassLoader; it sees the loaders made in Go
// as ClassLoader objects it can delegate to.
//
// [OpenJAR] and [ReadJAR] open a JAR as an [io/fs.FS] for a class path,
// with its [Manifest]; [JARClassPath] also follows the manifest's
// Class-Path attribute within one file system, as java -jar does.
// [JARLimits] bound the archive's size, entries and uncompressed size, so
// that a crafted archive cannot make the VM inflate more than they allow.
//
// # Natives
//
// [VM.RegisterNative] implements a Java native method in Go, for one VM.
// Natives get a [*Thread], through which they can call back into Java, make
// objects and throw exceptions. The VM registers the natives of the core
// classes it needs (Object, Class, System, Thread, Throwable and others,
// under their OpenJDK 6 names) the same way, so an embedder can replace
// them. Calling a native method with no implementation throws
// UnsatisfiedLinkError.
//
// # Limits and cancellation
//
// Cancelling the context of a call, or closing the VM, stops the Java code
// it runs, including blocked threads, without running Java handlers or
// finally blocks; the call returns the context's error or [ErrClosed].
// [Limits] bound the stack depth, instructions, threads, array lengths,
// total allocation and loaded classes. Running out of stack or memory is a
// StackOverflowError or OutOfMemoryError in Java; an exhausted instruction
// budget stops the thread with [ErrInstructionLimit].
//
// # Security
//
// Java code has no access to the host's files, network or processes except
// through natives the embedder registers: the VM's own natives give it only
// the three standard streams of [Options]. Java code cannot end the host
// process: System.exit ends only the program that [VM.Run] is running, or
// the call from Go that made it, with the threads they started, and is
// reported as [*ExitError]. The VM does not panic on malformed class files
// and recovers from internal failures as Go errors. Every class is
// verified when it is linked, by type checking against its StackMapTable
// (version 50, falling back to type inference as HotSpot does) or by type
// inference (older versions), so invalid bytecode fails with a
// java.lang.VerifyError before it runs.
//
// This is not a sandbox for hostile code. The limits on memory are counts of
// what Java code allocates, not of what is live; a native that blocks
// without watching [Thread.Done] cannot be stopped; there is no Java
// SecurityManager; and the interpreter has not been audited against
// hostile input beyond fuzzing.
//
// # Class files
//
// [ParseClassFile] parses and format-checks a class file. The result gives
// the constant pool, fields, methods and attributes, with the attributes the
// specification defines decoded. [DecodeInstruction] and [Instructions]
// decode bytecode, and [ClassFile.Disassemble] prints a class in the format
// of the JDK's "javap -c -p".
//
// # Test fixtures
//
// The tests run on a minimal class library, testdata/rt, written for them;
// it is not a usable Java library. The class files under testdata are
// compiled from the Java sources there by internal/gentestdata ("go
// generate ."), which needs a JDK 8 (named by the JDK8 environment
// variable) or Docker. JDK 8 is the last javac that writes class files
// older than Java 6 and the jsr/ret instructions that compilers of that
// time used. It also records what the JDK's java command prints for each
// test program, in testdata/expected, which the tests compare the VM's
// output with. The JARs
// in testdata/jars are built from those class files by the tests themselves
// ("go test -run TestJARFixtures -update").
package decaf
