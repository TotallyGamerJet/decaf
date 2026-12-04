# jvm implementation plan

A general-purpose, embeddable Java Virtual Machine in pure Go, following the
Java SE 6 edition of the Java Virtual Machine Specification (JVMS) and
reading class files of versions 45.3 through 50.0. The package imports only
the Go standard library, uses no cgo or `unsafe`, and has no knowledge of
Blu-ray, DVD or any media package. A future `bdj` package will build on it.

This file is the working plan: the design, the phases and their status, and
the coverage matrix. Keep it current when a phase lands.

## Ground rules

- Source of truth: JVMS Java SE 6 (the second edition plus the JSR 202
  changes: StackMapTable and the type-checking verifier). Where later
  editions clarified behavior without changing it (method selection and
  overriding, §5.4.5/§5.4.6 of SE 8), the clarified rule is used and noted.
- Everything in package `jvm`; no subpackages, no imports from this
  repository.
- Apache-2.0, SPDX headers as in the rest of the repository
  (`SPDX-FileCopyrightText: 2026 The Media Authors`).
- Errors are values. Java exceptions travel as Java objects inside the
  interpreter and reach Go as `*Exception`; Go panics are never the Java
  exception mechanism. Malformed input never panics.
- `go test ./jvm/...` needs no JDK, network, discs or external programs.
  OpenJDK and javap are optional oracles enabled by environment variables.

## Design

### Class files (phase 1)

`ParseClassFile` parses and format-checks (JVMS §4.8) a class file into a
`ClassFile`. Known attributes are decoded into typed fields; every attribute,
known or not, is also kept undecoded in `Attributes`. Attributes newer than
the file's version are left undecoded, as §4.7 requires. Counts are checked
against the bytes left before allocating. Strings are modified UTF-8 decoded
into Go strings (WTF-8 for lone surrogates, so names round-trip).

`DecodeInstruction`/`Instructions` decode bytecode; `ClassFile.Disassemble`
prints the format of `javap -c -p` (JDK 8), including generic signatures.

Extensibility: new constant-pool tags are added to `ConstantTag` with the
version that introduced them (`sinceVersion`); new attributes to
`attributeSince` and a decode case; new opcodes to the opcode table with a
version check in `validOpcode`. `MaxMajorVersion` is the single switch for
accepting newer files.

### Values and frames (phase 2)

- `Value` is an untagged slot: `struct{ n int64; r *Object }`. Ints, floats
  (as bits), longs and doubles (as bits) live in `n`; references in `r`.
  Types come from the verifier and descriptors, as in a real JVM.
- Long and double take two local/stack slots, as the JVMS numbers them; the
  value is kept in the first slot and the second is unused. This keeps
  bytecode slot numbers and `max_stack`/`max_locals` meaningful.
- Each Java thread owns a chunked value stack. A frame's locals and operand
  stack are slices of it. Calls between Java methods push a frame and
  continue the same interpreter loop; Go recursion happens only for natives
  calling back into Java and for class initialization.
