// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TotallyGamerJet/decaf"
	"github.com/TotallyGamerJet/decaf/harmony"
)

// newVM makes a VM on the Harmony class library with the natives
// installed, the given class path and, as its file system, a new empty
// directory.
func newVM(t testing.TB, opts decaf.Options, classPath ...fs.FS) *decaf.VM {
	t.Helper()
	boot, err := harmony.BootClassPath()
	if err != nil {
		t.Fatal(err)
	}
	return newVMOn(t, boot, opts, classPath...)
}

// newVMOn is newVM with the given boot class path.
func newVMOn(t testing.TB, boot []fs.FS, opts decaf.Options, classPath ...fs.FS) *decaf.VM {
	t.Helper()
	opts.BootClassPath = boot
	opts.ClassPath = append(opts.ClassPath, classPath...)
	vm, err := decaf.NewVM(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := vm.Close(); err != nil {
			t.Error(err)
		}
	})
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := harmony.Install(vm, harmony.Options{FS: harmony.RootFS(root)}); err != nil {
		t.Fatal(err)
	}
	return vm
}

func exitCode(err error) (int, error) {
	var exit *decaf.ExitError
	var ex *decaf.Exception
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

// TestPrograms runs the programs in testdata/src/lib, which exercise the
// class library, and the decaf package's own test programs (../testdata) on
// the Harmony class library, and compares their output and exit status
// with what JDK 8 gave.
func TestPrograms(t *testing.T) {
	own, err := filepath.Glob("testdata/expected/*.out")
	if err != nil || len(own) == 0 {
		t.Fatalf("no expected output: %v", err)
	}
	core, err := filepath.Glob("../testdata/expected/*.out")
	if err != nil || len(core) == 0 {
		t.Fatalf("no expected output: %v", err)
	}
	for _, f := range append(own, core...) {
		name := strings.TrimSuffix(filepath.Base(f), ".out")
		base := strings.TrimSuffix(f, ".out")
		root := filepath.Dir(filepath.Dir(f))
		class, dir := name, "classes"
		if c, v, ok := strings.Cut(name, "-"); ok {
			class, dir = c, "classes-old/"+v
		}
		var args []string
		if class == "run.Hello" {
			args = []string{"one", "two words"} // as internal/gentestdata passes them
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runProgram(t, newVM, base, root, dir, class, args)
		})
	}
}

// TestWithoutICU runs a program that uses java.lang and java.util's
// Unicode, locale, currency, calendar and time zone data on harmony.jar
// alone: only java.text and what uses it need icu4j.jar.
func TestWithoutICU(t *testing.T) {
	boot, err := harmony.BootClassPath()
	if err != nil {
		t.Fatal(err)
	}
	harmonyOnly := func(t testing.TB, opts decaf.Options, classPath ...fs.FS) *decaf.VM {
		return newVMOn(t, boot[:1], opts, classPath...)
	}
	runProgram(t, harmonyOnly, "testdata/expected/lib.Intl", "testdata", "classes", "lib.Intl", nil)
}

// runProgram runs class from root/dir on a VM from newVM and compares its
// output and exit status with base.out, base.err and base.exit.
func runProgram(t *testing.T, newVM func(testing.TB, decaf.Options, ...fs.FS) *decaf.VM, base, root, dir, class string, args []string) {
	read := func(ext string) string {
		b, err := os.ReadFile(base + ext)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	wantCode, err := strconv.Atoi(strings.TrimSpace(read(".exit")))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	vm := newVM(t, decaf.Options{Stdout: &stdout, Stderr: &stderr}, os.DirFS(filepath.Join(root, dir)))
	timeout := 2 * time.Minute
	if d, err := time.ParseDuration(os.Getenv("JVM_PROGRAM_TIMEOUT")); err == nil {
		timeout = d
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	code, err := exitCode(vm.Run(ctx, class, args))
	if err != nil {
		t.Fatalf("Run: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	if code != wantCode {
		t.Errorf("exit status %d, want %d", code, wantCode)
	}
	if got, want := stdout.String(), read(".out"); got != want {
		t.Errorf("stdout differs:\n%s", diff(got, want))
	}
	if got, want := stderr.String(), read(".err"); got != want {
		t.Errorf("stderr differs:\n%s", diff(got, want))
	}
}

func diff(got, want string) string {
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

// TestDefaults checks the default time zone and locale, and that the
// user.timezone, user.language and user.country properties change them.
func TestDefaults(t *testing.T) {
	for _, tc := range []struct {
		props           map[string]string
		zone, locale    string
		offsetInJanuary int32
	}{
		{nil, "GMT", "en_US", 0},
		{map[string]string{"user.timezone": "America/New_York", "user.language": "fr", "user.country": "CA"}, "America/New_York", "fr_CA", -5 * 3600 * 1000},
		{map[string]string{"user.timezone": "GMT+05:30"}, "GMT+05:30", "en_US", 5*3600*1000 + 1800*1000},
	} {
		vm := newVM(t, decaf.Options{Properties: tc.props})
		ctx := context.Background()
		call := func(class, name, desc string, args ...decaf.Value) decaf.Value {
			t.Helper()
			c, err := vm.LoadClass(ctx, class)
			if err != nil {
				t.Fatal(err)
			}
			v, err := vm.CallStatic(ctx, c, name, desc, args...)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		virtual := func(o *decaf.Object, name, desc string, args ...decaf.Value) decaf.Value {
			t.Helper()
			v, err := vm.CallVirtual(ctx, o, name, desc, args...)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		tz := call("java.util.TimeZone", "getDefault", "()Ljava/util/TimeZone;").Ref()
		if got := vm.GoString(virtual(tz, "getID", "()Ljava/lang/String;").Ref()); got != tc.zone {
			t.Errorf("%v: zone %q, want %q", tc.props, got, tc.zone)
		}
		// 2026-01-15T12:00:00Z
		if got := virtual(tz, "getOffset", "(J)I", decaf.Long(1768478400000)).Int(); got != tc.offsetInJanuary {
			t.Errorf("%v: offset %d, want %d", tc.props, got, tc.offsetInJanuary)
		}
		loc := call("java.util.Locale", "getDefault", "()Ljava/util/Locale;").Ref()
		if got := vm.GoString(virtual(loc, "toString", "()Ljava/lang/String;").Ref()); got != tc.locale {
			t.Errorf("%v: locale %q, want %q", tc.props, got, tc.locale)
		}
	}
}
