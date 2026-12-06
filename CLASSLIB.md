# Class-library evaluation (phase 10)

The VM runs whatever bootstrap classes the embedder supplies; the tests use
the minimal `testdata/rt`. A usable library, and later the BD-J stack
(`bdj` → `jvm`), needs a real one. This note compares the candidates. The choice,
which had licensing consequences for this Apache-2.0 repository, was the
maintainer's; it is recorded under Decision.

What the VM needs from a library, whichever it is:

- Java 6 or older class files (version ≤ 50), no invokedynamic.
- Natives written in Go, since there is no JNI: the core-class natives the
  VM already provides, plus the library's own (I/O, reflection, references,
  properties, math). File and network natives must be the embedder's, not
  the host's (see doc.go, Security).
- Must run on js/wasm: no threads or I/O beyond what the VM gives.

## Candidates

| | GNU Classpath | phoneME Advanced | Apache Harmony classlib | OpenJDK 6 class library |
|---|---|---|---|---|
| License | GPLv2 with the Classpath linking exception | GPL (phoneME Feature is GPLv2 per its FAQ; the Advanced/CDC license file and any exception must still be read from the source tree) | Apache License 2.0, the same as this repository | GPLv2 with the Classpath exception |
| Status | final release 0.99, March 2012 | archived (Sun, ~2006-2009) | retired November 2011 | maintained only as later OpenJDK |
| API | Java SE: most of 1.5, part of 6 | CDC 1.1.1, Foundation Profile 1.1, Personal Basis Profile 1.1, Personal Profile 1.1, xlet AMS | Java SE 5 (reported 99%), Java SE 6 (97%) | Java SE 6 |
| VM interface | `VM*` classes (VMObject, VMClass, VMThread, VMClassLoader, VMSystem, VMStackWalker...) the VM provides, plus JNI native libraries in C | CVM's internal native interfaces (not checked) | "kernel" classes the VM provides (Object, Class, Thread, ClassLoader, `org.apache.harmony.kernel.vm.VM`...), plus JNI natives in C | the names the VM already implements (`registerNatives`, `forName0`, `defineClass1`...), but relies heavily on `sun.misc.Unsafe` and `sun.reflect` |
| BD-J fit | Java SE superset of PBP's APIs; no xlet, Java TV, HAVi or GEM | the closest match: BD-J builds on the Personal Basis Profile and the xlet model | as GNU Classpath: SE superset, no xlet/Java TV/HAVi/GEM | as Harmony |
| Size | large (SE, AWT/Swing peers to drop) | small (CDC) | large; subsettable by module (luni, nio, text...) | largest |

Every option still needs the BD-J layers (javax.tv, xlet, HAVi, GEM,
org.bluray) written separately; those are not in any of the four.

## Licensing considerations (not legal advice)

- This repository is Apache-2.0. Apache-2.0 code may be combined with GPLv3
  but is generally considered incompatible with GPLv2-only code, so
  vendoring GPLv2 sources (with or without the exception) into the
  repository would make part of it GPL-licensed and needs a deliberate
  decision; keeping such a library outside the repository, supplied by the
  embedder at run time through `Options.BootClassPath`, avoids mixing the
  licenses in this tree.
- The Classpath exception (GNU Classpath, OpenJDK) is written so that
  programs using the library are not covered by the GPL. Without it, as
  phoneME may be, whether interpreting the classes in a Go VM makes a
  "combined work" is the kind of question that needs a lawyer.
- Harmony is the only candidate under the repository's own license, so it
  could be vendored (as a subset) without changing the repository's terms,
  keeping its NOTICE file.

## Decision

The maintainer chose the Apache Harmony subset (December 2026), with
ICU4J 4.8.2 (ICU license) for java.text, and Go natives instead of ICU in
java.lang and java.util. It is package `jvm/harmony`; see PLAN.md, Class
library, for what is done and what is left.

## Recommendation (before the decision)

Use Apache Harmony's classlib, cut down to the CDC/PBP API set the BD-J
work needs, with the kernel classes written for this VM and its JNI natives
reimplemented in Go. It is the only candidate whose license matches the
repository, it covers Java 5/6, and its kernel-class design maps cleanly
onto a VM that provides Object, Class, Thread and ClassLoader itself. If
API fidelity to CDC/PBP matters more than license compatibility, phoneME
Advanced is the closer match, but its license must be confirmed from its
source first and it should be supplied by the embedder, not vendored.


## Sources

- [GNU Classpath (Wikipedia)](https://en.wikipedia.org/wiki/GNU_Classpath),
  [license](https://www.gnu.org/s/classpath/license.html),
  [0.99 announcement](https://www.gnu.org/s/classpath/announce/20120307.html)
- [phoneME FAQ](https://phonej2me.github.io/phone_me_faq.html),
  [phoneME Advanced MR1](https://phonej2me.github.io/content/phoneme_advanced_r1.html)
- [Apache Harmony (Wikipedia)](https://en.wikipedia.org/wiki/Apache_Harmony),
  [Harmony FAQ](https://harmony.apache.org/faq.html),
  [kernel classes](https://apache.googlesource.com/harmony/+/omd/classlib/doc/kernel/kernel.txt)
- [BD-J (Wikipedia)](https://en.wikipedia.org/wiki/BD-J),
  [Connected Device Configuration](https://en.wikipedia.org/wiki/Connected_Device_Configuration)
