// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf_test

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"

	"github.com/TotallyGamerJet/decaf"
)

// The examples run on the minimal class library the tests use. A real
// program would put a Java class library on the boot class path instead.
func classLibrary() []fs.FS { return []fs.FS{os.DirFS("testdata/classes-rt")} }

func closeVM(vm *decaf.VM) {
	if err := vm.Close(); err != nil {
		log.Fatal(err)
	}
}

// Run a Java program's main method, with its output going to the
// program's standard output.
func ExampleVM_Run() {
	vm, err := decaf.NewVM(decaf.Options{
		BootClassPath: classLibrary(),
		ClassPath:     []fs.FS{os.DirFS("testdata/classes")},
		Stdout:        os.Stdout,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer closeVM(vm)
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

// Make a Java object and call its methods from Go.
func ExampleVM_CallVirtual() {
	vm, err := decaf.NewVM(decaf.Options{BootClassPath: classLibrary()})
	if err != nil {
		log.Fatal(err)
	}
	defer closeVM(vm)
	ctx := context.Background()
	sbClass, err := vm.LoadClass(ctx, "java.lang.StringBuilder")
	if err != nil {
		log.Fatal(err)
	}
	sb, err := vm.NewObject(ctx, sbClass, "()V")
	if err != nil {
		log.Fatal(err)
	}
	s, err := vm.NewString(ctx, "answer: ")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := vm.CallVirtual(ctx, sb, "append", "(Ljava/lang/String;)Ljava/lang/StringBuilder;", decaf.Ref(s)); err != nil {
		log.Fatal(err)
	}
	if _, err := vm.CallVirtual(ctx, sb, "append", "(I)Ljava/lang/StringBuilder;", decaf.Int(42)); err != nil {
		log.Fatal(err)
	}
	v, err := vm.CallVirtual(ctx, sb, "toString", "()Ljava/lang/String;")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(vm.GoString(v.Ref()))

	// Java exceptions come back as *decaf.Exception.
	_, err = vm.CallVirtual(ctx, sb, "charAt", "(I)C", decaf.Int(100))
	fmt.Println(err)
	// Output:
	// answer: 42
	// java.lang.StringIndexOutOfBoundsException: String index out of range: 100
}

// Implement a Java native method in Go. The test class library declares
// Double.toString native and leaves it to the embedder.
func ExampleVM_RegisterNative() {
	vm, err := decaf.NewVM(decaf.Options{BootClassPath: classLibrary()})
	if err != nil {
		log.Fatal(err)
	}
	defer closeVM(vm)
	err = vm.RegisterNative("java/lang/Double", "toString", "(D)Ljava/lang/String;",
		func(t *decaf.Thread, args []decaf.Value) (decaf.Value, error) {
			s, err := t.NewString(fmt.Sprintf("%.2f", args[0].Double()))
			return decaf.Ref(s), err
		})
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	c, err := vm.LoadClass(ctx, "java.lang.String")
	if err != nil {
		log.Fatal(err)
	}
	v, err := vm.CallStatic(ctx, c, "valueOf", "(D)Ljava/lang/String;", decaf.Double(3.14159))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(vm.GoString(v.Ref()))
	// Output: 3.14
}

// Run an application packaged as a JAR, as java -jar does: the class path
// is the JAR and what its manifest's Class-Path names, and the manifest
// names the main class.
func ExampleJARClassPath() {
	classPath, jar, err := decaf.JARClassPath(os.DirFS("testdata/jars"), "app.jar", decaf.JARLimits{})
	if err != nil {
		log.Fatal(err)
	}
	vm, err := decaf.NewVM(decaf.Options{
		BootClassPath: classLibrary(),
		ClassPath:     classPath,
		Stdout:        os.Stdout,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer closeVM(vm)
	if err := vm.Run(context.Background(), jar.MainClass(), nil); err != nil {
		log.Fatal(err)
	}
	// Output:
	// Hello from a library, 0 args
	// same loader: true
}