- Arithmetic is written out per JVMS: `idiv` of MinInt32 by -1, shifts
  masked to 5/6 bits, `f2i`/`d2l` saturating with NaN→0, `fcmpl`/`fcmpg`,
  `frem`/`drem` as C `fmod` (Go's `math.Mod` matches), float results rounded
  to float32 after every operation.

### Objects (phase 3)

- `Object` holds its class, instance fields (`[]Value`, laid out superclass
  first), an `any` for array storage or a native peer, a lazily assigned
  identity hash and a lazily created monitor.
- Arrays keep typed Go slices: `[]int8` (byte and boolean), `[]uint16`,
  `[]int16`, `[]int32`, `[]int64`, `[]float32`, `[]float64`, `[]*Object`.
- Reachability is Go's garbage collector. Weak, soft and phantom references
  need class-library cooperation and are planned for phase 10 using
  `weak.Pointer` and `runtime.AddCleanup`; they are not implied by the GC.
- Identity hash codes come from a per-VM generator, not addresses.
- Allocation limits: a maximum array length and a cumulative allocation
  budget per VM, counted from the sizes of allocated objects. A live-heap
  limit cannot be enforced exactly without our own collector; documented.

### Classes, loading and linking (phases 4-5)

- `Class` is the runtime class: name, defining `*Loader`, superclass,
  interfaces, fields with slot offsets, methods, static values, state
  (loaded, linked, initializing, initialized, erroneous) and a mirror
  `java.lang.Class` object created on demand.
- `Loader` represents a class loader. The bootstrap loader reads
  `Options.BootClassPath`; the application loader reads `Options.ClassPath`
  and delegates to the bootstrap loader first. `VM.NewLoader` makes further
  parent-first loaders over any `fs.FS`. Java subclasses of
  `java.lang.ClassLoader` become loaders whose `loadClass` is called through
  Java, and `defineClass` natives define classes in them. `fs.FS` is the
  extension point for class bytes; no separate interface is needed.
- Class identity is (binary name, defining loader). Each loader records the
  classes it defined and those it initiated. Loader constraints (§5.3.4)
  are checked when fields and methods are resolved across loaders.
- Runtime package = (package name, defining loader), used by access control
  and overriding.
- Resolution is lazy and cached per constant-pool entry with atomic
  pointers; failures are cached too so that later attempts fail the same
  way.
- Method selection for `invokevirtual` follows §5.4.6 with the §5.4.5
  overriding rules (including package-private and transitive overriding),
  cached per receiver class. `invokeinterface` and `invokespecial` (with
  `ACC_SUPER`) follow their SE 6 instruction descriptions.
- Initialization follows the 12-step procedure of §2.17.5 with a
  per-class lock and condition, recording the initializing thread so that
  recursive requests proceed, and marking the class erroneous on failure
  (`ExceptionInInitializerError`, then `NoClassDefFoundError`).

### Verification (phase 5)

- Version 50 with a StackMapTable: the type-checking verifier (§4.11.1 of
  JSR 202), checking each instruction against the recorded frames.
- Version 50 when type checking fails, as HotSpot does for version 50 only:
  fall back to type inference.
- Versions below 50: the type-inference verifier (§4.10.2 of the second
  edition) with data-flow over instructions and the subroutine rules for
  `jsr`/`ret` (§4.8.2, §4.10.2.4): each subroutine's locals are tracked so
  that `ret` merges only what the subroutine touched.
- Structural constraints (§4.8.2) are checked in both: branch targets on
  instruction boundaries, `wide` operands, `invokeinterface` count, constant
  types for `ldc`, `new` not of arrays, `<init>` only via `invokespecial`,
  protected access (§4.10.1.8 / §5.4.4).
- Classes loaded by the bootstrap loader are verified too; the option
  `Options.TrustBootClasses` may skip them for speed.

### Exceptions (phase 6)

- A pending throwable is a `*Object` on the thread. The interpreter looks up
  the current frame's exception table (catch types resolved lazily, matched
  by subclassing), unwinding frames, releasing monitors of synchronized
  methods, until a handler is found or the invocation from Go returns
  `*Exception`.
- VM-created exceptions (`NullPointerException` and friends) are created by
  running their `<init>(String)` constructor from the boot class path.
- Stack traces are recorded by the VM's `Throwable.fillInStackTrace`
  native as Go data on the throwable, available to Java through
  `getStackTrace` natives and to Go through `Exception.StackTrace`.
- Internal failures (cancellation, a missing core class, an exhausted
  instruction budget) are Go errors that unwind Java frames without running
  Java handlers; monitors held by those frames are released.

### Natives (phase 7)

- `VM.RegisterNative(class, name, descriptor, NativeFunc)`, scoped to one
  VM. `NativeFunc` is `func(t *Thread, args []Value) (Value, error)`; for
  instance methods `args[0]` is the receiver. Returning `*Exception` (made
  with `Thread.NewThrowable` and friends) throws into Java; any other error
  aborts the invocation.
- `Thread` offers allocation, field access, string conversion, class
  loading and reentrant method calls back into Java.
- The VM registers its own natives (Object, Class, System, Thread,
  Throwable, Float/Double bits, String.intern, ...) through the same
  registry before user natives, so users can override them.
- An unregistered native throws `UnsatisfiedLinkError` when called.

### Threads (phase 8)

- Every Java thread is a goroutine with its own `Thread`; calls from Go run
  on the caller's goroutine as an attached thread.
- Monitors are implemented with a mutex-protected owner/count and parked
  waiters, not `sync.Mutex`, so that blocking is cancellable and
  interruptible. `wait`/`notify`/`notifyAll` use per-thread park channels.
