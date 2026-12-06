// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

// harmony.jar, icu4j.jar and tables.go come from the sources in classlib
// and java, then the test fixtures in testdata from the new jars, all with
// JDK 8, from $JDK8 or in Docker; see internal/jdk.
//go:generate go run ./internal/genlib
//go:generate go run ./internal/gentestdata
