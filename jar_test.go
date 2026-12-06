// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/jars")

// buildJAR writes a zip archive of files, in name order and with a fixed
// time, so that the same files give the same bytes.
func buildJAR(t testing.TB, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate,
			Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func readFile(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fixtureJARs returns the JARs of testdata/jars: app.jar, whose manifest
// names run.JarMain as its main class and lib/greeting.jar as its class
// path, and lib/greeting.jar.
func fixtureJARs(t testing.TB) map[string][]byte {
	return map[string][]byte{
		"app.jar": buildJAR(t, map[string][]byte{
			"META-INF/MANIFEST.MF": []byte("Manifest-Version: 1.0\r\nMain-Class: run.JarMain\r\nClass-Path: lib/greeting.jar\r\n\r\n"),
			"run/JarMain.class":    readFile(t, "testdata/classes/run/JarMain.class"),
		}),
		"lib/greeting.jar": buildJAR(t, map[string][]byte{
			"run/lib/Greeting.class": readFile(t, "testdata/classes/run/lib/Greeting.class"),
		}),
	}
}

// TestJARFixtures checks that testdata/jars is what fixtureJARs builds
// from testdata/classes, or rewrites it with -update.
func TestJARFixtures(t *testing.T) {
	for name, data := range fixtureJARs(t) {
		file := filepath.Join("testdata/jars", name)
		if *update {
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, data, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if !bytes.Equal(readFile(t, file), data) {
			t.Errorf("%s is out of date: run go test -run TestJARFixtures -update", file)
		}
	}
}

// TestRunJAR runs testdata/jars/app.jar as java -jar does and compares its
// output with JDK 8's run of the same classes.
func TestRunJAR(t *testing.T) {
	path, jar, err := JARClassPath(os.DirFS("testdata/jars"), "app.jar", JARLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(path) != 2 || jar.MainClass() != "run.JarMain" || !slices.Equal(jar.ClassPath(), []string{"lib/greeting.jar"}) {
		t.Fatalf("class path of %d, main class %q, Class-Path %q", len(path), jar.MainClass(), jar.ClassPath())
	}
	var stdout bytes.Buffer
	vm := newTestVM(t, Options{Stdout: &stdout, ClassPath: path})
	if err := vm.Run(context.Background(), jar.MainClass(), nil); err != nil {
		t.Fatal(err)
	}
	want, _, _ := program{expected: "testdata/expected/run.JarMain"}.want(t)
	if got := stdout.String(); got != want {
		t.Fatalf("output %q, want %q", got, want)
	}
}

func TestJARLimits(t *testing.T) {
	ctx := context.Background()
	class := emptyClass("p/A", "java/lang/Object")
	small := buildJAR(t, map[string][]byte{"p/A.class": class, "p/B.class": class, "p/C.class": class})
	open := func(data []byte, l JARLimits) (*JAR, error) {
		return OpenJAR(bytes.NewReader(data), int64(len(data)), l)
	}
	if _, err := open(small, JARLimits{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		limits JARLimits
	}{
		{"archive size", JARLimits{MaxArchiveSize: int64(len(small)) - 1}},
		{"entries", JARLimits{MaxEntries: 2}},
		{"total size", JARLimits{MaxTotalSize: int64(3*len(class)) - 1}},
	} {
		if _, err := open(small, tc.limits); err == nil {
			t.Errorf("%s: no error", tc.name)
		}
	}

	// A large, well-compressed entry opens only within MaxEntrySize, so a
	// class loader reading it fails instead of inflating it.
	bomb := buildJAR(t, map[string][]byte{"p/A.class": make([]byte, 32<<20)})
	if len(bomb) > 1<<20 {
		t.Fatalf("bomb is %d bytes", len(bomb))
	}
	j, err := open(bomb, JARLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.ReadFile(j, "p/A.class"); err == nil {
		t.Fatal("read a 32 MiB entry")
	}
	vm := newTestVM(t, Options{ClassPath: []fs.FS{j}})
	_, err = vm.LoadClass(ctx, "p.A")
	wantException(t, err, "java/lang/NoClassDefFoundError")
	if _, err := open(bomb, JARLimits{MaxTotalSize: 16 << 20}); err == nil {
		t.Fatal("total size limit not applied")
	}

	// An entry whose header understates its size fails when read past it.
	liar := buildJAR(t, map[string][]byte{"p/A.class": class})
	shrink(t, liar, "p/A.class", 10)
	j, err = open(liar, JARLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if data, err := fs.ReadFile(j, "p/A.class"); err == nil {
		t.Fatalf("read %d bytes of an entry declared as 10", len(data))
	}
}

// shrink rewrites the uncompressed size of the entry name in a zip
// archive's local and central headers.
func shrink(t *testing.T, archive []byte, name string, size uint32) {
	t.Helper()
	n := 0
	for i := 0; i+46 < len(archive); i++ {
		switch binary.LittleEndian.Uint32(archive[i:]) {
		case 0x04034b50: // local file header: size at 22, name at 30
			if string(archive[i+30:i+30+len(name)]) == name {
				binary.LittleEndian.PutUint32(archive[i+22:], size)
				n++
			}
		case 0x02014b50: // central directory header: size at 24, name at 46
			if string(archive[i+46:i+46+len(name)]) == name {
				binary.LittleEndian.PutUint32(archive[i+24:], size)
				n++
			}
		}
	}
	if n != 2 {
		t.Fatalf("found %d headers of %s", n, name)
	}
}

func TestParseManifest(t *testing.T) {
	m, err := ParseManifest([]byte("Manifest-Version: 1.0\r\n" +
		"Main-Class: p.Ma\r\n in\r\n" + // continued
		"class-path: a.jar\n  b.jar\r" + // LF, then CR alone
		"Created-By: x\n" +
		"\n\n" +
		"Name: p/Main.class\n" +
		"SHA-256-Digest: abc\n" +
		"sha-256-digest: def\n" + // repeated in another case
		"\n" +
		"Name: p/Other.class\n" +
		"Sealed: true"))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Main.Get("MAIN-CLASS"); got != "p.Main" {
		t.Errorf("Main-Class %q", got)
	}
	if got := m.Main.Get("Class-Path"); got != "a.jar b.jar" {
		t.Errorf("Class-Path %q", got)
	}
	if len(m.Main) != 4 || len(m.Sections) != 2 {
		t.Errorf("main %v, sections %v", m.Main, m.Sections)
	}
	if s := m.Sections["p/Main.class"]; len(s) != 2 || s.Get("SHA-256-Digest") != "def" {
		t.Errorf("section %v", s)
	}
	if got := m.Sections["p/Other.class"].Get("sealed"); got != "true" {
		t.Errorf("Sealed %q", got)
	}

	if m, err := ParseManifest(nil); err != nil || len(m.Main) != 0 || m.Sections != nil {
		t.Errorf("empty manifest: %v, %v", m, err)
	}
	if m, err := ParseManifest([]byte("\n\nMain-Class: A\n")); err != nil || m.Main.Get("Main-Class") != "A" {
		t.Errorf("leading blank lines: %v, %v", m, err)
	}
	for _, bad := range []string{
		"Main-Class\n",
		"Main-Class:A\n",
		" continued\n",
		"-Bad: x\n",
		"Ba d: x\n",
		strings.Repeat("A", 71) + ": x\n",
		"Main-Class: A\n\nSealed: true\n", // a section without Name
	} {
		if _, err := ParseManifest([]byte(bad)); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestJARClassPath(t *testing.T) {
	jar := func(classPath string, classes ...string) *fstest.MapFile {
		files := map[string][]byte{}
		if classPath != "" {
			files["META-INF/MANIFEST.MF"] = []byte("Manifest-Version: 1.0\nClass-Path: " + classPath + "\n")
		}
		for _, c := range classes {
			files[c+".class"] = emptyClass(c, "java/lang/Object")
		}
		return &fstest.MapFile{Data: buildJAR(t, files)}
	}
	fsys := fstest.MapFS{
		"app/main.jar":      jar("lib/a.jar dir/ ../shared/b.jar missing.jar /abs.jar http://host/c.jar ../../escape.jar my%20lib.jar lib/a.jar", "p/Main"),
		"app/lib/a.jar":     jar("../../shared/b.jar", "p/A"), // relative to app/lib
		"shared/b.jar":      jar("../app/main.jar", "p/B"),    // a cycle
		"app/dir/p/D.class": &fstest.MapFile{Data: emptyClass("p/D", "java/lang/Object")},
		"app/my lib.jar":    jar("", "p/E"),
		"bad/main.jar":      jar("broken.jar"),
		"bad/broken.jar":    &fstest.MapFile{Data: []byte("not a zip")},
		"loop/main.jar":     jar("0.jar"),
	}
	for i := range 10 {
		fsys[filepath.ToSlash(filepath.Join("loop", strings.Repeat("x", i)+"0.jar"))] = jar(strings.Repeat("x", i+1) + "0.jar")
	}

	path, main, err := JARClassPath(fsys, "app/main.jar", JARLimits{})
	if err != nil {
		t.Fatal(err)
	}
	if main.MainClass() != "" || len(main.ClassPath()) != 9 {
		t.Fatalf("manifest %v", main.Manifest().Main)
	}
	// main.jar, lib/a.jar, shared/b.jar (from a.jar, depth first), dir/,
	// my lib.jar. b.jar's reference back to main.jar, the second
	// reference to b.jar and a.jar, and the missing, absolute and escaping
	// ones are skipped.
	var found []string
	for _, f := range path {
		for _, c := range []string{"p/Main", "p/A", "p/B", "p/D", "p/E"} {
			if _, err := fs.Stat(f, c+".class"); err == nil {
				found = append(found, c)
			}
		}
	}
	if want := []string{"p/Main", "p/A", "p/B", "p/D", "p/E"}; !slices.Equal(found, want) || len(path) != len(want) {
		t.Fatalf("class path finds %v in %d entries, want %v", found, len(path), want)
	}
	vm := newTestVM(t, Options{ClassPath: path})
	for _, c := range found {
		if _, err := vm.LoadClass(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}

	if _, _, err := JARClassPath(fsys, "bad/main.jar", JARLimits{}); err == nil {
		t.Error("broken archive on the class path: no error")
	}
	if _, _, err := JARClassPath(fsys, "loop/main.jar", JARLimits{MaxArchives: 5}); err == nil {
		t.Error("more than MaxArchives: no error")
	}
	if _, _, err := JARClassPath(fsys, "loop/main.jar", JARLimits{}); err != nil {
		t.Errorf("11 archives: %v", err)
	}
}

func FuzzJAR(f *testing.F) {
	f.Add(buildJAR(f, map[string][]byte{
		"META-INF/MANIFEST.MF": []byte("Main-Class: p.A\nClass-Path: b.jar\n\nName: p/A.class\nX: y\n"),
		"p/A.class":            emptyClass("p/A", "java/lang/Object"),
		"p/":                   nil,
	}))
	f.Add(readFile(f, "testdata/jars/app.jar"))
	limits := JARLimits{MaxArchiveSize: 1 << 20, MaxEntries: 64, MaxEntrySize: 1 << 16, MaxTotalSize: 1 << 20}
	f.Fuzz(func(t *testing.T, data []byte) {
		j, err := OpenJAR(bytes.NewReader(data), int64(len(data)), limits)
		if err != nil {
			return
		}
		_ = j.MainClass()
		_ = j.ClassPath()
		err = fs.WalkDir(j, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			data, err := fs.ReadFile(j, path)
			if err == nil && int64(len(data)) > limits.MaxEntrySize {
				t.Fatalf("%s: read %d bytes", path, len(data))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func FuzzManifest(f *testing.F) {
	f.Add([]byte("Manifest-Version: 1.0\r\nMain-Class: p.Ma\r\n in\r\n\r\nName: a\r\nX: y\r\n"))
	f.Add([]byte("A: b\rC: d\r\rName: x\r"))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := ParseManifest(data)
		if err != nil {
			return
		}
		for name, s := range m.Sections {
			if s.Get("Name") != name {
				t.Fatalf("section %q has Name %q", name, s.Get("Name"))
			}
		}
	})
}
