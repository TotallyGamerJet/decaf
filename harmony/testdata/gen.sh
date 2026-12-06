#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 The Media Authors

# gen.sh rebuilds the fixtures in this directory with JDK 8, in the
# eclipse-temurin image pinned below, or with the JDK named by JDK8:
#
#	classes/     src/ compiled for Java 6 (class-file version 50) against
#	             ../harmony.jar, with
#	             its other files copied beside the classes
#	expected/    the stdout, stderr and exit status of each program in
#	             src/lib when the JDK 8 java command runs it in an empty
#	             working directory, the en_US locale and the GMT time zone
#	strictmath/expected.txt
#	             StrictMath results from strictmath/Gen.java
set -eu
cd "$(dirname "$0")"

image=eclipse-temurin:8-jdk@sha256:40b8d68dd99282f58915876835551df5747893d4e4c9c371f2ba1872807057c3

if [ -z "${JDK8:-}" ]; then
	# The parent directory too, for the Harmony jars.
	exec docker run --rm --user "$(id -u):$(id -g)" -v "$(dirname "$PWD")":/h -w /h/testdata \
		-e JDK8=/opt/java/openjdk "$image" sh gen.sh
fi

javac="$JDK8/bin/javac -nowarn -encoding UTF-8 -g"
java="$JDK8/bin/java -Dfile.encoding=UTF-8 -Duser.language=en -Duser.country=US -Duser.timezone=GMT"

rm -rf classes expected
mkdir -p classes expected
find src -name '*.java' | sort >sources.txt
# Compiled against the Harmony library, so that a program cannot use an
# API that Java 6 lacks; the JDK runs the classes on its own library.
$javac -source 1.6 -target 1.6 -bootclasspath ../harmony.jar:../icu4j.jar -extdirs '' -d classes @sources.txt
rm sources.txt
(cd src && find . -type f ! -name '*.java' | while read -r f; do cp "$f" "../classes/$f"; done)

for f in src/lib/*.java; do
	class=lib.$(basename "$f" .java)
	set +e
	# Each in an empty working directory, which it may change.
	work=$(mktemp -d)
	(cd "$work" && $java -cp "$OLDPWD/classes" "$class") >"expected/$class.out" 2>"expected/$class.err"
	echo $? >"expected/$class.exit"
	set -e
	rm -rf "$work"
done

tmp=$(mktemp -d)
$javac -d "$tmp" strictmath/Gen.java
$java -cp "$tmp" Gen >strictmath/expected.txt
rm -rf "$tmp"