- Interruption sets a flag and unparks; sleeping, waiting and joining
  threads see it and throw `InterruptedException`.
- The interpreter counts instructions; at safepoints (every few thousand
  instructions and on backward branches) it checks cancellation and the
  instruction budget, and calls `runtime.Gosched` so that busy Java threads
  share the single thread of `js/wasm`.
- Volatile fields and `synchronized` give the happens-before edges of the
  Java Memory Model by using `sync/atomic` loads/stores for volatile fields
  and the monitor mutex for locks. Plain fields of shared objects are
  ordinary memory; Java data races are possible and are reported by the
  race detector only when Go code races, which the VM avoids by storing
  plain field values through atomic operations where needed (decided in
  phase 8 against benchmarks).

### JAR files (phase 9)

`OpenJAR(io.ReaderAt, size, JARLimits)` wraps `archive/zip` as an `fs.FS`
with limits on entries, per-entry and total uncompressed size, and parses
`META-INF/MANIFEST.MF` (`Main-Class`, `Class-Path`). JARs inside class path
entries are opened in memory, never extracted.

### Class library (phase 10)

The VM runs with whatever bootstrap classes the caller supplies. Tests use a
minimal library under `testdata/rt` (Object, String, Class, System,
Throwable and the exceptions the VM throws, Thread, a PrintStream backed by
a native). GNU Classpath and phoneME are evaluated in phase 10 for
completeness, Java ME/BD-J fit, natives needed, licensing (GPL with
classpath exception, GPLv2) and wasm suitability, without vendoring either
until that review is done.

### Public API

```go
vm, err := jvm.New(jvm.Options{BootClassPath: ..., ClassPath: ..., Stdout: os.Stdout})
defer vm.Close()
err = vm.Run(ctx, "HelloWorld", args)               // main + wait for non-daemon threads
c, err := vm.LoadClass(ctx, "pkg/Name")              // application loader
v, err := vm.CallStatic(ctx, c, "name", "(I)I", jvm.Int(1))
obj, err := vm.NewObject(ctx, c, "()V")
v, err = vm.CallVirtual(ctx, obj, "m", "()V")
vm.RegisterNative("pkg/Name", "m", "(I)I", fn)
jar, err := jvm.OpenJAR(r, size, jvm.JARLimits{})
```

## Phases and status

| Phase | Content | Status |
|---|---|---|
| 1 | Class-file parser, constant pool, MUTF-8, descriptors, attributes, decoder, disassembler | done |
| 2 | Values, frames, operand stack, locals, arithmetic, branches, switches, static calls, jsr/ret | pending |
| 3 | Objects, arrays, fields, identity, type checks | pending |
| 4 | Inheritance, interfaces, dispatch, resolution, access control | pending |
| 5 | Loaders, linking, initialization, verification | pending |
| 6 | Exceptions | pending |
| 7 | Natives | pending |
| 8 | Threads and monitors | pending |
| 9 | JAR loading | pending |
| 10 | Class-library evaluation and VM natives | pending |
| 11 | Conformance review, benchmarks, portability | pending |

## Coverage matrix

### Class-file versions

| Version | Java | Parse | Verify | Execute |
|---|---|---|---|---|
| 45.0-45.65535 | 1.0.2/1.1 | yes | inference (phase 5) | phase 2+ |
| 46.0 | 1.2 | yes | inference | phase 2+ |
| 47.0 | 1.3 | yes | inference | phase 2+ |
| 48.0 | 1.4 | yes | inference | phase 2+ |
| 49.0 | 5 | yes | inference | phase 2+ |
| 50.0 | 6 | yes | type checking, inference fallback | phase 2+ |
| 51+ | 7+ | rejected (`VersionError`) | - | - |

### Constant-pool entries

| Tag | Parse | Format check | Runtime |
|---|---|---|---|
| Utf8 (1) | yes | MUTF-8 validity | - |
| Integer (3), Float (4) | yes | - | ldc (phase 2) |
| Long (5), Double (6) | yes, two slots | not in last slot | ldc2_w (phase 2) |
| Class (7) | yes | name or array descriptor | resolution (phase 4) |
| String (8) | yes | Utf8 index | ldc, interning (phase 3) |
| Fieldref (9) | yes | name, descriptor | resolution (phase 4) |
| Methodref (10), InterfaceMethodref (11) | yes | name, descriptor, `<init>` returns void, no `<clinit>` | resolution (phase 4) |
| NameAndType (12) | yes | Utf8 indexes | - |
| MethodHandle (15), MethodType (16), InvokeDynamic (18) | rejected before version 51 | - | out of scope |

