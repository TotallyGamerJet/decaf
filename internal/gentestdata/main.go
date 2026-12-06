// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Command gentestdata rebuilds the compiled fixtures in testdata from the
// Java sources under testdata/src and testdata/rt, with the JDK 8 of
// package jdk. Run it in the module's root, as go generate does:
//
//	go generate -run gentestdata .
//
// Outputs, all committed:
//
//	classes-rt/   rt/, the minimal class library the tests run on
//	classes/      src/ compiled for Java 6 (class-file version 50); src/run/
//	              against classes-rt/, the rest against the JDK's own library
//	src/run/Blobs.java
//	              the class files compiled from src/blob/v1 and v2, as hex
//	              strings, for the class loaders of src/run/Loaders.java
//	classes-old/  src/old/ compiled for each older version, one directory each
//	javap/        javap -c -p output for comparing the disassembler
//	expected/     the output of each program in src/run/ and src/old/run/
//	              when run by the JDK 8 java command on the JDK's library
package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"

	"github.com/TotallyGamerJet/decaf/internal/jdk"
)

// The older class-file versions src/old is compiled for.
var oldVersions = []string{"1.1", "1.2", "1.3", "1.4", "1.5"}

func main() {
	log.SetFlags(0)
	log.SetPrefix("gentestdata: ")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, "testdata"); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, dir string) (err error) {
	for _, d := range []string{"classes", "classes-rt", "classes-old", "javap", "expected"} {
		if err := os.RemoveAll(filepath.Join(dir, d)); err != nil {
			return err
		}
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			return err
		}
	}
	b, err := os.MkdirTemp(dir, "build.")
	if err != nil {
		return err
	}
	defer func() {
		if e := os.RemoveAll(b); err == nil {
			err = e
		}
	}()
	b, err = filepath.Abs(b)
	if err != nil {
		return err
	}
	j, err := jdk.Start(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if e := j.Close(); err == nil {
			err = e
		}
	}()
	g := &gen{jdk: j, dir: dir, build: b}
	for _, step := range []func() error{g.compile, g.compileOld, g.javap, g.expected} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

type gen struct {
	jdk   *jdk.JDK
	dir   string // testdata
	build string // a scratch directory in it
	lists int
}

// javac compiles the files in srcs (relative to the testdata directory)
// with the arguments args.
func (g *gen) javac(srcs []string, args ...string) error {
	// An argument file, for the length of the list.
	g.lists++
	list := filepath.Join(g.build, fmt.Sprintf("sources%d", g.lists))
	if err := os.WriteFile(list, []byte(strings.Join(srcs, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return g.jdk.Run(g.dir, "javac", slices.Concat([]string{"-nowarn", "-encoding", "UTF-8", "-g"}, args, []string{"@" + list})...)
}

// find returns the sorted paths, relative to the testdata directory, of
// the files under root (relative to it too) that keep reports true for.
func (g *gen) find(root string, keep func(path string) bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(g.dir, root), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(g.dir, p)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); keep(rel) {
			out = append(out, rel)
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

func isJava(p string) bool { return strings.HasSuffix(p, ".java") }

// rt are the javac arguments that compile against the test class library.
var rt = []string{"-bootclasspath", "classes-rt", "-extdirs", ""}

// compile compiles the test class library, then the Java 6 classes.
func (g *gen) compile() error {
	// An empty boot class path keeps the JDK's classes out.
	empty := filepath.Join(g.build, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		return err
	}
	srcs, err := g.find("rt", isJava)
	if err != nil {
		return err
	}
	if err := g.javac(srcs, "-source", "1.6", "-target", "1.6", "-bootclasspath", empty, "-extdirs", "", "-d", "classes-rt"); err != nil {
		return err
	}

	// disasm/Jsr.java is compiled for older versions only.
	if srcs, err = g.find("src", func(p string) bool {
		return isJava(p) && !strings.HasPrefix(p, "src/old/") && !strings.HasPrefix(p, "src/run/") &&
			!strings.HasPrefix(p, "src/blob/") && filepath.Base(p) != "Jsr.java"
	}); err != nil {
		return err
	}
	if err := g.javac(srcs, "-source", "1.6", "-target", "1.6", "-d", "classes"); err != nil {
		return err
	}
	if err := g.blobs(); err != nil {
		return err
	}
	if srcs, err = g.find("src/run", isJava); err != nil {
		return err
	}
	return g.javac(srcs, slices.Concat([]string{"-source", "1.6", "-target", "1.6"}, rt, []string{"-d", "classes"})...)
}

// blobs writes src/run/Blobs.java: the classes for Java class loaders to
// define. src/blob/v2 changes some of the classes of v1, and is compiled
// on its own so that the v1 classes using them keep referring to the v1
// members.
func (g *gen) blobs() error {
	out := filepath.Join(g.build, "blobs")
	for _, v := range []string{"v1", "v2"} {
		srcs, err := g.find("src/blob/"+v, isJava)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(out, v), 0o755); err != nil {
			return err
		}
		if err := g.javac(srcs, slices.Concat([]string{"-source", "1.6", "-target", "1.6"}, rt, []string{"-d", filepath.Join(out, v)})...); err != nil {
			return err
		}
	}
	var classes []string
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".class") {
			rel, err := filepath.Rel(out, p)
			classes = append(classes, filepath.ToSlash(rel))
			return err
		}
		return err
	})
	if err != nil {
		return err
	}
	slices.Sort(classes)
	var s strings.Builder
	s.WriteString(`// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Code generated by internal/gentestdata from src/blob. DO NOT EDIT.

package run;

final class Blobs {
	private static final String[] FILES = {
`)
	for _, c := range classes {
		data, err := os.ReadFile(filepath.Join(out, c))
		if err != nil {
			return err
		}
		fmt.Fprintf(&s, "\t\t%q,\n\t\t\"%x\",\n", strings.TrimSuffix(c, ".class"), data)
	}
	s.WriteString(`	};

	// get returns the class file of version v ("v1" or "v2") of the
	// class with the binary name name, or null.
	static byte[] get(String v, String name) {
		String file = v + "/" + name.replace('.', '/');
		for (int i = 0; i < FILES.length; i += 2) {
			if (FILES[i].equals(file)) {
				return decode(FILES[i + 1]);
			}
		}
		return null;
	}

	private static byte[] decode(String hex) {
		byte[] b = new byte[hex.length() / 2];
		for (int i = 0; i < b.length; i++) {
			b[i] = (byte) (digit(hex.charAt(2 * i)) << 4 | digit(hex.charAt(2 * i + 1)));
		}
		return b;
	}

	private static int digit(char c) {
		return c <= '9' ? c - '0' : c - 'a' + 10;
	}
}
`)
	return os.WriteFile(filepath.Join(g.dir, "src/run/Blobs.java"), []byte(s.String()), 0o644)
}

