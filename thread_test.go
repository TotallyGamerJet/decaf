// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

// TestContendStress runs the thread-heavy test program in several VMs at
// once, so that the race detector and the js/wasm scheduler see many Java
// threads contending on monitors.
func TestContendStress(t *testing.T) {
	want, _, _ := program{expected: "testdata/expected/run.Contend"}.want(t)
	n := 6
	if testing.Short() {
		n = 2
	}
	var wg sync.WaitGroup
	outs := make([]bytes.Buffer, n)
	errs := make([]error, n)
	for i := range n {
		vm := newTestVM(t, Options{Stdout: &outs[i], Stderr: &outs[i]}, os.DirFS("testdata/classes"))
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			errs[i] = vm.Run(ctx, "run.Contend", nil)
		})
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("run %d: %v", i, errs[i])
		}
		if got := outs[i].String(); got != want {
			t.Fatalf("run %d output:\n%s\nwant:\n%s", i, got, want)
		}
	}
}

// TestConcurrentCalls calls synchronized Java methods on one object from
// many goroutines at once, each call on a thread of its own.
func TestConcurrentCalls(t *testing.T) {
	ctx := context.Background()
	vm := newTestVM(t, Options{}, os.DirFS("testdata/classes"))
	c, err := vm.LoadClass(ctx, "run.Contend$Counter")
	if err != nil {
		t.Fatal(err)
	}
	counter, err := vm.NewObject(ctx, c, "()V")
	if err != nil {
		t.Fatal(err)
	}
	const workers, calls = 32, 500
	var wg sync.WaitGroup
	errs := make([]error, workers)
	for i := range workers {
		wg.Go(func() {
			for range calls {
				if _, err := vm.CallVirtual(ctx, counter, "add", "(I)V", Int(1)); err != nil {
					errs[i] = err
					return
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	v, err := vm.CallVirtual(ctx, counter, "get", "()J")
	if err != nil {
		t.Fatal(err)
	}
	if v.Long() != workers*calls {
		t.Fatalf("count %d, want %d", v.Long(), workers*calls)
	}
}
