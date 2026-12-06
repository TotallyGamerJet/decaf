# Class library sources

The Java sources and data that `harmony.jar` and `icu4j.jar` are compiled
from, by `go generate ./harmony` (`../internal/genlib`), together with the
kernel classes written for this VM in `../java`.

- `harmony/`: Apache Harmony's class library, the Java SE 6 branch
  (<https://github.com/apache/harmony>, commit
  `724deb045a85b722c961d8b5a83ac7a697319441`). The source roots of the
  modules luni, nio, nio_char, math, archive, security, regex, text,
  annotation, concurrent, misc, logging, auth, crypto and suncompat (their
  `common` and `unix` trees where they have them), the kernel modules'
  StackTraceElement, AccessController and AccessControlContext, and five
  java.beans property-change classes, merged into one tree. Only the
  files the library compiles are here: not those `../java` replaces, nor
  those needing APIs outside the library (AWT, JNDI, XML, javax.tools,
  SSL, JMX) or native code the VM does not provide (epoll). The non-Java
  files of those source roots are resources of the library.
- `icu4j/`: ICU4J 4.8.2 (`icu4j-4.8.2-sources.jar`, SHA-1
  `75b22b2e516ede3eb17db9a0a5b61cd71b3f3701`, and the data of
  `icu4j-4.8.2.jar`, SHA-1 `4333aba81e47ec3ecb8472802fc8a503c39d2fe8`,
  from Maven Central). Only the sources javac compiles for the library,
  and the data but that of transliteration, spoof checking and the
  StringPrep profiles other than IDN's. The binary jar's data directory
  also has compiled classes (holiday bundles, old break-iterator rules
  and transliteration helpers) that nothing in the library uses; they are
  left out.

Both projects are frozen, so the sources are kept here rather than
fetched. Files changed for decaf say so in a "Modified for decaf" comment;
the commit after the one that imported them unchanged shows every change.
Harmony is under the Apache License 2.0 (`../LICENSE`, `../NOTICE`), ICU4J
under the ICU license (`../ICU-LICENSE.html`,
`../ICU-UNICODE-LICENSE.txt`).
