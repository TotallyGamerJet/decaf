// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/TotallyGamerJet/decaf"
)

// File descriptors: 0, 1 and 2 are the VM's standard streams; others are
// files of Options.FS opened by Java code.

// An openFile is an open file descriptor.
type openFile struct {
	mu     sync.Mutex
	r      io.Reader
	w      io.Writer
	file   fs.File      // nil for the standard streams
	wfile  WritableFile // set if the file was opened for writing
	append bool         // writes go to the end
	stdio  bool
	closed bool
}

// Modes of OSFileSystem.openImpl (IFileSystem's O_* constants).
const (
	oRDONLY   = 0x00000000
	oWRONLY   = 0x00000001
	oRDWR     = 0x00000010
	oRDWRSYNC = 0x00000020
	oAPPEND   = 0x00000100
	seekSet   = 1
	seekCur   = 2
	seekEnd   = 4
	stdinFD   = 0
)

// fsName converts a Java path, as File.properPath gives it, to a name in
// Options.FS.
func fsName(p []byte) string {
	s := strings.TrimRight(string(p), "\x00")
	s = path.Clean("/" + s)
	if s == "/" {
		return "."
	}
	return s[1:]
}

func (l *library) file(fd int64) *openFile {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.files[fd]
	if f == nil || f.closed {
		return nil
	}
	return f
}

// open opens a file of Options.FS with an openImpl mode.
func (l *library) open(name string, mode int32) (*openFile, error) {
	if l.opts.FS == nil {
		return nil, fs.ErrNotExist
	}
	// The mode is one of five values, which Harmony's own natives map
	// to these flags: writing creates the file, and O_WRONLY truncates it.
	var flag int
	switch mode {
	case oRDONLY:
		f, err := l.opts.FS.Open(name)
		if err != nil {
			return nil, err
		}
		if fi, err := f.Stat(); err != nil || fi.IsDir() {
			f.Close() //nolint:errcheck // read-only
			return nil, fs.ErrNotExist
		}
		return &openFile{r: f, file: f}, nil
	case oWRONLY:
		flag = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	case oRDWR, oRDWRSYNC:
		flag = os.O_RDWR | os.O_CREATE
	case oAPPEND:
		flag = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	default:
		return nil, fs.ErrInvalid
	}
	wfs, ok := l.opts.FS.(WritableFS)
	if !ok {
		return nil, fs.ErrPermission
	}
	f, err := wfs.OpenFile(name, flag, 0o666)
	if err != nil {
		return nil, err
	}
	of := &openFile{w: f, file: f, wfile: f, append: mode == oAPPEND}
	if flag&os.O_RDWR != 0 {
		of.r = f
	}
	return of, nil
}

// readStdin reads standard input, returning early if the thread is asked
// to stop.
func readStdin(t *decaf.Thread, r io.Reader, n int) ([]byte, error) {
	type result struct {
		b   []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		b := make([]byte, n)
		k, err := r.Read(b)
		ch <- result{b[:k], err}
	}()
	select {
	case res := <-ch:
		return res.b, res.err
	case <-t.Done():
		return nil, t.Err()
	}
}

