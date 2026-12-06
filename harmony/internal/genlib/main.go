// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

// Command genlib regenerates harmony.jar and icu4j.jar, the class library
// package harmony embeds, and tables.go, the data of the natives that
// stand in for ICU4J in java.lang and java.util, from pinned upstream
// sources:
//
//   - Apache Harmony's class library (Java SE 6 branch) at harmonyCommit,
//     the modules in modules, fetched with git into upstream/harmony;
//   - ICU4J icuVersion from Maven Central, checked against its SHA-1, into
//     upstream/icu4j (sources) and upstream/icu4j-bin (its data);
//   - the kernel classes in java/, written for this VM, replacing
//     Harmony's luni-kernel and security-kernel stubs;
//   - the patches in patches/, applied to the upstream sources.
//
// The sources are compiled by the javac of JDK 8 (see package jdk) to
// class-file version 50. tables.go is made from what Dump.java reads from
// ICU4J. Besides a JDK 8 or Docker, it needs git and the network the first
// time. Run it in the harmony directory, as go generate does:
//
//	go generate -run genlib ./harmony
package main

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"crypto/sha1"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/TotallyGamerJet/decaf/internal/jdk"
)

const (
	harmonyRepo   = "https://github.com/apache/harmony.git"
	harmonyCommit = "724deb045a85b722c961d8b5a83ac7a697319441"
	icuVersion    = "4.8.2"
	icuURL        = "https://repo1.maven.org/maven2/com/ibm/icu/icu4j/" + icuVersion
	icuSrcSHA1    = "75b22b2e516ede3eb17db9a0a5b61cd71b3f3701"
	icuBinSHA1    = "4333aba81e47ec3ecb8472802fc8a503c39d2fe8"
	up            = "upstream"
	modulesDir    = up + "/harmony/classlib/modules"
)

