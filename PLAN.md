# decaf implementation plan

A general-purpose, embeddable Java Virtual Machine in pure Go, following the
Java SE 6 edition of the Java Virtual Machine Specification (JVMS) and
reading class files of versions 45.3 through 50.0. The package imports only
the Go standard library, uses no cgo or `unsafe`, and has no knowledge of
Blu-ray, DVD or any media format. It began as package `decaf` of
codeberg.org/totallygamerjet/media, and a future BD-J (`bdj`) package
there will build on it.

This file is the working plan: the design, the phases and their status, and
the coverage matrix. Keep it current when a phase lands.

## Ground rules

- Source of truth: JVMS Java SE 6 (the second edition plus the JSR 202
  changes: StackMapTable and the type-checking verifier). Where later
  editions clarified behavior without changing it (method selection and
  overriding, §5.4.5/§5.4.6 of SE 8), the clarified rule is used and noted.
- The VM is package `decaf`, the module's root. The one subpackage,
  `harmony`, is the class library (phase 10); it uses only `decaf`'s
  exported API, and `decaf` does not import it. Both use only the
  standard library.
- Apache-2.0, SPDX headers as in the rest of the repository
  (`SPDX-FileCopyrightText: 2026 The Decaf Authors`).
- Errors are values. Java exceptions travel as Java objects inside the
  interpreter and reach Go as `*Exception`; Go panics are never the Java
  exception mechanism. Malformed input never panics.
- `go test ./...` needs no JDK, network, discs or external programs.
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
- Java code sees a Go loader (application or `NewLoader`) as an instance
  of `decaf.GoClassLoader`, a final subclass of `java.lang.ClassLoader` that
  the VM writes as a class file and defines with the bootstrap loader the
  first time Java asks (`Class.getClassLoader`,
  `ClassLoader.getSystemClassLoader`). Its `loadClass(String, boolean)` is
  a native that loads with the Go loader, and its `parent` field holds the
  parent's object, so Java loaders can delegate to Go loaders. The
  bootstrap loader is null, as in the JDK.
- A Java loader's `defineClass` inside its own `loadClass` completes the
  load the VM is waiting for; a second definition of a name is a
  LinkageError. Class.forName and `loadClass` rethrow the
  ClassNotFoundException of a Java loader; resolution wraps it in a
  NoClassDefFoundError.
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
- Static constraints (§4.8.1) are checked for every version before either
  verifier runs (`verify.go`, done): the code decodes, branch, switch and
  handler targets are instruction boundaries, lookupswitch keys are sorted,
  local indexes are below `max_locals`, constant-pool operands have the
  right tags (`ldc` of a class only from version 49), `invokeinterface`
  counts match, `<init>` only via `invokespecial`, no `<clinit>` calls,
  `new` not of arrays, `newarray` types and `multianewarray` dimensions.
- Structural constraints (§4.8.2), checked by the two verifiers: operand
  types, stack depth within `max_stack`, uninitialized objects,
  protected access (§4.10.1.8 / §5.4.4), returns matching the descriptor.
- Classes loaded by the bootstrap loader are verified too.
- Done (`vtypes.go`, `typecheck.go`, `verifyflow.go`): one transfer
  function serves both verifiers. long and double take [long, top] slot
  pairs; interfaces are treated as Object for assignability, as the JVMS
  allows; arrays are assignable to Object, Cloneable and Serializable.
  Inference tracks, per `jsr` target, the locals the subroutine stores to;
  at `ret` those come from the subroutine and the rest from the `jsr`
  site, and a subroutine that calls itself is rejected. Errors are
  `VerifyError` naming the class, method and bytecode offset.

### Exceptions (phase 6)

- A pending throwable is a `*Object` on the thread. The interpreter looks up
  the current frame's exception table (catch types resolved lazily, matched
  by subclassing), unwinding frames, releasing monitors of synchronized
  methods, until a handler is found or the invocation from Go returns
  `*Exception`.
- Catch types are resolved through the constant pool, with access checks,
  when an exception reaches the handler. A failure replaces the exception
  and the search restarts at that handler's pc, as in HotSpot (bugs
  4307310 and 4546590); the verifier has already loaded the catch type, so
  only access errors are left by then. Restarts are bounded by the size of
  the exception table, so a handler covering its own start cannot loop.
