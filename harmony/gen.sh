#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 The Media Authors

# Regenerates harmony.jar and icu4j.jar, the class library this package
# embeds, and tables.go, the data of the natives that stand in for ICU4J
# in java.lang and java.util, from pinned upstream sources:
#
#   - Apache Harmony's class library (Java SE 6 branch) at HARMONY_COMMIT,
#     the modules in MODULES, fetched with git into upstream/harmony;
#   - ICU4J ICU_VERSION from Maven Central, checked against its SHA-1,
#     into upstream/icu4j (sources) and upstream/icu4j-bin (its data);
#   - the kernel classes in java/, written for this VM, replacing
#     Harmony's luni-kernel and security-kernel stubs;
#   - the patches in patches/, applied to the upstream sources.
#
# The sources are compiled by javac from JDK 8 in Docker (JDK_IMAGE) to
# class file version 50. tables.go is made by internal/mktables from what
# its Dump.java reads from ICU4J. Needs git, curl, patch, zip, unzip,
# shasum or sha1sum, docker and go. Run from anywhere; it works in this
# directory.
#
# Usage: ./gen.sh
set -eu
cd "$(dirname "$0")"

HARMONY_REPO=https://github.com/apache/harmony.git
HARMONY_COMMIT=724deb045a85b722c961d8b5a83ac7a697319441
ICU_VERSION=4.8.2
ICU_URL=https://repo1.maven.org/maven2/com/ibm/icu/icu4j/$ICU_VERSION
ICU_SRC_SHA1=75b22b2e516ede3eb17db9a0a5b61cd71b3f3701
ICU_BIN_SHA1=4333aba81e47ec3ecb8472802fc8a503c39d2fe8
JDK_IMAGE=eclipse-temurin:8-jdk@sha256:40b8d68dd99282f58915876835551df5747893d4e4c9c371f2ba1872807057c3

# The Harmony modules in the library. Kernel modules are listed apart:
# their classes come from java/ unless KERNEL_REUSED names them.
MODULES="luni nio nio_char math archive security regex text annotation concurrent misc logging auth crypto suncompat"
KERNEL_MODULES="luni-kernel security-kernel"
# Kernel files whose upstream implementation is complete and used as is.
KERNEL_REUSED="java/lang/StackTraceElement.java java/security/AccessController.java java/security/AccessControlContext.java"
# Single files taken from modules otherwise left out.
EXTRA="beans/src/main/java/java/beans/PropertyChangeListener.java
beans/src/main/java/java/beans/PropertyChangeEvent.java
beans/src/main/java/java/beans/PropertyChangeSupport.java
beans/src/main/java/java/beans/PropertyChangeListenerProxy.java
beans/src/main/java/java/beans/IndexedPropertyChangeEvent.java"
# ICU4J classes it loads only by name, which compiling it from its source
# path would leave out.
ICU_REFLECTIVE="com/ibm/icu/impl/ICUCurrencyDisplayInfoProvider
com/ibm/icu/impl/ICUCurrencyMetaInfo
com/ibm/icu/impl/ICULangDataTables
com/ibm/icu/impl/ICURegionDataTables
com/ibm/icu/impl/TimeZoneNamesFactoryImpl
com/ibm/icu/text/BreakIteratorFactory
com/ibm/icu/text/CollatorServiceShim
com/ibm/icu/text/NumberFormatServiceShim
com/ibm/icu/text/RBNFChinesePostProcessor
com/ibm/icu/text/RbnfScannerProviderImpl
com/ibm/icu/util/CalendarServiceShim
com/ibm/icu/util/CurrencyServiceShim"
# Upstream files left out, as grep patterns over their paths: they need
# APIs outside the library (AWT, JNDI, XML, javax.tools, SSL, JMX) or
# native code this VM does not provide (epoll), or the patched classes no
# longer use them (TimeZones).
EXCLUDE="/protocol/https\{0,1\}/
/java/net/SecureCacheResponse\.java
/java/util/jar/Pack200\.java
/suncompat/.*/sun/awt/
/suncompat/.*/sun/rmi/
/suncompat/.*/com/sun/
/org/apache/harmony/auth/module/
/DialogCallbackHandler\.java
/LdapPrincipal\.java
/javax/annotation/processing/
/javax/lang/model/
/Epoll[A-Za-z]*\.java
/java/util/TimeZones\.java"

