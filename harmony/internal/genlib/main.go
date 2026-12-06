// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Command genlib regenerates harmony.jar and icu4j.jar, the class library
// package harmony embeds, and tables.go, the data of the natives that
// stand in for ICU4J in java.lang and java.util. It compiles, with the
// javac of JDK 8 (see package jdk) to class-file version 50:
//
//   - classlib/harmony, the Apache Harmony sources the library uses;
//   - java, the kernel classes written for this VM;
//   - the classlib/icu4j sources they need, and the ICU4J classes the
//     library loads only by name (icuReflective).
//
// The other files of classlib/harmony and classlib/icu4j are packaged
// beside the classes as resources. tables.go is made from what Dump.java
// reads from the compiled ICU4J. Run it in the harmony directory, as go
// generate does:
//
//	go generate -run genlib ./harmony
package main

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/TotallyGamerJet/decaf/internal/jdk"
)

const (
	harmonySrc = "classlib/harmony"
	icuSrc     = "classlib/icu4j"
)

// ICU4J classes the library loads only by name, which compiling ICU4J
// from its source path would leave out.
var icuReflective = []string{
	"com/ibm/icu/impl/ICUCurrencyDisplayInfoProvider",
	"com/ibm/icu/impl/ICUCurrencyMetaInfo",
	"com/ibm/icu/impl/ICULangDataTables",
	"com/ibm/icu/impl/ICURegionDataTables",
	"com/ibm/icu/impl/TimeZoneNamesFactoryImpl",
	"com/ibm/icu/text/BreakIteratorFactory",
	"com/ibm/icu/text/CollatorServiceShim",
	"com/ibm/icu/text/NumberFormatServiceShim",
	"com/ibm/icu/text/RBNFChinesePostProcessor",
	"com/ibm/icu/text/RbnfScannerProviderImpl",
	"com/ibm/icu/util/CalendarServiceShim",
	"com/ibm/icu/util/CurrencyServiceShim",
}

// The MS-DOS date and time of every file in the archives, 2000-01-01
// 00:00, so that they depend only on their contents.
const (
	dosDate = (2000-1980)<<9 | 1<<5 | 1
	dosTime = 0
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("genlib: ")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) (err error) {
	b, err := os.MkdirTemp(".", "build.")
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

	classes := filepath.Join(b, "classes")
	if err := compile(j, b, classes); err != nil {
		return err
	}
	if err := writeArchives(classes); err != nil {
		return err
	}

	// The natives' tables, from ICU4J's data.
	dump := filepath.Join(b, "dump")
	if err := os.Mkdir(dump, 0o755); err != nil {
		return err
	}
	if err := j.Run(".", "javac", "-nowarn", "-cp", classes, "-d", dump, "internal/genlib/Dump.java"); err != nil {
		return err
	}
	out, errOut, exit, err := j.Output(".", "java", "-cp", j.ClassPath(dump, classes), "Dump")
	if err != nil {
		return err
	}
	if exit != 0 {
		return fmt.Errorf("java Dump: exit status %d: %s", exit, errOut)
	}
	dumpFile := filepath.Join(b, "dump.txt")
	if err := os.WriteFile(dumpFile, out, 0o644); err != nil {
		return err
	}
	if err := writeTables(dumpFile, "tables.go"); err != nil {
		return err
	}
	info, err := os.Stat("tables.go")
	if err != nil {
		return err
	}
	log.Printf("tables.go: %d bytes", info.Size())
	return nil
}

// files returns the paths, relative to root, of the files under it that
// keep reports true for.
func files(root string, keep func(rel string) bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); keep(rel) {
			out = append(out, rel)
		}
		return nil
	})
	return out, err
}

func isJava(rel string) bool { return strings.HasSuffix(rel, ".java") }

// compile compiles the library into classes and copies the resources
// beside them.
func compile(j *jdk.JDK, b, classes string) error {
	harmony, err := files(harmonySrc, isJava)
	if err != nil {
		return err
	}
	ours, err := files("java", isJava)
	if err != nil {
		return err
	}
	var srcs []string
	for _, f := range harmony {
		srcs = append(srcs, harmonySrc+"/"+f)
	}
	for _, f := range ours {
		srcs = append(srcs, "java/"+f)
	}
	slices.Sort(srcs)
	for _, c := range icuReflective {
		srcs = append(srcs, icuSrc+"/"+c+".java")
	}
	list := filepath.Join(b, "sources")
	if err := os.WriteFile(list, []byte(strings.Join(srcs, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	// An empty boot class path keeps the JDK's classes out.
	empty := filepath.Join(b, "empty")
	for _, d := range []string{empty, classes} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := j.Run(".", "javac", "-J-Xmx3g", "-nowarn", "-encoding", "UTF-8", "-source", "1.6", "-target", "1.6",
		"-g:source,lines", "-bootclasspath", empty, "-extdirs", empty, "-sourcepath", icuSrc,
		"-implicit:class", "-Xmaxerrs", "1000", "-d", classes, "@"+list); err != nil {
		return err
	}
	for _, src := range []string{harmonySrc, icuSrc} {
		if err := copyTree(src, classes, func(rel string) bool { return !isJava(rel) }); err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies the files under src that keep reports true for to the
// same places under dst.
func copyTree(src, dst string, keep func(rel string) bool) error {
	names, err := files(src, keep)
	if err != nil {
		return err
	}
	for _, f := range names {
		if err := copyFile(filepath.Join(src, f), filepath.Join(dst, f)); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// writeArchives writes the classes and resources in classes to two
// archives: harmony.jar, and ICU4J in icu4j.jar so that an embedder can
// leave it out. Their entries are in a fixed order with a fixed time.
func writeArchives(classes string) error {
	all, err := files(classes, func(string) bool { return true })
	if err != nil {
		return err
	}
	slices.Sort(all)
	var core, icu []string
	for _, f := range all {
		if strings.HasPrefix(f, "com/ibm/icu/") {
			icu = append(icu, f)
		} else {
			core = append(core, f)
		}
	}
	for _, a := range []struct {
		name  string
		files []string
	}{{"harmony.jar", core}, {"icu4j.jar", icu}} {
		if err := writeJar(a.name, classes, a.files); err != nil {
			return err
		}
		log.Printf("%s: %d files", a.name, len(a.files))
	}
	return nil
}

func writeJar(name, dir string, names []string) (err error) {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	bw := bufio.NewWriter(f)
	zw := zip.NewWriter(bw)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil {
			return err
		}
		h := &zip.FileHeader{Name: path.Clean(n), Method: zip.Deflate}
		// The MS-DOS time alone: Modified would add an extended
		// timestamp to every entry.
		h.ModifiedDate, h.ModifiedTime = dosDate, dosTime //nolint:staticcheck // see above
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return bw.Flush()
}