- VM-created exceptions (`NullPointerException` and friends) are created by
  running their `<init>(String)` constructor from the boot class path.
  Loading and initializing their class and running the constructor get room
  past the stack and allocation limits, so the first NPE thrown at the
  stack limit, or after Java code exhausted its allocation budget, is made
  rather than leaving the class erroneous.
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
  with `Thread.Throw`) throws into Java; any other error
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
  threads see it and throw `InterruptedException`. A waiting thread tells
  a notify from an interrupt by whether it is still in the wait set: one
  both notified and interrupted returns normally with the interrupt
  pending, so the notification is not lost (JLS §17.2.4). Monitor entry is
  not interruptible.
- The interpreter counts instructions; at safepoints (every few thousand
  instructions and on backward branches) it checks cancellation and the
  instruction budget, and calls `runtime.Gosched` so that busy Java threads
  share the single thread of `js/wasm`.
- Volatile fields and `synchronized` give the happens-before edges of the
  Java Memory Model: volatile fields are read and written under one of 64
  striped mutexes chosen by the object's identity hash (a per-class mutex
  for statics), which also makes volatile long and double accesses atomic;
  locks use the monitor's mutex. Plain fields of shared objects are
  ordinary Go memory, so a data race in a Java program is a data race in
  Go and the race detector reports it. The test class library is written
  to be race-free (String does not cache its hash code).
- Each call into the VM (`Run`, `Do` and the calls built on it) gets a
  thread group holding its thread and the threads Java code starts from
  it. Cancelling the call or `System.exit` stops that group; `Close`
  stops every group with live threads.

### JAR files (phase 9)

Done (`jar.go`). `OpenJAR(io.ReaderAt, size, JARLimits)` wraps
`archive/zip` as an `fs.FS` and parses `META-INF/MANIFEST.MF` (the JAR
File Specification's syntax: CR LF, LF or CR line ends, continuation
lines, case-insensitive names, per-entry sections). `ReadJAR` reads one
from an `fs.FS`; `JARClassPath` also follows `Class-Path` URLs relative to
the archive, depth first and each once like the JDK's URLClassPath,
skipping missing entries, absolute URLs and paths outside the file system.
JARs are read in memory, never extracted, and signatures are not checked.

`JARLimits`: archive size, entry count, per-entry uncompressed size
(checked at open; `archive/zip` refuses to read past an entry's declared
size, so lying headers fail instead of inflating more), the sum of
declared uncompressed sizes, and the number of archives `JARClassPath`
follows. Tests: TestRunJAR (testdata/jars, built reproducibly by
TestJARFixtures from the JDK-compiled classes, output compared with JDK
8), TestJARLimits (a 32 MiB entry compressed to 32 KiB, an understated
size), TestParseManifest, TestJARClassPath (cycles, directories, escapes,
URL escapes, broken archives), FuzzJAR, FuzzManifest, and
ExampleJARClassPath.

### Class library (phase 10)

The VM runs with whatever bootstrap classes the caller supplies. Its own
tests use a minimal library under `testdata/rt` (Object, String, Class,
System, Throwable and the exceptions the VM throws, Thread, a PrintStream
backed by a native). The evaluation of the candidates is in `CLASSLIB.md`;
the maintainer chose Apache Harmony's classlib (java6 branch, commit
724deb0), with ICU4J 4.8.2, as package `harmony`:

- `harmony/classlib` holds the Harmony and ICU4J sources and data the
  library uses, imported unchanged and then edited in place (each changed
  file says "Modified for decaf"; both projects are frozen, so nothing is
  fetched). `harmony/internal/genlib` (`go generate ./harmony`) adds
  the kernel classes of `harmony/java` (Object, Class, Thread,
  ClassLoader, System, Runtime, Throwable, the reflection and reference
  classes, `org.apache.harmony.kernel.vm.*`, http/https and jvm: URL
  handlers, the Go message-digest provider) and compiles everything with
  JDK 8 to version 50, into `harmony.jar` and `icu4j.jar`, which the
  package embeds.
- The kernel natives that need the VM's internals (reflection,
  annotations, generic signatures, stack walking for access control,
  `Unsafe`-style field access and CAS, `java.lang.ref` over `weak.Pointer`
  and `runtime.AddCleanup`, thread states and parking, Proxy, resources
  through jvm: URLs, system properties, `String.hashCode`) are in package
  `decaf` (kernel.go, reflect.go, atomics.go, annotations.go), registered
  under Harmony's names. Shutdown hooks run through Harmony's
  `java.lang.Shutdown` after the non-daemon threads end.
- The library's natives (file system over `Options.FS`, simulated native
  memory, zip, fdlibm Math/StrictMath, number conversion, ObjectAccessor
  for serialization, digests, no-network and no-process stubs) are in
  `harmony`.
