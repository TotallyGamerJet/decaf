// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// javapCases pairs each class file with the javap -c -p listing that
// internal/gentestdata made of it.
func javapCases(t *testing.T) map[string]string {
	t.Helper()
	cases := map[string]string{}
	err := filepath.WalkDir("testdata/classes", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".class") {
			return err
		}
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(path), "testdata/classes/"), ".class")
		name = strings.NewReplacer("/", ".", "$", "-").Replace(name)
		cases[path] = filepath.Join("testdata/javap", name+".txt")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.1", "1.4", "1.5"} {
		cases["testdata/classes-old/"+v+"/disasm/Jsr.class"] = "testdata/javap/disasm.Jsr-" + v + ".txt"
	}
	return cases
}

func disassemble(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cf, err := ParseClassFile(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var buf bytes.Buffer
	if err := cf.Disassemble(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// TestDisassembleJavap compares the disassembler with the javap output
// kept in testdata/javap.
func TestDisassembleJavap(t *testing.T) {
	for class, want := range javapCases(t) {
		t.Run(filepath.Base(want), func(t *testing.T) {
			w, err := os.ReadFile(want)
			if err != nil {
				t.Fatal(err)
			}
			diffLines(t, disassemble(t, class), string(w))
		})
	}
}

// TestDisassembleJavapLive compares the disassembler with a javap run now,
// when JAVAP names one. A javap newer than Java 8 formats some things
// differently, so this is for checking a JDK 8 javap or for reading.
func TestDisassembleJavapLive(t *testing.T) {
	javap := os.Getenv("JAVAP")
	if javap == "" {
		t.Skip("JAVAP is not set")
	}
	for class := range javapCases(t) {
		t.Run(class, func(t *testing.T) {
			out, err := exec.Command(javap, "-c", "-p", class).Output()
			if err != nil {
				t.Fatal(err)
			}
			diffLines(t, disassemble(t, class), string(out))
		})
	}
}

// diffLines reports the first lines where got and want differ.
func diffLines(t *testing.T, got, want string) {
	t.Helper()
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	bad := 0
	for i := 0; i < max(len(g), len(w)) && bad < 10; i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			t.Errorf("line %d:\n got %q\nwant %q", i+1, gl, wl)
			bad++
		}
	}
}