func (l *library) registerIO(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	nothing := func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Value{}, nil }
	const fd = "java/io/FileDescriptor"
	reg(fd, "oneTimeInitialization", "()V", nothing)
	reg(fd, "getStdInDescriptor", "()J", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Long(0), nil })
	reg(fd, "getStdOutDescriptor", "()J", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Long(1), nil })
	reg(fd, "getStdErrDescriptor", "()J", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Long(2), nil })
	reg(fd, "syncImpl", "()V", nothing)

	const osfs = "org/apache/harmony/luni/platform/OSFileSystem"
	reg(osfs, "oneTimeInitializationImpl", "()V", nothing)
	reg(osfs, "getAllocGranularity", "()I", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) {
		return decaf.Int(4096), nil
	})
	reg(osfs, "openImpl", "([BI)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if a[1].IsNull() {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		f, err := l.open(fsName(goBytes(a[1].Ref().Bytes())), a[2].Int())
		if err != nil {
			return decaf.Long(-1), nil
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		id := l.next
		l.next++
		l.files[id] = f
		return decaf.Long(id), nil
	})
	reg(osfs, "closeImpl", "(J)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		l.mu.Lock()
		f := l.files[a[1].Long()]
		if f != nil && !f.stdio {
			delete(l.files, a[1].Long())
		}
		l.mu.Unlock()
		if f == nil {
			return decaf.Int(-1), nil
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.closed = true
		if f.file != nil {
			if err := f.file.Close(); err != nil {
				return decaf.Int(-1), nil
			}
		}
		return decaf.Int(0), nil
	})
	reg(osfs, "readImpl", "(J[BII)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		dst, err := byteRange(t, a[2].Ref(), a[3].Int(), a[4].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		return l.read(t, a[1].Long(), dst)
	})
	reg(osfs, "ttyReadImpl", "([BII)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		dst, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		return l.read(t, stdinFD, dst)
	})
	reg(osfs, "writeImpl", "(J[BII)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		src, err := byteRange(t, a[2].Ref(), a[3].Int(), a[4].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		n, err := l.write(a[1].Long(), goBytes(src))
		if err != nil {
			return decaf.Long(-1), nil
		}
		return decaf.Long(int64(n)), nil
	})
	reg(osfs, "readDirectImpl", "(JJII)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		n := int(a[4].Int())
		buf := make([]int8, n)
		v, err := l.read(t, a[1].Long(), buf)
		if err != nil || v.Long() <= 0 {
			return v, err
		}
		if err := l.mem.write(a[2].Long()+int64(a[3].Int()), goBytes(buf[:v.Long()])); err != nil {
			return decaf.Long(-2), nil
		}
		return v, nil
	})
	reg(osfs, "writeDirectImpl", "(JJII)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		b, err := l.mem.read(a[2].Long()+int64(a[3].Int()), int64(a[4].Int()))
		if err != nil {
			return decaf.Long(-1), nil
		}
		n, err := l.write(a[1].Long(), b)
		if err != nil {
			return decaf.Long(-1), nil
		}
		return decaf.Long(int64(n)), nil
	})
	reg(osfs, "readvImpl", "(J[J[I[II)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		addrs, offs, lens := a[2].Ref(), a[3].Ref(), a[4].Ref()
		if addrs == nil || offs == nil || lens == nil {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		total := int64(0)
		for i := 0; i < int(a[5].Int()) && i < len(addrs.Longs()); i++ {
			n := int(lens.Ints()[i])
			buf := make([]int8, n)
			v, err := l.read(t, a[1].Long(), buf)
			if err != nil {
				return decaf.Value{}, err
			}
			if v.Long() < 0 {
				if total == 0 {
					return v, nil
				}
				break
			}
			if err := l.mem.write(addrs.Longs()[i]+int64(offs.Ints()[i]), goBytes(buf[:v.Long()])); err != nil {
				return decaf.Long(-2), nil
			}
			total += v.Long()
			if int(v.Long()) < n {
				break
			}
		}
		return decaf.Long(total), nil
	})
	reg(osfs, "writev", "(J[Ljava/lang/Object;[I[II)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		bufs, offs, lens := a[2].Ref(), a[3].Ref(), a[4].Ref()
		if bufs == nil || offs == nil || lens == nil {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		total := int64(0)
		for i := 0; i < int(a[5].Int()) && i < len(bufs.Refs()); i++ {
			b, err := l.bufferBytes(t, bufs.Refs()[i], offs.Ints()[i], lens.Ints()[i])
			if err != nil {
				return decaf.Value{}, err
			}
			n, err := l.write(a[1].Long(), b)
			total += int64(n)
			if err != nil {
				return decaf.Value{}, t.Throw("java/io/IOException", err.Error())
			}
		}
		return decaf.Long(total), nil
	})
	reg(osfs, "seekImpl", "(JJI)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		f := l.file(a[1].Long())
		if f == nil {
			return decaf.Long(-1), nil
		}
		s, ok := f.file.(io.Seeker)
		if !ok {
			return decaf.Long(-1), nil
		}
		whence := io.SeekStart
		switch a[3].Int() {
		case seekCur:
			whence = io.SeekCurrent
		case seekEnd:
			whence = io.SeekEnd
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		pos, err := s.Seek(a[2].Long(), whence)
		if err != nil {
			return decaf.Long(-1), nil
		}
		return decaf.Long(pos), nil
	})
	reg(osfs, "truncateImpl", "(JJ)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		f := l.file(a[1].Long())
		if f == nil || f.wfile == nil {
			return decaf.Int(-1), nil
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if err := f.wfile.Truncate(a[2].Long()); err != nil {
			return decaf.Int(-1), nil
		}
		return decaf.Int(0), nil
	})
	reg(osfs, "sizeImpl", "(J)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		f := l.file(a[1].Long())
		if f == nil || f.file == nil {
			return decaf.Long(-1), nil
		}
		fi, err := f.file.Stat()
		if err != nil {
			return decaf.Long(-1), nil
		}
		return decaf.Long(fi.Size()), nil
	})
	reg(osfs, "availableImpl", "(J)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		f := l.file(a[1].Long())
		if f == nil {
			return decaf.Long(-1), nil
		}
		if f.file == nil {
			return decaf.Long(0), nil
		}
		s, ok := f.file.(io.Seeker)
		fi, err := f.file.Stat()
		if !ok || err != nil {
			return decaf.Long(0), nil
		}
		f.mu.Lock()
		pos, err := s.Seek(0, io.SeekCurrent)
		f.mu.Unlock()
		if err != nil {
			return decaf.Long(0), nil
		}
		return decaf.Long(max(0, fi.Size()-pos)), nil
	})
	reg(osfs, "ttyAvailableImpl", "()J", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) {
		return decaf.Long(0), nil
	})
	reg(osfs, "fflushImpl", "(JZ)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if l.file(a[1].Long()) == nil {
			return decaf.Int(-1), nil
		}
		return decaf.Int(0), nil
	})
	// File locks only matter between processes; FileChannel tracks the
	// locks of this VM itself.
	reg(osfs, "lockImpl", "(JJJIZ)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if l.file(a[1].Long()) == nil {
			return decaf.Int(-1), nil
		}
		return decaf.Int(0), nil
	})
	reg(osfs, "unlockImpl", "(JJJ)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if l.file(a[1].Long()) == nil {
			return decaf.Int(-1), nil
		}
		return decaf.Int(0), nil
	})
	reg(osfs, "transferImpl", "(JLjava/io/FileDescriptor;JJ)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Long(-1), nil // sockets are not supported
	})

	const console = "java/io/Console"
	reg(console, "hasStdInImpl", "()Z", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Bool(false), nil })
	reg(console, "hasStdOutImpl", "()Z", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Bool(false), nil })
	reg(console, "setEchoOffImpl", "()V", nothing)
	reg(console, "setEchoOnImpl", "()V", nothing)
}