// compileOld compiles src/old for the older class-file versions.
// -XDjsrlimit=0 makes javac write every finally block as a jsr/ret
// subroutine, which it only does for targets before 1.6.
func (g *gen) compileOld() error {
	old, err := g.find("src/old/run", func(p string) bool {
		return isJava(p) && filepath.Dir(p) == "src/old/run"
	})
	if err != nil {
		return err
	}
	for _, v := range oldVersions {
		src := "1.3"
		if v == "1.5" {
			src = "1.5"
		}
		d := "classes-old/" + v
		if err := os.Mkdir(filepath.Join(g.dir, d), 0o755); err != nil {
			return err
		}
		if err := g.javac([]string{"src/disasm/Jsr.java"}, "-source", src, "-target", v, "-XDjsrlimit=0", "-d", d); err != nil {
			return err
		}
		if err := g.javac(old, slices.Concat([]string{"-source", src, "-target", v, "-XDjsrlimit=0"}, rt, []string{"-d", d})...); err != nil {
			return err
		}
	}
	return nil
}

// javap writes javap's disassembly of each class, for the disassembler
// tests.
func (g *gen) javap() error {
	classes, err := g.find("classes", func(p string) bool { return strings.HasSuffix(p, ".class") })
	if err != nil {
		return err
	}
	write := func(cp, class, out string) error {
		o, e, exit, err := g.jdk.Output(g.dir, "javap", "-c", "-p", "-cp", cp, class)
		if err == nil && exit != 0 {
			err = fmt.Errorf("javap %s: exit status %d: %s", class, exit, e)
		}
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(g.dir, "javap", out), o, 0o644)
	}
	for _, c := range classes {
		name := strings.TrimSuffix(strings.TrimPrefix(c, "classes/"), ".class")
		if err := write("classes", name, strings.NewReplacer("/", ".", "$", "-").Replace(name)+".txt"); err != nil {
			return err
		}
	}
	for _, v := range []string{"1.1", "1.4", "1.5"} {
		if err := write("classes-old/"+v, "disasm.Jsr", "disasm.Jsr-"+v+".txt"); err != nil {
			return err
		}
	}
	return nil
}

// expected records the output and exit status of each program. They run
// with -Xss2m so that Exceptions' deliberate stack overflow is found well
// before HotSpot's own limits matter.
func (g *gen) expected() error {
	record := func(name, cp, class string, args ...string) error {
		o, e, exit, err := g.jdk.Output(g.dir, "java",
			slices.Concat([]string{"-Dfile.encoding=UTF-8", "-Xss2m", "-cp", cp, class}, args)...)
		if err != nil {
			return err
		}
		base := filepath.Join(g.dir, "expected", name)
		for ext, data := range map[string][]byte{".out": o, ".err": e, ".exit": fmt.Appendf(nil, "%d\n", exit)} {
			if err := os.WriteFile(base+ext, data, 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	runs, err := g.find("src/run", func(p string) bool { return isJava(p) && filepath.Dir(p) == "src/run" })
	if err != nil {
		return err
	}
	for _, f := range runs {
		var args []string
		switch class := "run." + strings.TrimSuffix(filepath.Base(f), ".java"); class {
		case "run.Blobs":
			continue
		case "run.Hello":
			args = []string{"one", "two words"}
			fallthrough
		default:
			if err := record(class, "classes", class, args...); err != nil {
				return err
			}
		}
	}
	for _, v := range oldVersions {
		if err := record("run.Finally-"+v, "classes-old/"+v, "run.Finally"); err != nil {
			return err
		}
	}
	return nil
}