- java.lang and java.util do not use ICU4J (the maintainer's choice: Go
  natives there, ICU only behind java.text). Character's properties and
  String's case mapping (SpecialCasing included: final sigma, Turkish,
  Azeri and Lithuanian rules) come from `harmony/unicode.go`; Locale,
  Currency and Calendar's week data from `locale.go`; time zones from
  `zone.go`, Go's `time` package with `time/tzdata` behind the new
  `ZoneInfo` class, which TimeZone.getTimeZone returns for tz database
  IDs. SimpleTimeZone evaluates its rules in Java. The data in
  `tables.go` is generated by genlib from ICU4J 4.8.2's (Unicode 6.0,
  CLDR 2.0; English display names only), so no
  data under a new license is involved. `icu4j.jar` is needed by
  java.text, by what uses it (Formatter, Scanner, Date.toLocaleString)
  and by java.net.IDN; `TestWithoutICU` runs `lib.Intl` on `harmony.jar`
  alone. java.text gets java.util's zone offsets through
  `java.text.ICUTimeZone`. genlib leaves out the ICU data of classes
  that are not in the jar (transliteration, spoof checking, StringPrep
  profiles but nameprep); the rest (collation, break iteration, currency,
  language, region and zone names) is reachable from java.text.

### Public API

```go
vm, err := decaf.NewVM(decaf.Options{BootClassPath: ..., ClassPath: ..., Stdout: os.Stdout})
defer vm.Close()
err = vm.Run(ctx, "HelloWorld", args)               // main + wait for non-daemon threads
c, err := vm.LoadClass(ctx, "pkg/Name")              // application loader
v, err := vm.CallStatic(ctx, c, "name", "(I)I", decaf.Int(1))
obj, err := vm.NewObject(ctx, c, "()V")
v, err = vm.CallVirtual(ctx, obj, "m", "()V")
vm.RegisterNative("pkg/Name", "m", "(I)I", fn)
jar, err := decaf.OpenJAR(r, size, decaf.JARLimits{})
classPath, jar, err := decaf.JARClassPath(fsys, "app.jar", decaf.JARLimits{})
```

## Phases and status

| Phase | Content | Status |
|---|---|---|
| 1 | Class-file parser, constant pool, MUTF-8, descriptors, attributes, decoder, disassembler | done |
| 2 | Values, frames, operand stack, locals, arithmetic, branches, switches, static calls, jsr/ret | done |
| 3 | Objects, arrays, fields, identity, type checks | done |
| 4 | Inheritance, interfaces, dispatch, resolution, access control | done |
| 5 | Loaders, linking, initialization, verification | done |
| 6 | Exceptions | done |
| 7 | Natives | implemented and tested (registry, reentrancy, UnsatisfiedLinkError, Go errors) |
| 8 | Threads and monitors | done |
| 9 | JAR loading | done |
| 10 | Class library: Apache Harmony subset with Go natives (`harmony`) | done: runs the test programs identically to JDK 8; ICU4J only behind java.text |
| 11 | Conformance review, benchmarks, portability | benchmarks and a first optimization pass done (see Performance) |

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

Every opcode executes. `opcode_test.go` runs each one from hand-assembled
classes, comparing arithmetic, conversions and comparisons with Go over
edge-case operands (MinInt/-1, shifts past the width, NaN, infinities,
signed zeros, saturation); the programs in `testdata/src/run` cover them
again as javac compiles them, compared with JDK 8.

| Group | Opcodes | Tests |
|---|---|---|
| Constants | nop, aconst_null, iconst_*, lconst_*, fconst_*, dconst_*, bipush, sipush, ldc, ldc_w, ldc2_w (int, float, String, Class, long, double) | TestConstants |
| Loads/stores | ?load, ?load_n, ?store, ?store_n, wide, iinc | TestLocals |
| Array loads/stores | ?aload, ?astore (truncation, sign/zero extension, NPE, AIOOBE, ArrayStoreException) | TestArrays |
| Stack | pop, pop2, dup, dup_x1, dup_x2, dup2, dup2_x1, dup2_x2 (all forms), swap | TestStackOps |
| Arithmetic | ?add ?sub ?mul ?div ?rem ?neg, shifts, and/or/xor | TestIntOps, TestLongOps, TestFloatOps, TestDoubleOps |
| Conversions | i2l ... i2s | TestUnaryAndConversions |
| Comparisons | lcmp, fcmpl/g, dcmpl/g | TestCompare |
| Branches | if*, if_icmp*, if_acmp*, ifnull, ifnonnull, goto, goto_w | TestBranches |
| Subroutines | jsr, jsr_w, ret, wide ret (versions 45.3 and 49) | TestSubroutines, run.Finally-1.1 to 1.5 |
| Switches | tableswitch, lookupswitch | TestSwitches |
| Returns | ?return, return | all |
| Fields | getstatic, putstatic, getfield, putfield | TestFieldsAndObjects |
| Invocation | invokestatic, invokevirtual, invokespecial, invokeinterface | TestInvoke, run.Objects |
| Objects | new, newarray, anewarray, multianewarray, arraylength, checkcast, instanceof | TestArrays, TestFieldsAndObjects |
| Exceptions | athrow, handlers, VM-thrown exceptions | TestThrowAndCatch, run.Exceptions, run.Uncaught |
| Monitors | monitorenter, monitorexit, structured locking | TestMonitors, run.Threads |

