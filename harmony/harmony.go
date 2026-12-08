// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/TotallyGamerJet/decaf"
)

//go:embed harmony.jar
var harmonyJar string

//go:embed icu4j.jar
var icuJar string

// BootClassPath returns the class library's archives, to use as
// decaf.Options.BootClassPath: Harmony's classes, then ICU4J's. The
// archives are opened once and shared by every VM, which may use them at
// the same time.
func BootClassPath() ([]fs.FS, error) {
	path, err := bootClassPath()
	return slices.Clone(path), err
}

var bootClassPath = sync.OnceValues(func() ([]fs.FS, error) {
	var path []fs.FS
	for _, data := range []string{harmonyJar, icuJar} {
		j, err := decaf.OpenJAR(strings.NewReader(data), int64(len(data)), decaf.JARLimits{})
		if err != nil {
			return nil, fmt.Errorf("harmony: %w", err)
		}
		path = append(path, j)
	}
	return path, nil
})

// Options configures the class library in one VM.
type Options struct {
	// FS is the file system java.io.File and the file streams see: the
	// Java path /a/b names a/b in it. If it is a WritableFS, Java code can
	// also create, change and remove files. Nil gives Java code no files.
	FS fs.FS

	// MaxNativeMemory bounds the simulated native memory behind direct
	// buffers and memory-mapped files, in bytes. Default 256 MiB.
	MaxNativeMemory int64
}

// A WritableFS is a file system Java code can change.
type WritableFS interface {
	fs.FS
	// OpenFile opens a file as os.OpenFile does, with os.O_* flags.
	OpenFile(name string, flag int, perm fs.FileMode) (WritableFile, error)
	Remove(name string) error
	Mkdir(name string, perm fs.FileMode) error
	Rename(oldname, newname string) error
}

// A WritableFile is a file opened from a WritableFS. *os.File is one.
type WritableFile interface {
	fs.File
	io.Writer
	io.Seeker
	Truncate(size int64) error
}

// RootFS returns a WritableFS of the directory tree of root, so that
// Java code can read and change the files under it and no others.
func RootFS(root *os.Root) WritableFS { return rootFS{root} }

type rootFS struct{ r *os.Root }

func (f rootFS) Open(name string) (fs.File, error) { return f.r.FS().Open(name) }

func (f rootFS) OpenFile(name string, flag int, perm fs.FileMode) (WritableFile, error) {
	file, err := f.r.OpenFile(name, flag, perm)
	if err != nil {
		return nil, err // not a typed nil in the interface
	}
	return file, nil
}

func (f rootFS) Remove(name string) error                  { return f.r.Remove(name) }
func (f rootFS) Mkdir(name string, perm fs.FileMode) error { return f.r.Mkdir(name, perm) }
func (f rootFS) Rename(oldname, newname string) error      { return f.r.Rename(oldname, newname) }

// Install provides the natives of the class library in vm, which must
// use BootClassPath as its boot class path. Call it before running Java
// code; each VM needs its own call.
func Install(vm *decaf.VM, opts Options) error {
	l := &library{vm: vm, opts: opts, files: map[int64]*openFile{}, next: 3}
	l.files[0] = &openFile{r: vm.Stdin(), stdio: true}
	l.files[1] = &openFile{w: vm.Stdout(), stdio: true}
	l.files[2] = &openFile{w: vm.Stderr(), stdio: true}
	var errs []error
	reg := func(class, name, desc string, fn decaf.NativeFunc) {
		if err := vm.RegisterNative(class, name, desc, fn); err != nil {
			errs = append(errs, err)
		}
	}
	l.registerIO(reg)
	l.registerFiles(reg)
	l.registerMath(reg)
	l.registerNumbers(reg)
	l.registerZip(reg)
	l.registerMemory(reg)
	l.registerMisc(reg)
	l.registerDigests(reg)
	l.registerUnicode(reg)
	l.registerLocales(reg)
	l.registerZones(reg)
	return errors.Join(errs...)
}

// library is the state of the class library's natives in one VM.
type library struct {
	vm   *decaf.VM
	opts Options

	mu    sync.Mutex
	files map[int64]*openFile // open file descriptors
	next  int64

	mem   memory // OSMemory's simulated native heap
	zip   zipStreams
	zones zones // ZoneInfo's time zones
}

// builtinLibraries are the native libraries Harmony's classes load whose
// natives this package provides.
// builtinLibraries are the native libraries Harmony's classes load with
// System.loadLibrary whose natives this package provides. Classes that
// can do without theirs (such as hyniochar's, for direct buffers) find
// them missing and use their Java code.
var builtinLibraries = map[string]bool{
	"accessors":  true, // ObjectAccessor's, for serialization
	"hysecurity": true, // RandomBitsSupplier's, for SecureRandom seeds
}

// goBytes copies a Java byte array's elements.
func goBytes(a []int8) []byte {
	b := make([]byte, len(a))
	for i, v := range a {
		b[i] = byte(v)
	}
	return b
}

// putBytes copies b into a Java byte array's elements.
func putBytes(dst []int8, b []byte) {
	for i, v := range b {
		dst[i] = int8(v)
	}
}

// newBytes makes a Java byte array holding b.
func newBytes(t *decaf.Thread, b []byte) (*decaf.Object, error) {
	c, err := t.LoadClass("[B")
	if err != nil {
		return nil, err
	}
	arr, err := t.NewArray(c.Elem(), len(b))
	if err != nil {
		return nil, err
	}
	putBytes(arr.Bytes(), b)
	return arr, nil
}

// newArrayOf makes an array of the class named by the array descriptor
// desc, holding objs.
func newArrayOf(t *decaf.Thread, desc string, objs []*decaf.Object) (*decaf.Object, error) {
	c, err := t.LoadClass(desc)
	if err != nil {
		return nil, err
	}
	arr, err := t.NewArray(c.Elem(), len(objs))
	if err != nil {
		return nil, err
	}
	copy(arr.Refs(), objs)
	return arr, nil
}

// byteRange returns the elements off to off+n of a byte array, or throws.
func byteRange(t *decaf.Thread, arr *decaf.Object, off, n int32) ([]int8, error) {
	if arr == nil {
		return nil, t.Throw("java/lang/NullPointerException", "")
	}
	b := arr.Bytes()
	if off < 0 || n < 0 || int(off) > len(b) || int(n) > len(b)-int(off) {
		return nil, t.Throw("java/lang/ArrayIndexOutOfBoundsException", "")
	}
	return b[off : off+n], nil
}
