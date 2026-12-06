// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package harmony_test

import (
	"context"
	"io/fs"
	"log"
	"os"

	"codeberg.org/totallygamerjet/media/jvm"
	"codeberg.org/totallygamerjet/media/jvm/harmony"
)

// Run a program on the class library, with a directory it may change as
// its file system.
func ExampleInstall() {
	boot, err := harmony.BootClassPath()
	if err != nil {
		log.Fatal(err)
	}
	vm, err := jvm.NewVM(jvm.Options{
		BootClassPath: boot,
		ClassPath:     []fs.FS{os.DirFS("../testdata/classes")},
		Stdout:        os.Stdout,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := vm.Close(); err != nil {
			log.Fatal(err)
		}
	}()
	dir, err := os.MkdirTemp("", "harmony")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // best effort
	root, err := os.OpenRoot(dir)
	if err != nil {
		log.Fatal(err)
	}
	defer root.Close() //nolint:errcheck // read-only use after the run
	if err := harmony.Install(vm, harmony.Options{FS: harmony.RootFS(root)}); err != nil {
		log.Fatal(err)
	}
	if err := vm.Run(context.Background(), "run.Hello", []string{"from", "Go"}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// Hello, world!
	// 2 args
	// 0: from
	// 1: Go
	// héllo 世界 😀
}
