// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// newTestVM makes a VM on the test class library in testdata/classes-rt,
// with the natives that library leaves to the harness, and closes it when
// the test ends.
func newTestVM(t testing.TB, opts Options, classPath ...fs.FS) *VM {
	t.Helper()
	opts.BootClassPath = append([]fs.FS{os.DirFS("testdata/classes-rt")}, opts.BootClassPath...)
	opts.ClassPath = append(opts.ClassPath, classPath...)
	vm, err := NewVM(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := vm.Close(); err != nil {
			t.Error(err)
		}
	})
	registerTestNatives(t, vm)
	return vm
}

// registerTestNatives registers Float.toString and Double.toString, which
// the test class library declares native.
func registerTestNatives(t testing.TB, vm *VM) {
	t.Helper()
	str := func(th *Thread, s string) (Value, error) {
		o, err := th.NewString(s)
		return Ref(o), err
	}
	if err := vm.RegisterNative("java/lang/Double", "toString", "(D)Ljava/lang/String;", func(th *Thread, a []Value) (Value, error) {
		return str(th, javaDouble(a[0].Double()))
	}); err != nil {
		t.Fatal(err)
	}
	if err := vm.RegisterNative("java/lang/Float", "toString", "(F)Ljava/lang/String;", func(th *Thread, a []Value) (Value, error) {
		return str(th, javaFloat(a[0].Float()))
	}); err != nil {
		t.Fatal(err)
	}
}

// mustString makes a Java string for test arguments.
func mustString(t *Thread, s string) *Object {
	o, err := t.NewString(s)
	if err != nil {
		panic(err)
	}
	return o
}

// exitCode turns the result of Run into the exit status the java command
// would give.
func exitCode(err error) (int, error) {
	var exit *ExitError
	var ex *Exception
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &exit):
		return exit.Code, nil
	case errors.As(err, &ex):
		return 1, nil
	}
	return -1, err
}

// program is a program in testdata/src/run or testdata/src/old/run, and
// where its expected output is.
type program struct {
	name     string // expected/<name>.out
	class    string
	dir      string // class path, under testdata
	args     []string
	expected string
}

func programs(t *testing.T) []program {
	files, err := filepath.Glob("testdata/expected/*.out")
	if err != nil || len(files) == 0 {
		t.Fatalf("no expected output: %v", err)
	}
	var ps []program
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".out")
		p := program{name: name, class: name, dir: "classes", expected: strings.TrimSuffix(f, ".out")}
		if class, v, ok := strings.Cut(name, "-"); ok {
			p.class, p.dir = class, "classes-old/"+v
		}
		if p.class == "run.Hello" {
			p.args = []string{"one", "two words"} // as internal/gentestdata passes them
		}
		ps = append(ps, p)
	}
	return ps
}

func (p program) want(t *testing.T) (stdout, stderr string, code int) {
	read := func(ext string) string {
		b, err := os.ReadFile(p.expected + ext)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	code, err := strconv.Atoi(strings.TrimSpace(read(".exit")))
	if err != nil {
		t.Fatal(err)
	}
	return read(".out"), read(".err"), code
}

// TestPrograms runs each test program and compares its output and exit
// status with what the JDK 8 java command gave (testdata/expected).
func TestPrograms(t *testing.T) {
	for _, p := range programs(t) {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			wantOut, wantErr, wantCode := p.want(t)
			var stdout, stderr bytes.Buffer
			vm := newTestVM(t, Options{Stdout: &stdout, Stderr: &stderr}, os.DirFS(filepath.Join("testdata", p.dir)))
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			code, err := exitCode(vm.Run(ctx, p.class, p.args))
			if err != nil {
				t.Fatalf("Run: %v\nstderr:\n%s", err, stderr.String())
			}
			if code != wantCode {
				t.Errorf("exit status %d, want %d", code, wantCode)
			}
			if got := stdout.String(); got != wantOut {
				t.Errorf("stdout differs:\n%s", outputDiff(got, wantOut))
			}
			if got := stderr.String(); got != wantErr {
				t.Errorf("stderr differs:\n%s", outputDiff(got, wantErr))
			}
		})
	}
}

// TestProgramsOracle runs the test programs on a Java 8 java command named
// by the JAVA environment variable and checks that the expected output is
// still what it gives. Later Java versions print some exceptions and
// floating-point numbers differently.
func TestProgramsOracle(t *testing.T) {
	java := os.Getenv("JAVA")
	if java == "" {
		t.Skip("JAVA is not set")
	}
	for _, p := range programs(t) {
		t.Run(p.name, func(t *testing.T) {
			wantOut, wantErr, wantCode := p.want(t)
			args := append([]string{"-Dfile.encoding=UTF-8", "-Xss2m", "-cp", filepath.Join("testdata", p.dir), p.class}, p.args...)
			cmd := exec.Command(java, args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != wantCode || stdout.String() != wantOut || stderr.String() != wantErr {
				t.Errorf("%s gives different output: status %d\nstdout:\n%s\nstderr:\n%s", java, code,
					outputDiff(stdout.String(), wantOut), outputDiff(stderr.String(), wantErr))
			}
		})
	}
}

// outputDiff reports the first lines where got and want differ.
func outputDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	var b strings.Builder
	n := 0
	for i := 0; i < max(len(g), len(w)) && n < 10; i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			b.WriteString("line " + strconv.Itoa(i+1) + ":\n  got:  " + strconv.Quote(gl) + "\n  want: " + strconv.Quote(wl) + "\n")
			n++
		}
	}
	return b.String()
}
