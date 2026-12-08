// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony_test

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/TotallyGamerJet/decaf"
)

// The workloads of testdata/src/bench/Bench.java. Each benchmark calls one
// once with b.N as its repeat count, so ns/op is the time of one repeat.
var benchWorkloads = []string{
	"loop", "calls", "virtual", "iface", "alloc", "sieve",
	"strings", "collections", "regex", "exceptions", "sync",
}

func BenchmarkBench(b *testing.B) {
	vm := newVM(b, decaf.Options{Stdout: io.Discard, Stderr: io.Discard}, os.DirFS("testdata/classes"))
	ctx := context.Background()
	class, err := vm.LoadClass(ctx, "bench.Bench")
	if err != nil {
		b.Fatal(err)
	}
	for _, name := range benchWorkloads {
		b.Run(name, func(b *testing.B) {
			// Warm up: initialize classes and resolve the constant pool.
			if _, err := vm.CallStatic(ctx, class, name, "(I)I", decaf.Int(2)); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			if _, err := vm.CallStatic(ctx, class, name, "(I)I", decaf.Int(int32(b.N))); err != nil {
				b.Fatal(err)
			}
		})
	}
}

// BenchmarkStartup measures making a VM with the class library and running
// a small program on it.
func BenchmarkStartup(b *testing.B) {
	ctx := context.Background()
	classes := os.DirFS("testdata/classes")
	for b.Loop() {
		vm := newVM(b, decaf.Options{Stdout: io.Discard, Stderr: io.Discard}, classes)
		if err := vm.Run(ctx, "bench.Bench", nil); err != nil {
			b.Fatal(err)
		}
		if err := vm.Close(); err != nil {
			b.Fatal(err)
		}
	}
}