// bufferBytes returns the bytes of one buffer of a writev: a byte array,
// or a direct buffer's address as a java.lang.Long.
func (l *library) bufferBytes(t *decaf.Thread, buf *decaf.Object, off, n int32) ([]byte, error) {
	if buf == nil {
		return nil, t.Throw("java/lang/NullPointerException", "")
	}
	if buf.Class().Name() == "[B" {
		b, err := byteRange(t, buf, off, n)
		if err != nil {
			return nil, err
		}
		return goBytes(b), nil
	}
	if buf.Class().Name() == "java/lang/Long" {
		f := buf.Class().DeclaredField("value", "J")
		b, err := l.mem.read(buf.Get(f).Long()+int64(off), int64(n))
		if err != nil {
			return nil, t.Throw("java/io/IOException", err.Error())
		}
		return b, nil
	}
	return nil, t.Throw("java/lang/IllegalArgumentException", "writev: "+buf.Class().JavaName())
}

// read reads into dst from a descriptor, returning the count, -1 at the
// end of the file, or -2 for an error (OSFileSystem's convention).
func (l *library) read(t *decaf.Thread, fd int64, dst []int8) (decaf.Value, error) {
	f := l.file(fd)
	if f == nil || f.r == nil {
		return decaf.Long(-2), nil
	}
	if len(dst) == 0 {
		return decaf.Long(0), nil
	}
	var b []byte
	var err error
	if f.stdio {
		b, err = readStdin(t, f.r, len(dst))
		if err != nil && t.Err() != nil {
			return decaf.Value{}, t.Err()
		}
	} else {
		f.mu.Lock()
		b = make([]byte, len(dst))
		var n int
		n, err = f.r.Read(b)
		b = b[:n]
		f.mu.Unlock()
	}
	putBytes(dst, b)
	if len(b) > 0 {
		return decaf.Long(int64(len(b))), nil
	}
	if err == nil || errors.Is(err, io.EOF) {
		if err == nil {
			return decaf.Long(0), nil
		}
		return decaf.Long(-1), nil
	}
	return decaf.Long(-2), nil
}