var (
	// The Harmony modules in the library. Kernel modules are listed
	// apart: their classes come from java/ unless kernelReused names them.
	modules       = strings.Fields("luni nio nio_char math archive security regex text annotation concurrent misc logging auth crypto suncompat")
	kernelModules = []string{"luni-kernel", "security-kernel"}

	// Kernel files whose upstream implementation is complete and used as
	// is.
	kernelReused = []string{
		"java/lang/StackTraceElement.java",
		"java/security/AccessController.java",
		"java/security/AccessControlContext.java",
	}

	// Single files taken from modules otherwise left out.
	extra = []string{
		"beans/src/main/java/java/beans/PropertyChangeListener.java",
		"beans/src/main/java/java/beans/PropertyChangeEvent.java",
		"beans/src/main/java/java/beans/PropertyChangeSupport.java",
		"beans/src/main/java/java/beans/PropertyChangeListenerProxy.java",
		"beans/src/main/java/java/beans/IndexedPropertyChangeEvent.java",
	}

	// ICU4J classes it loads only by name, which compiling it from its
	// source path would leave out.
	icuReflective = []string{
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

	// Upstream files left out, matched against their paths: they need
	// APIs outside the library (AWT, JNDI, XML, javax.tools, SSL, JMX) or
	// native code this VM does not provide (epoll), or the patched classes
	// no longer use them (TimeZones).
	exclude = regexp.MustCompile(strings.Join([]string{
		`/protocol/https?/`,
		`/java/net/SecureCacheResponse\.java`,
		`/java/util/jar/Pack200\.java`,
		`/suncompat/.*/sun/awt/`,
		`/suncompat/.*/sun/rmi/`,
		`/suncompat/.*/com/sun/`,
		`/org/apache/harmony/auth/module/`,
		`/DialogCallbackHandler\.java`,
		`/LdapPrincipal\.java`,
		`/javax/annotation/processing/`,
		`/javax/lang/model/`,
		`/Epoll[A-Za-z]*\.java`,
		`/java/util/TimeZones\.java`,
	}, "|"))
)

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
	if err := fetchHarmony(ctx); err != nil {
		return err
	}
	if err := fetchICU(ctx); err != nil {
		return err
	}
	for _, p := range []struct{ glob, dir string }{
		{"patches/harmony/*.patch", up + "/harmony"},
		{"patches/icu4j/*.patch", up + "/icu4j"},
	} {
		patches, err := filepath.Glob(p.glob)
		if err != nil {
			return err
		}
		for _, f := range patches {
			if err := applyPatch(p.dir, f); err != nil {
				return err
			}
		}
	}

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

	if err := compile(j, b); err != nil {
		return err
	}
	if err := writeArchives(b); err != nil {
		return err
	}
	for src, dst := range map[string]string{
		up + "/harmony/classlib/LICENSE":  "LICENSE",
		up + "/harmony/classlib/NOTICE":   "NOTICE",
		up + "/icu4j/license.html":        "ICU-LICENSE.html",
		up + "/icu4j/unicode-license.txt": "ICU-UNICODE-LICENSE.txt",
	} {
		// The jars' redistribution requires these to accompany them.
		if err := copyFile(src, dst); err != nil {
			return err
		}
	}

	// The natives' tables, from ICU4J's data.
	icuJar := up + "/icu4j-" + icuVersion + ".jar"
	dump := filepath.Join(b, "dump")
	if err := os.Mkdir(dump, 0o755); err != nil {
		return err
	}
	if err := j.Run(".", "javac", "-nowarn", "-cp", icuJar, "-d", dump, "internal/genlib/Dump.java"); err != nil {
		return err
	}
	out, errOut, exit, err := j.Output(".", "java", "-cp", j.ClassPath(icuJar, dump), "Dump")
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

// git runs git with args, its output going to standard error.
func git(ctx context.Context, args ...string) error {
	c := exec.CommandContext(ctx, "git", args...)
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// fetchHarmony makes upstream/harmony a sparse, blobless clone of
// Harmony, reset to harmonyCommit so that the patches apply to pristine
// files.
func fetchHarmony(ctx context.Context) error {
	dir := up + "/harmony"
	if _, err := os.Stat(dir + "/.git"); err != nil {
		if err := os.MkdirAll(up, 0o755); err != nil {
			return err
		}
		if err := git(ctx, "clone", "-q", "--filter=blob:none", "--no-checkout", "--sparse", harmonyRepo, dir); err != nil {
			return err
		}
	}
	sparse := []string{"sparse-checkout", "set", "--no-cone", "/classlib/LICENSE", "/classlib/NOTICE"}
	for _, m := range slices.Concat(modules, kernelModules) {
		sparse = append(sparse, "/classlib/modules/"+m+"/src/main/java/")
	}
	for _, f := range extra {
		sparse = append(sparse, "/classlib/modules/"+f)
	}
	if err := git(ctx, slices.Concat([]string{"-C", dir}, sparse)...); err != nil {
		return err
	}
	if err := git(ctx, "-C", dir, "-c", "advice.detachedHead=false", "checkout", "-q", "-f", harmonyCommit); err != nil {
		return err
	}
	return git(ctx, "-C", dir, "clean", "-q", "-f", "-d")
}

// fetchICU downloads ICU4J's source and binary jars, if they are not
// there already, and unpacks the sources into upstream/icu4j and the
// binary jar's data into upstream/icu4j-bin.
func fetchICU(ctx context.Context) error {
	src := up + "/icu4j-" + icuVersion + "-sources.jar"
	bin := up + "/icu4j-" + icuVersion + ".jar"
	if err := fetch(ctx, icuURL+"/icu4j-"+icuVersion+"-sources.jar", src, icuSrcSHA1); err != nil {
		return err
	}
	if err := fetch(ctx, icuURL+"/icu4j-"+icuVersion+".jar", bin, icuBinSHA1); err != nil {
		return err
	}
	for _, d := range []string{up + "/icu4j", up + "/icu4j-bin"} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	if err := unzip(src, up+"/icu4j", ""); err != nil {
		return err
	}
	return unzip(bin, up+"/icu4j-bin", "com/ibm/icu/impl/data/")
}

// fetch downloads url to file unless file is there with the SHA-1 sum.
func fetch(ctx context.Context, url, file, sum string) error {
	if s, err := sha1File(file); err == nil && s == sum {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read only
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	part := file + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return fmt.Errorf("%s: %w", url, err)
	}
	if s, err := sha1File(part); err != nil || s != sum {
		return fmt.Errorf("%s: SHA-1 mismatch", url)
	}
	return os.Rename(part, file)
}

func sha1File(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // read only
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// unzip extracts the files of an archive whose names start with prefix
// into dir.
func unzip(archive, dir, prefix string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // read only
	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, prefix) || strings.HasSuffix(f.Name, "/") {
			continue
		}
		if !filepath.IsLocal(f.Name) {
			return fmt.Errorf("%s: bad name %q", archive, f.Name)
		}
		if err := extract(f, filepath.Join(dir, filepath.FromSlash(f.Name))); err != nil {
			return fmt.Errorf("%s: %w", archive, err)
		}
	}
	return nil
}

func extract(f *zip.File, name string) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close() //nolint:errcheck // read only
	w, err := os.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, rc)
	if e := w.Close(); err == nil {
		err = e
	}
	return err
}