### Attributes

| Attribute | Since | Decoded | Used by |
|---|---|---|---|
| ConstantValue | 45 | yes, type checked | preparation (phase 5) |
| Code | 45 | yes | interpreter |
| Exceptions | 45 | yes | reflection (phase 10) |
| SourceFile | 45 | yes | stack traces |
| LineNumberTable | 45 | yes | stack traces |
| LocalVariableTable | 45 | yes, bounds checked | - |
| InnerClasses | 45 | yes | reflection (phase 10) |
| Synthetic, Deprecated | 45 | yes | reflection |
| EnclosingMethod | 49 | yes | reflection |
| Signature | 49 | yes | disassembler, reflection |
| SourceDebugExtension | 49 | yes (raw) | - |
| LocalVariableTypeTable | 49 | yes | - |
| Runtime(In)Visible(Parameter)Annotations, AnnotationDefault | 49 | yes | reflection (phase 10) |
| StackMapTable | 50 | yes | verifier (phase 5) |
| anything else | - | kept raw in `Attributes` | - |

### Instructions

All 201 opcodes defined through version 50 (0x00-0xc9 except 0xba) decode
and disassemble, with `wide`, `tableswitch` and `lookupswitch`. 0xba
(`invokedynamic`, version 51), 0xca (`breakpoint`) and 0xfe/0xff
(`impdep1/2`) are rejected. Execution status is tracked here by phase:

| Group | Opcodes | Execute |
|---|---|---|
| Constants | nop, aconst_null, iconst_*, lconst_*, fconst_*, dconst_*, bipush, sipush, ldc, ldc_w, ldc2_w | phase 2 |
| Loads/stores | ?load, ?load_n, ?store, ?store_n, wide | phase 2 |
| Array loads/stores | ?aload, ?astore | phase 3 |
| Stack | pop, pop2, dup*, swap | phase 2 |
| Arithmetic | ?add ?sub ?mul ?div ?rem ?neg, shifts, and/or/xor, iinc | phase 2 |
| Conversions | i2l ... i2s | phase 2 |
| Comparisons | lcmp, fcmpl/g, dcmpl/g | phase 2 |
| Branches | if*, if_icmp*, if_acmp*, ifnull, ifnonnull, goto, goto_w | phase 2 |
| Subroutines | jsr, jsr_w, ret | phase 2 |
| Switches | tableswitch, lookupswitch | phase 2 |
| Returns | ?return, return | phase 2 |
| Fields | getstatic, putstatic, getfield, putfield | phases 3-4 |
| Invocation | invokestatic | phase 2 |
| Invocation | invokevirtual, invokespecial, invokeinterface | phase 4 |
| Objects | new, newarray, anewarray, multianewarray, arraylength, checkcast, instanceof | phase 3 |
| Exceptions | athrow | phase 6 |
| Monitors | monitorenter, monitorexit | phase 8 |

### Verification rules, runtime semantics, natives, class library

Filled in as phases 2-10 land.

## Testing

- `testdata/src`: Java sources of fixtures; `testdata/rt`: the minimal
  class library (phase 2 on).
- `testdata/gen.sh` regenerates every compiled fixture with JDK 8 (via
  Docker if `JDK8` is not set): `classes/` (version 50), `classes-old/`
  (45.3-49, with jsr/ret), `javap/` (disassembly oracle output).
- Optional oracles: `JAVAP` (a javap binary, compared with the
  disassembler), `JAVA` (a java binary, compared with program output, from
  phase 2).
- Fuzz targets: class files, constant pools, MUTF-8, descriptors and
  signatures, bytecode decoding; verification and JAR loading to come.
- Platforms: `go test` natively on darwin/arm64, cross-compiled and
  executed with `go_js_wasm_exec` (Node) for js/wasm, cross-compiled for
  linux/amd64, linux/arm64, windows/amd64 and darwin/amd64 (run under the
  Parallels VMs or Docker where available).

## Remaining work

Phases 2-11 as listed above.