UP=upstream

sha1() {
	if command -v sha1sum >/dev/null; then sha1sum "$1" | cut -d' ' -f1; else shasum -a 1 "$1" | cut -d' ' -f1; fi
}

fetch() { # url file sha1
	if [ ! -f "$2" ] || [ "$(sha1 "$2")" != "$3" ]; then
		curl -fsSL -o "$2.part" "$1"
		if [ "$(sha1 "$2.part")" != "$3" ]; then
			echo "gen.sh: $1: SHA-1 mismatch" >&2
			exit 1
		fi
		mv "$2.part" "$2"
	fi
}

mkdir -p $UP

# Harmony: a sparse, blobless clone, reset to the pinned commit so that
# the patches apply to pristine files.
if [ ! -d $UP/harmony/.git ]; then
	git clone -q --filter=blob:none --no-checkout --sparse $HARMONY_REPO $UP/harmony
fi
sparse="/classlib/LICENSE /classlib/NOTICE"
for m in $MODULES $KERNEL_MODULES; do sparse="$sparse /classlib/modules/$m/src/main/java/"; done
for f in $EXTRA; do sparse="$sparse /classlib/modules/$f"; done
# shellcheck disable=SC2086 # word splitting intended
git -C $UP/harmony sparse-checkout set --no-cone $sparse
git -C $UP/harmony -c advice.detachedHead=false checkout -q -f $HARMONY_COMMIT
git -C $UP/harmony clean -q -f -d

# ICU4J: sources to compile, and the binary jar for its data files.
fetch $ICU_URL/icu4j-$ICU_VERSION-sources.jar $UP/icu4j-$ICU_VERSION-sources.jar $ICU_SRC_SHA1
fetch $ICU_URL/icu4j-$ICU_VERSION.jar $UP/icu4j-$ICU_VERSION.jar $ICU_BIN_SHA1
rm -rf $UP/icu4j $UP/icu4j-bin
mkdir -p $UP/icu4j $UP/icu4j-bin
unzip -q -d $UP/icu4j $UP/icu4j-$ICU_VERSION-sources.jar
unzip -q -d $UP/icu4j-bin $UP/icu4j-$ICU_VERSION.jar 'com/ibm/icu/impl/data/*'

for p in patches/harmony/*.patch; do [ -e "$p" ] && patch -s -p1 -d $UP/harmony <"$p"; done
for p in patches/icu4j/*.patch; do [ -e "$p" ] && patch -s -p1 -d $UP/icu4j <"$p"; done

# The source list: each module's common and unix trees (or its whole
# tree), less the exclusions and the files java/ replaces, then java/.
B=$(mktemp -d build.XXXXXX)
trap 'rm -rf "$B"' EXIT
H=$UP/harmony/classlib/modules
srcroots() { # module: its source roots
	d=$H/$1/src/main/java
	if [ -d $d/common ]; then echo $d/common $d/unix; else echo $d; fi
}
(cd java && find . -name '*.java' | sed 's|^\./||' | LC_ALL=C sort) >$B/ours
{
	for m in $MODULES; do
		for r in $(srcroots $m); do find $r -name '*.java' | sed "s|^$r/||" | sed "s|^|$r	|"; done
	done
	for f in $EXTRA; do echo "$H/${f%%/src/main/java/*}/src/main/java	${f#*/src/main/java/}"; done
	for m in $KERNEL_MODULES; do
		r=$H/$m/src/main/java
		find $r -name '*.java' | sed "s|^$r/||" | while read -r f; do
			if grep -qxF "$f" $B/ours; then continue; fi
			case " $KERNEL_REUSED " in
			*" $f "*) echo "$r	$f" ;;
			*) echo "$m/$f" >>$B/stubs ;;
			esac
		done
	done
} >$B/upstream
if [ -s $B/stubs ]; then
	echo "gen.sh: kernel stubs neither replaced in java/ nor listed in KERNEL_REUSED:" >&2
	cat $B/stubs >&2
	exit 1
