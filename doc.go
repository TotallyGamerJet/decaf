// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

// Package jvm is a Java Virtual Machine written in Go.
//
// It follows the Java SE 6 edition of The Java Virtual Machine Specification
// and reads class files of versions 45.3 (Java 1.1) through 50.0 (Java 6).
// It uses only the Go standard library: no cgo, no unsafe and no external
// JVM.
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
// The class files under testdata are compiled from the Java sources there by
// testdata/gen.sh, which needs a JDK 8 (named by the JDK8 environment
// variable) or Docker. JDK 8 is the last javac that writes class files older
// than Java 6 and the jsr/ret instructions that compilers of that time used.
package jvm