// write writes b to a descriptor.
func (l *library) write(fd int64, b []byte) (int, error) {
	f := l.file(fd)
	if f == nil || f.w == nil {
		return 0, fs.ErrClosed
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.append && f.wfile != nil {
		if _, err := f.wfile.Seek(0, io.SeekEnd); err != nil {
			return 0, err
		}
	}
	return f.w.Write(b)
}

// registerFiles provides java.io.File's natives over Options.FS.
func (l *library) registerFiles(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	const file = "java/io/File"
	stat := func(a []decaf.Value) (fs.FileInfo, bool) {
		if l.opts.FS == nil || a[1].IsNull() {
			return nil, false
		}
		fi, err := fs.Stat(l.opts.FS, fsName(goBytes(a[1].Ref().Bytes())))
		return fi, err == nil
	}
	pred := func(fn func(fi fs.FileInfo) bool) decaf.NativeFunc {
		return func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
			fi, ok := stat(a)
			return decaf.Bool(ok && fn(fi)), nil
		}
	}
	writable := func() WritableFS {
		w, _ := l.opts.FS.(WritableFS)
		return w
	}
	nameOf := func(a []decaf.Value, i int) string { return fsName(goBytes(a[i].Ref().Bytes())) }
	reg(file, "oneTimeInitialization", "()V", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Value{}, nil })
	reg(file, "isCaseSensitiveImpl", "()Z", func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Bool(true), nil })
	reg(file, "rootsImpl", "()[[B", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		root, err := newBytes(t, []byte("/"))
		if err != nil {
			return decaf.Value{}, err
		}
		arr, err := newArrayOf(t, "[[B", []*decaf.Object{root})
		return decaf.Ref(arr), err
	})
	reg(file, "existsImpl", "([B)Z", pred(func(fs.FileInfo) bool { return true }))
	reg(file, "isDirectoryImpl", "([B)Z", pred(func(fi fs.FileInfo) bool { return fi.IsDir() }))
	reg(file, "isFileImpl", "([B)Z", pred(func(fi fs.FileInfo) bool { return fi.Mode().IsRegular() }))
	reg(file, "isHiddenImpl", "([B)Z", pred(func(fi fs.FileInfo) bool { return strings.HasPrefix(fi.Name(), ".") }))
	reg(file, "isExecutableImpl", "([B)Z", pred(func(fi fs.FileInfo) bool { return fi.Mode()&0o111 != 0 }))
	reg(file, "isReadOnlyImpl", "([B)Z", pred(func(fi fs.FileInfo) bool { return writable() == nil || fi.Mode()&0o222 == 0 }))
	reg(file, "isWriteOnlyImpl", "([B)Z", pred(func(fi fs.FileInfo) bool { return fi.Mode()&0o444 == 0 }))
	reg(file, "lengthImpl", "([B)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		fi, ok := stat(a)
		if !ok {
			return decaf.Long(0), nil
		}
		return decaf.Long(fi.Size()), nil
	})
	reg(file, "lastModifiedImpl", "([B)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		fi, ok := stat(a)
		if !ok {
			return decaf.Long(0), nil
		}
		return decaf.Long(fi.ModTime().UnixMilli()), nil
	})
	reg(file, "listImpl", "([B)[[B", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if l.opts.FS == nil || a[0].IsNull() {
			return decaf.Value{}, nil
		}
		ents, err := fs.ReadDir(l.opts.FS, fsName(goBytes(a[0].Ref().Bytes())))
		if err != nil {
			return decaf.Value{}, nil
		}
		names := make([]*decaf.Object, len(ents))
		for i, e := range ents {
			if names[i], err = newBytes(t, []byte(e.Name())); err != nil {
				return decaf.Value{}, err
			}
		}
		arr, err := newArrayOf(t, "[[B", names)
		return decaf.Ref(arr), err
	})
	reg(file, "getCanonImpl", "([B)[B", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if a[1].IsNull() {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		name := nameOf(a, 1)
		if name == "." {
			name = ""
		}
		o, err := newBytes(t, []byte("/"+name))
		return decaf.Ref(o), err
	})
	reg(file, "getLinkImpl", "([B)[B", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return a[1], nil // Options.FS has no symbolic links Java code sees
	})
	change := func(fn func(w WritableFS, a []decaf.Value) error) decaf.NativeFunc {
		return func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
			w := writable()
			if w == nil {
				return decaf.Bool(false), nil
			}
			for _, v := range a[1:] {
				if v.IsNull() {
					return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
				}
			}
			return decaf.Bool(fn(w, a) == nil), nil
		}
	}
	remove := change(func(w WritableFS, a []decaf.Value) error { return w.Remove(nameOf(a, 1)) })
	reg(file, "deleteFileImpl", "([B)Z", remove)
	reg(file, "deleteDirImpl", "([B)Z", remove)
	reg(file, "mkdirImpl", "([B)Z", change(func(w WritableFS, a []decaf.Value) error { return w.Mkdir(nameOf(a, 1), 0o777) }))
	reg(file, "renameToImpl", "([B[B)Z", change(func(w WritableFS, a []decaf.Value) error {
		return w.Rename(nameOf(a, 1), nameOf(a, 2))
	}))
	reg(file, "newFileImpl", "([B)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		if a[1].IsNull() {
			return decaf.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		w := writable()
		if w == nil {
			return decaf.Int(-1), nil
		}
		f, err := w.OpenFile(nameOf(a, 1), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, fs.ErrExist) {
			return decaf.Int(1), nil
		}
		if err != nil {
			return decaf.Int(-1), nil
		}
		f.Close() //nolint:errcheck // nothing was written
		return decaf.Int(0), nil
	})
	unsupported := func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) { return decaf.Bool(false), nil }
	reg(file, "setLastModifiedImpl", "([BJ)Z", unsupported)
	reg(file, "setReadOnlyImpl", "([B)Z", unsupported)
	reg(file, "setReadableImpl", "([BZZ)Z", unsupported)
	reg(file, "setWritableImpl", "([BZZ)Z", unsupported)
	reg(file, "setExecutableImpl", "([BZZ)Z", unsupported)
	space := func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) { return decaf.Long(0), nil }
	reg(file, "getTotalSpaceImpl", "([B)J", space)
	reg(file, "getFreeSpaceImpl", "([B)J", space)
	reg(file, "getUsableSpaceImpl", "([B)J", space)
}
