// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Command gentestdata rebuilds the fixtures in harmony/testdata with the
// JDK 8 of package jdk. Run it in the harmony directory, after genlib, as
// go generate does:
//
//	go generate -run gentestdata ./harmony
//
// Outputs, all committed:
//
//	classes/     src/ compiled for Java 6 (class-file version 50) against
//	             ../harmony.jar, with its other files copied beside the
//	             classes
//	expected/    the stdout, stderr and exit status of each program in
//	             src/lib when the JDK 8 java command runs it in an empty
//	             working directory, the en_US locale and the GMT time zone
//	strictmath/expected.txt
//	             StrictMath results from strictmath/Gen.java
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

// The options of every java command.
var java = []string{"-Dfile.encoding=UTF-8", "-Duser.language=en", "-Duser.country=US", "-Duser.timezone=GMT"}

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
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	for _, d := range []string{"classes", "expected"} {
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
	j, err := jdk.Start(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if e := j.Close(); err == nil {
			err = e
		}
	}()

	// Compiled against the Harmony library, so that a program cannot use
	// an API that Java 6 lacks; the JDK runs the classes on its own
	// library.
	srcs, err := find(dir, "src", func(p string) bool { return strings.HasSuffix(p, ".java") })
	if err != nil {
		return err
	}
	list := filepath.Join(b, "sources")
	if err := os.WriteFile(list, []byte(strings.Join(srcs, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if err := j.Run(dir, "javac", "-nowarn", "-encoding", "UTF-8", "-g", "-source", "1.6", "-target", "1.6",
		"-bootclasspath", j.ClassPath("../harmony.jar", "../icu4j.jar"), "-extdirs", "", "-d", "classes", "@"+list); err != nil {
		return err
	}
	resources, err := find(dir, "src", func(p string) bool { return !strings.HasSuffix(p, ".java") })
	if err != nil {
		return err
	}
	for _, r := range resources {
		data, err := os.ReadFile(filepath.Join(dir, r))
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, "classes", strings.TrimPrefix(r, "src/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}

	libs, err := find(dir, "src/lib", func(p string) bool {
		return strings.HasSuffix(p, ".java") && filepath.Dir(p) == "src/lib"
	})
	if err != nil {
		return err
	}
	for _, f := range libs {
		if err := expected(j, dir, b, "lib."+strings.TrimSuffix(filepath.Base(f), ".java")); err != nil {
			return err
		}
	}

	gen := filepath.Join(b, "strictmath")
	if err := os.Mkdir(gen, 0o755); err != nil {
		return err
	}
	if err := j.Run(dir, "javac", "-nowarn", "-encoding", "UTF-8", "-g", "-d", gen, "strictmath/Gen.java"); err != nil {
		return err
	}
	out, errOut, exit, err := j.Output(dir, "java", slices.Concat(java, []string{"-cp", gen, "Gen"})...)
	if err == nil && exit != 0 {
		err = fmt.Errorf("java Gen: exit status %d: %s", exit, errOut)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "strictmath/expected.txt"), out, 0o644)
}

// expected records the output and exit status of a program, run in an
// empty working directory, which it may change.
func expected(j *jdk.JDK, dir, b, class string) error {
	work, err := os.MkdirTemp(b, "work.")
	if err != nil {
		return err
	}
	o, e, exit, err := j.Output(work, "java", slices.Concat(java, []string{"-cp", filepath.Join(dir, "classes"), class})...)
	if err != nil {
		return err
	}
	base := filepath.Join(dir, "expected", class)
	for ext, data := range map[string][]byte{".out": o, ".err": e, ".exit": fmt.Appendf(nil, "%d\n", exit)} {
		if err := os.WriteFile(base+ext, data, 0o644); err != nil {
			return err
		}
	}
	return os.RemoveAll(work)
}

// find returns the sorted paths, relative to dir, of the files under
// dir/root that keep reports true for.
func find(dir, root string, keep func(path string) bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(dir, root), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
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