// srcRoots returns a module's source roots: its common and unix trees,
// or its whole tree.
func srcRoots(module string) []string {
	d := modulesDir + "/" + module + "/src/main/java"
	if info, err := os.Stat(d + "/common"); err == nil && info.IsDir() {
		return []string{d + "/common", d + "/unix"}
	}
	return []string{d}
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

// sources returns the files to compile: each module's sources, less the
// exclusions and the files java/ replaces, then java/, then the ICU4J
// classes loaded by name.
func sources() ([]string, error) {
	ours, err := files("java", isJava)
	if err != nil {
		return nil, err
	}
	slices.Sort(ours)
	replaced := map[string]bool{}
	for _, f := range ours {
		replaced[f] = true
	}
	var list, stubs []string
	add := func(root, rel string) {
		if p := root + "/" + rel; !replaced[rel] && !exclude.MatchString(p) {
			list = append(list, p)
		}
	}
	for _, m := range modules {
		for _, r := range srcRoots(m) {
			names, err := files(r, isJava)
			if err != nil {
				return nil, err
			}
			for _, f := range names {
				add(r, f)
			}
		}
	}
	for _, f := range extra {
		m, rel, _ := strings.Cut(f, "/src/main/java/")
		add(modulesDir+"/"+m+"/src/main/java", rel)
	}
	for _, m := range kernelModules {
		r := modulesDir + "/" + m + "/src/main/java"
		names, err := files(r, isJava)
		if err != nil {
			return nil, err
		}
		for _, f := range names {
			switch {
			case replaced[f]:
			case slices.Contains(kernelReused, f):
				add(r, f)
			default:
				stubs = append(stubs, m+"/"+f)
			}
		}
	}
	if len(stubs) > 0 {
		slices.Sort(stubs)
		return nil, fmt.Errorf("kernel stubs neither replaced in java/ nor listed in kernelReused:\n%s", strings.Join(stubs, "\n"))
	}
	slices.Sort(list)
	for _, f := range ours {
		list = append(list, "java/"+f)
	}
	for _, c := range icuReflective {
		list = append(list, up+"/icu4j/"+c+".java")
	}
	return list, nil
}

// compile compiles the sources into b/classes and copies the resources
// beside them: the non-Java files of the source trees (message catalogs
// and such) and ICU4J's data.
func compile(j *jdk.JDK, b string) error {
	srcs, err := sources()
	if err != nil {
		return err
	}
	list := filepath.Join(b, "sources")
	if err := os.WriteFile(list, []byte(strings.Join(srcs, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	empty, classes := filepath.Join(b, "empty"), filepath.Join(b, "classes")
	for _, d := range []string{empty, classes} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := j.Run(".", "javac", "-J-Xmx3g", "-nowarn", "-encoding", "UTF-8", "-source", "1.6", "-target", "1.6",
		"-g:source,lines", "-bootclasspath", empty, "-extdirs", empty, "-sourcepath", up+"/icu4j",
		"-implicit:class", "-Xmaxerrs", "1000", "-d", classes, "@"+list); err != nil {
		return err
	}
	for _, m := range slices.Concat(modules, kernelModules) {
		for _, r := range srcRoots(m) {
			if err := copyTree(r, classes, func(rel string) bool { return !isJava(rel) }); err != nil {
				return err
			}
		}
	}
	return copyTree(up+"/icu4j-bin", classes, icuDataUsed)
}

// icuDataUsed reports whether the library uses an ICU4J data file: not
// those of the classes it leaves out, transliteration, spoof checking and
// the StringPrep profiles but IDN's.
func icuDataUsed(rel string) bool {
	base := path.Base(rel)
	switch {
	case strings.Contains(rel, "/translit/"), base == "confusables.cfu":
		return false
	case strings.HasPrefix(base, "rfc") && strings.HasSuffix(base, ".spp"):
		return base == "rfc3491.spp"
	}
	return true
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

// writeArchives writes the classes and resources in b/classes to two
// archives: harmony.jar, and ICU4J in icu4j.jar so that an embedder can
// leave it out. Their entries are in a fixed order with a fixed time.
func writeArchives(b string) error {
	classes := filepath.Join(b, "classes")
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