fi
printf '%s\n' "$EXCLUDE" >$B/exclude
awk -F'	' 'NR == FNR { ours[$0] = 1; next } !($2 in ours) { print $1 "/" $2 }' $B/ours $B/upstream |
	grep -v -f $B/exclude | LC_ALL=C sort >$B/sources
sed 's|^|java/|' $B/ours >>$B/sources
for c in $ICU_REFLECTIVE; do echo "$UP/icu4j/$c.java"; done >>$B/sources

mkdir -p $B/classes $B/empty
if ! docker run --rm -v "$PWD:/h" -w /h $JDK_IMAGE \
	javac -J-Xmx3g -nowarn -encoding UTF-8 -source 1.6 -target 1.6 -g:source,lines \
	-bootclasspath /h/$B/empty -extdirs /h/$B/empty -sourcepath /h/$UP/icu4j -implicit:class \
	-Xmaxerrs 1000 -d /h/$B/classes @/h/$B/sources >$B/javac.log 2>&1; then
	grep -v '^Note: ' $B/javac.log >&2
	echo "gen.sh: compilation failed" >&2
	exit 1
fi

# Resources: the non-Java files beside the sources (message catalogs and
# such) and ICU4J's data.
for m in $MODULES $KERNEL_MODULES; do
	for r in $(srcroots $m); do
		(cd $r && find . -type f ! -name '*.java' | while read -r f; do
			mkdir -p "$OLDPWD/$B/classes/$(dirname "$f")"
			cp "$f" "$OLDPWD/$B/classes/$f"
		done)
	done
done
# Not the data of the ICU4J classes the library leaves out:
# transliteration, spoof checking and StringPrep profiles but IDN's.
(cd $UP/icu4j-bin && find com -type f ! -path '*/translit/*' ! -name confusables.cfu \
	! \( -name 'rfc*.spp' ! -name rfc3491.spp \) | while read -r f; do
	mkdir -p "$OLDPWD/$B/classes/$(dirname "$f")"
	cp "$f" "$OLDPWD/$B/classes/$f"
done)

# Two archives, with fixed timestamps and order so that the output depends
# only on the inputs: ICU4J apart, so an embedder can leave it out.
find $B/classes -exec touch -h -t 200001010000 {} +
(cd $B/classes && find . -type f ! -path './com/ibm/icu/*' | sed 's|^\./||' | LC_ALL=C sort >../core.list)
(cd $B/classes && find . -type f -path './com/ibm/icu/*' | sed 's|^\./||' | LC_ALL=C sort >../icu.list)
rm -f harmony.jar icu4j.jar
(cd $B/classes && zip -q -X -9 -@ ../../harmony.jar <../core.list)
(cd $B/classes && zip -q -X -9 -@ ../../icu4j.jar <../icu.list)
# The upstream license and notice files, which the jars' redistribution
# requires to accompany them.
cp $UP/harmony/classlib/LICENSE LICENSE
cp $UP/harmony/classlib/NOTICE NOTICE
cp $UP/icu4j/license.html ICU-LICENSE.html
cp $UP/icu4j/unicode-license.txt ICU-UNICODE-LICENSE.txt
echo "harmony.jar: $(wc -l <$B/core.list) files; icu4j.jar: $(wc -l <$B/icu.list) files"

# The natives' tables, from ICU4J's data.
mkdir -p $B/dump
docker run --rm -v "$PWD:/h" -w /h $JDK_IMAGE sh -c \
	"javac -nowarn -cp $UP/icu4j-$ICU_VERSION.jar -d $B/dump internal/mktables/Dump.java &&
	java -cp $UP/icu4j-$ICU_VERSION.jar:$B/dump Dump >$B/dump.txt"
go run ./internal/mktables $B/dump.txt tables.go
echo "tables.go: $(wc -c <tables.go) bytes"