### Runtime semantics

| Area | Status |
|---|---|
| Arithmetic (JVMS §2.11.3, §3.8) | exact; NaN payloads are whatever the hardware gives, as in HotSpot |
| Strings, interning, `ldc` String | done |
| Class objects, `ldc` Class, primitive classes | done |
| Inheritance, overriding (§5.4.5 SE 8 rules), interface dispatch | done; run.Objects |
| Class initialization (§2.17.5), EIIE then NoClassDefFoundError | done; run.Exceptions |
| Exceptions, finally, stack traces, causes, uncaught output | done; byte-identical with JDK 8 |
| Exceptions raised while making exceptions (throwing constructors, endless constructors, failing initializers, fillInStackTrace), monitors released by abrupt completion | done; run.Raise |
| Catch types missing, not Throwable or inaccessible | done; run.Loaders, TestCatchTypeAccess |
| VM exceptions at the stack limit and after the allocation limit | done; TestExceptionAtStackLimit, TestExceptionAfterOutOfMemory |
| StackOverflowError, OutOfMemoryError from limits | done; TestLimits |
| Threads, monitors, wait/notify, interrupt, join, daemon | done; run.Threads |
| Contention (counting, bounded buffer, notifyAll), wait(ms), join(ms), interrupting threads sleeping, waiting and blocked on entry, reentrant wait | done; run.Contend, TestContendStress (parallel VMs, `-race`, js/wasm), TestConcurrentCalls |
| Class loaders: Java-defined, Go (`NewLoader`, `DefineClass`), Class.forName, loader constraints, circularity, duplicate definitions, access errors across versions and runtime packages | done; run.Loaders, TestNewLoader, TestDefineClass, TestClassCircularity, TestConcurrentLoading |
| System.exit, Runtime.halt | done; run.Exit, TestExitAndLeftoverThreads |
| Cancellation, Close, instruction limits | done; TestCancel, TestClose, TestLimits |
| Standard streams (FileInputStream/FileOutputStream natives, fds 0-2 only) | done |
| Reflection, java.lang.ref, finalization | phase 10 |

### Natives provided by the VM

OpenJDK 6 names, registered through `RegisterNative` so an embedder can
replace them: Object (getClass, hashCode, clone, notify, notifyAll, wait),
System (arraycopy, identityHashCode, currentTimeMillis, nanoTime), Class
(name, modifiers, isInstance, isAssignableFrom, isInterface, isArray,
isPrimitive, superclass, component type, getPrimitiveClass, forName0,
desiredAssertionStatus0, getClassLoader0), ClassLoader (defineClass1,
resolveClass0, findBootstrapClass, findLoadedClass0, and
getSystemClassLoader0, which OpenJDK does in Java),
`sun.reflect.Reflection.getCallerClass(int)`, Throwable (fillInStackTrace,
getStackTraceDepth, getStackTraceElement), String.intern, Float and Double
bit conversions, StrictMath.sqrt, Thread (currentThread, start0, isAlive,
sleep, yield, interrupt0, isInterrupted, holdsLock, setPriority0),
Shutdown.halt0, Runtime (availableProcessors, gc, memory), FileInputStream
and FileOutputStream on file descriptors 0-2, and the `registerNatives` /
`initIDs` no-ops. Harmony's kernel natives are listed under Class library
(phase 10).

## Testing

- `testdata/src`: Java sources of fixtures (`disasm/` for the
  disassembler, `run/` and `old/run/` programs for the interpreter,
  `blob/v1` and `blob/v2` for the class loaders of `run/Loaders.java`,
  which gets them as the generated `run/Blobs.java`);
  `testdata/rt`: the minimal class library the tests run on, compiled
  alone (empty boot class path) so that it is self-contained. Its
  `Float.toString` and `Double.toString` are natives the tests register.
