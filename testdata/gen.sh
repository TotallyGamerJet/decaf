#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 The Media Authors

# gen.sh rebuilds the compiled fixtures in this directory from the Java
# sources under src/ and rt/.
#
# It needs a JDK 8, the last whose javac can write every class-file version
# from 45.3 (Java 1.1) to 50 (Java 6) and still emit jsr/ret subroutines.
# Point JDK8 at one, or have Docker, in which case the script runs itself in
# the eclipse-temurin JDK 8 image pinned below:
#
#	JDK8=/path/to/jdk8 sh gen.sh
#	sh gen.sh
#
# Outputs, all committed:
#
#	classes/      src/ compiled for Java 6 (class-file version 50)
#	classes-old/  src/old/ compiled for each older version, one directory each
#	javap/        javap -c -p output for comparing the disassembler
set -eu
cd "$(dirname "$0")"

image=eclipse-temurin:8-jdk@sha256:40b8d68dd99282f58915876835551df5747893d4e4c9c371f2ba1872807057c3

if [ -z "${JDK8:-}" ]; then
	exec docker run --rm --user "$(id -u):$(id -g)" -v "$PWD":/w -w /w \
		-e JDK8=/opt/java/openjdk "$image" sh gen.sh
fi

javac="$JDK8/bin/javac -nowarn -encoding UTF-8 -g"
javap="$JDK8/bin/javap"

rm -rf classes classes-old javap
mkdir -p classes classes-old javap

# Java 6 class files. disasm/Jsr.java is compiled separately below.
find src -name '*.java' ! -path 'src/old/*' ! -name Jsr.java >sources.txt
$javac -source 1.6 -target 1.6 -d classes @sources.txt
rm sources.txt

# Older class-file versions. -XDjsrlimit=0 makes javac write every finally
# block as a jsr/ret subroutine, which it only does for targets before 1.6.
for v in 1.1 1.2 1.3 1.4 1.5; do
	src=1.3
	[ $v = 1.5 ] && src=1.5
	mkdir -p classes-old/$v
	$javac -source $src -target $v -XDjsrlimit=0 -d classes-old/$v src/disasm/Jsr.java
done

# javap output for the disassembler tests.
for f in $(cd classes && find . -name '*.class' | sort); do
	name=$(echo "$f" | sed 's|^\./||; s|\.class$||')
	out=javap/$(echo "$name" | tr '/$' '.-').txt
	$javap -c -p -cp classes "$name" >"$out"
done
for v in 1.1 1.4 1.5; do
	$javap -c -p -cp classes-old/$v disasm.Jsr >javap/disasm.Jsr-$v.txt
done
