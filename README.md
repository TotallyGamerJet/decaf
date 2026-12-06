# decaf

A Java Virtual Machine in pure Go, to embed in Go programs.

- Java SE 6: class files of versions 45.3 (Java 1.1) through 50.0 (Java 6),
  jsr/ret included, with the type-checking and type-inferring verifiers.
- Go standard library only: no cgo, no `unsafe`, no JNI, no external JVM.
  Runs on macOS, Linux, Windows and js/wasm.
- An interpreter. Java objects are Go values, collected by Go's garbage
  collector; Java threads are goroutines.
- Class paths are `io/fs.FS` values: directories, JARs, embedded files or
  memory. VMs are independent of each other.
- Go calls Java (`LoadClass`, `NewObject`, `CallStatic`, `CallVirtual`) and
  Java calls Go (`RegisterNative`).

Package [`harmony`](harmony) is a Java SE 6 class library for it: a subset
of the Apache Harmony class library with ICU4J 4.8.2 for `java.text`, and
its natives written in Go.

```go
boot, err := harmony.BootClassPath()
if err != nil {
	return err
}
vm, err := decaf.NewVM(decaf.Options{
	BootClassPath: boot,
	ClassPath:     []fs.FS{os.DirFS("classes")},
	Stdout:        os.Stdout,
	Stderr:        os.Stderr,
})
if err != nil {
	return err
}
defer vm.Close()
if err := harmony.Install(vm, harmony.Options{}); err != nil {
	return err
}
return vm.Run(ctx, "com.example.Main", os.Args[1:])
```

Java code sees only what the embedder gives it: the file system in
`harmony.Options.FS`, the VM's standard streams, and no network or
processes. That keeps it away from the host, but it is not a security
sandbox.

## Status

The phases, design and coverage are in [PLAN.md](PLAN.md); the choice of
class library is in [CLASSLIB.md](CLASSLIB.md). The tests need no JDK:
they compare the VM's output with recorded JDK 8 output.

```sh
go test ./...
```

`go generate ./...` rebuilds the embedded class library (from the
sources in [harmony/classlib](harmony/classlib) and
[harmony/java](harmony/java)) and every test fixture with JDK 8: the one
`$JDK8` names, or else in Docker. It needs no network.

## License

Apache License 2.0 ([LICENSE](LICENSE)). The embedded class library is
Apache Harmony (Apache License 2.0, [harmony/LICENSE](harmony/LICENSE),
[harmony/NOTICE](harmony/NOTICE)) and ICU4J (ICU license,
[harmony/ICU-LICENSE.html](harmony/ICU-LICENSE.html)).
