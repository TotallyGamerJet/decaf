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
#	classes-rt/   rt/, the minimal class library the tests run on
#	classes/      src/ compiled for Java 6 (class-file version 50); src/run/
#	              against classes-rt/, the rest against the JDK's own library
#	classes-old/  src/old/ compiled for each older version, one directory each
#	javap/        javap -c -p output for comparing the disassembler
#	expected/     the output of each program in src/run/ and src/old/run/
#	              when run by the JDK 8 java command on the JDK's library
set -eu
cd "$(dirname "$0")"

image=eclipse-temurin:8-jdk@sha256:40b8d68dd99282f58915876835551df5747893d4e4c9c371f2ba1872807057c3

if [ -z "${JDK8:-}" ]; then
	exec docker run --rm --user "$(id -u):$(id -g)" -v "$PWD":/w -w /w \
		-e JDK8=/opt/java/openjdk "$image" sh gen.sh
fi

javac="$JDK8/bin/javac -nowarn -encoding UTF-8 -g"
javap="$JDK8/bin/javap"
java="$JDK8/bin/java -Dfile.encoding=UTF-8"

rm -rf classes classes-rt classes-old javap expected
mkdir -p classes classes-rt classes-old javap expected

# The test class library, compiled on its own: an empty boot class path
# keeps the JDK's classes out.
mkdir -p empty
find rt -name '*.java' | sort >sources.txt
$javac -source 1.6 -target 1.6 -bootclasspath empty -extdirs '' -d classes-rt @sources.txt
rt="-bootclasspath classes-rt -extdirs ''"

# Java 6 class files. disasm/Jsr.java is compiled separately below.
find src -name '*.java' ! -path 'src/old/*' ! -path 'src/run/*' ! -name Jsr.java | sort >sources.txt
$javac -source 1.6 -target 1.6 -d classes @sources.txt
find src/run -name '*.java' | sort >sources.txt
eval $javac -source 1.6 -target 1.6 $rt -d classes @sources.txt
rm -r sources.txt empty

# Older class-file versions. -XDjsrlimit=0 makes javac write every finally
# block as a jsr/ret subroutine, which it only does for targets before 1.6.
for v in 1.1 1.2 1.3 1.4 1.5; do
	src=1.3
	[ $v = 1.5 ] && src=1.5
	mkdir -p classes-old/$v
	$javac -source $src -target $v -XDjsrlimit=0 -d classes-old/$v src/disasm/Jsr.java
	eval $javac -source $src -target $v -XDjsrlimit=0 $rt -d classes-old/$v src/old/run/*.java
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

# Expected program output. Run with -Xss2m so that Exceptions' deliberate
# stack overflow is found well before HotSpot's own limits matter.
run() {
	out=expected/$1
	shift
	set +e
	$java -Xss2m "$@" >"$out.out" 2>"$out.err"
	echo $? >"$out.exit"
	set -e
}
for f in src/run/*.java; do
	name=run.$(basename "$f" .java)
	case $name in
	run.Hello) run $name -cp classes $name one "two words" ;;
	*) run $name -cp classes $name ;;
	esac
done
for v in 1.1 1.2 1.3 1.4 1.5; do
	run run.Finally-$v -cp classes-old/$v run.Finally
done