- `internal/gentestdata` (`go generate .`) regenerates every compiled
  fixture with JDK 8 (via Docker if `JDK8` is not set; package
  `internal/jdk`): `classes-rt/`, `classes/` (version 50),
  `classes-old/` (45.3-49, with jsr/ret), `javap/` (disassembly oracle
  output) and `expected/` (stdout, stderr and exit status of each program
  run by JDK 8's java on the real JDK library). `TestPrograms` requires
  the VM's output to be identical.
- Optional oracles: `JAVAP` (a javap binary, compared with the
  disassembler), `JAVA` (a Java 8 java binary: `TestProgramsOracle` checks
  that `expected/` still matches it; later Javas print some exceptions and
  floating-point numbers differently).
- Fuzz targets: class files, constant pools, MUTF-8, descriptors and
  signatures, bytecode decoding, verification (`FuzzVerifyCode`: code the
  verifier accepts must run, under limits, without an internal error), JAR
  archives and manifests.
- `harmony/testdata`: programs exercising the class library (`src/lib`:
  collections, text and regex, numbers, reflection and annotations, I/O,
  serialization and zip, files, threads and java.util.concurrent,
  java.text, system services), compiled against `harmony.jar` so they
  cannot use post-Java-6 APIs, with the output JDK 8 gives in an empty
  working directory (`harmony/internal/gentestdata`). `harmony.TestPrograms`
  runs them and the core `run/` programs on the Harmony library, each with
  a fresh directory as its file system, and requires identical output.
  `TestStrictMath` compares the fdlibm port bit for bit with JDK 8's
  StrictMath on 16,000 recorded arguments (`testdata/strictmath`).
- Platforms: `go test` (and `-race`) natively on darwin/arm64; js/wasm with
  `go_js_wasm_exec` (Node), all tests passing including threads and
  cancellation; the linux/amd64 test binary run in Docker (emulated);
  cross-compiled for linux/arm64, windows/amd64 and darwin/amd64. Windows
  and Linux runs on the Parallels VMs are left for phase 11.

## Performance

`harmony/bench_test.go` runs the workloads of
`harmony/testdata/src/bench/Bench.java` on the Harmony library, each
called once from Go with `b.N` as its repeat count, and
`BenchmarkStartup` makes a VM with the library and runs a small program.
CI runs them once each under `-race` so that they keep working:

    cd harmony && go test -run '^$' -bench . -benchmem

Apple M1 Max, Go 1.26, before and after the first optimization pass
(ns per repeat):

| Workload | Before | After | What a repeat is |
|---|---:|---:|---|
| loop | 85 | 84 | ~28 bytecodes of int and long arithmetic |
| calls | 84 | 61 | a static call |
| virtual | 153 | 105 | a virtual call at a site seeing two classes |
| iface | 143 | 90 | an interface call and a field update |
| alloc | 335 | 234 | `new` of a small object, its constructor, field reads |
| sieve | 1,377,000 | 1,280,000 | a sieve of Eratosthenes to 8192 |
| strings | 8,900 | 6,020 | StringBuilder appends, toString, hashCode |
| collections | 1,090,000 | 487,000 | 100 HashMap puts and gets, an ArrayList sort |
| regex | 687,000 | 353,000 | finding three e-mail addresses in a line |
| exceptions | 469 | 277 | a throw caught one frame up |
| sync | 152 | 123 | a synchronized method and a synchronized block |
| startup | 43 ms | 35 ms | NewVM, harmony.Install, a small program |

What changed:

- `Class.link` returns at once for a linked class; it took every
  superclass's lock on every call, a third of the time in collections.
- A resolved constant-pool entry remembers which field and invoke
  instructions have passed their checks, so they are not repeated.
- Each invoke entry caches the method selected for the first receiver
  class it sees; other classes use per-class `sync.Map` caches for
  invokevirtual and invokeinterface (whose checks are cached with the
  selection), in place of a mutex-guarded map and a hierarchy walk.
- Array instructions make one type assertion each, in place of two type
  switches.
- Fields and methods record their slot counts; methods whose code is just
  `return` (such as `Object.<init>`) are not given a frame.
- `harmony.BootClassPath` opens the embedded archives once and shares
  them between VMs.

What is left: the interpreter now spends its time dispatching, about 3 ns
a bytecode, on the `switch` of `Thread.run`. Keeping the instruction
budget in a local saves only ~4%. Larger gains need a different design:
decoding each method once into instructions with their resolved operands
and fused common sequences. Startup is mostly verification (~40%) and
class parsing. (On macOS, CPU profiles badly under-sample the
interpreter; profile the linux/arm64 test binary in Docker instead.)

## Remaining work

In order. Each item lists what "done" means.

1. **Phase 11.** Conformance matrix review, Windows and Linux runs on the
   Parallels VMs, the wasm example, and the remaining documentation.
