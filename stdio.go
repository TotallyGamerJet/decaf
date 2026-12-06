// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"io"
	"sync"
)

// lockedWriter serializes writes to a writer shared by Java threads. One
// mutex guards both standard output and standard error, which are often
// the same writer.
type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// lockedReader serializes reads from standard input.
type lockedReader struct {
	mu sync.Mutex
	r  io.Reader
}

func (l *lockedReader) Read(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.r.Read(p)
}

// registerStdio registers the natives of java.io.FileInputStream and
// FileOutputStream, under their OpenJDK names, for the three standard file
// descriptors only: 0 reads Options.Stdin, 1 and 2 write Options.Stdout and
// Options.Stderr. Opening files (FileInputStream.open and the like) is not
// provided, so Java code has no access to the host's files unless the
// embedder registers natives that give it.
func (vm *VM) registerStdio(reg func(class, name, desc string, fn NativeFunc)) {
	nothing := func(*Thread, []Value) (Value, error) { return Value{}, nil }
	reg("java/io/FileDescriptor", "initIDs", "()V", nothing)
	reg("java/io/FileInputStream", "initIDs", "()V", nothing)
	reg("java/io/FileOutputStream", "initIDs", "()V", nothing)

	writeBytes := func(t *Thread, a []Value) (Value, error) {
		w, err := t.stdioWriter(a[0].r)
		if err != nil {
			return Value{}, err
		}
		b, err := t.byteRange(a[1].r, a[2], a[3])
		if err != nil {
			return Value{}, err
		}
		buf := make([]byte, len(b))
		for i, v := range b {
			buf[i] = byte(v)
		}
		if _, err := w.Write(buf); err != nil {
			return Value{}, t.Throw("java/io/IOException", err.Error())
		}
		return Value{}, nil
	}
	write := func(t *Thread, a []Value) (Value, error) {
		w, err := t.stdioWriter(a[0].r)
		if err != nil {
			return Value{}, err
		}
		if _, err := w.Write([]byte{byte(a[1].n)}); err != nil {
			return Value{}, t.Throw("java/io/IOException", err.Error())
		}
		return Value{}, nil
	}
	// Java 6 names, then the Java 7 and later ones with an append flag.
	reg("java/io/FileOutputStream", "writeBytes", "([BII)V", writeBytes)
	reg("java/io/FileOutputStream", "writeBytes", "([BIIZ)V", writeBytes)
	reg("java/io/FileOutputStream", "write", "(I)V", write)
	reg("java/io/FileOutputStream", "write", "(IZ)V", write)

	reg("java/io/FileInputStream", "readBytes", "([BII)I", func(t *Thread, a []Value) (Value, error) {
		if err := t.stdinFD(a[0].r); err != nil {
			return Value{}, err
		}
		b, err := t.byteRange(a[1].r, a[2], a[3])
		if err != nil {
			return Value{}, err
		}
		if len(b) == 0 {
			return Int(0), nil
		}
		buf := make([]byte, len(b))
		n, err := t.vm.stdin.Read(buf)
		if n > 0 {
			for i, v := range buf[:n] {
				b[i] = int8(v)
			}
			return Int(int32(n)), nil
		}
		if err == nil || errors.Is(err, io.EOF) {
			if err == nil {
				return Int(0), nil
			}
			return Int(-1), nil
		}
		return Value{}, t.Throw("java/io/IOException", err.Error())
	})
	reg("java/io/FileInputStream", "read", "()I", func(t *Thread, a []Value) (Value, error) {
		if err := t.stdinFD(a[0].r); err != nil {
			return Value{}, err
		}
		var b [1]byte
		for {
			n, err := t.vm.stdin.Read(b[:])
			if n > 0 {
				return Int(int32(b[0])), nil
			}
			if errors.Is(err, io.EOF) {
				return Int(-1), nil
			}
			if err != nil {
				return Value{}, t.Throw("java/io/IOException", err.Error())
			}
		}
	})
	reg("java/io/FileInputStream", "available", "()I", func(t *Thread, a []Value) (Value, error) {
		if err := t.stdinFD(a[0].r); err != nil {
			return Value{}, err
		}
		return Int(0), nil
	})
}

// streamFD returns the descriptor number of a FileInputStream or
// FileOutputStream: its fd field, a java.io.FileDescriptor, and that
// object's int fd field.
func (t *Thread) streamFD(stream *Object) (int32, error) {
	f := stream.class.lookupField("fd", "Ljava/io/FileDescriptor;")
	if f == nil || f.IsStatic() {
		return 0, t.vm.missingCore(stream.class.name+".fd", nil)
	}
	fdObj := stream.getField(f).r
	if fdObj == nil {
		return -1, nil
	}
	g := fdObj.class.lookupField("fd", "I")
	if g == nil || g.IsStatic() {
		return 0, t.vm.missingCore("java/io/FileDescriptor.fd", nil)
	}
	return int32(fdObj.getField(g).n), nil
}

func (t *Thread) stdioWriter(stream *Object) (io.Writer, error) {
	fd, err := t.streamFD(stream)
	if err != nil {
		return nil, err
	}
	switch fd {
	case 1:
		return t.vm.stdout, nil
	case 2:
		return t.vm.stderr, nil
	}
	return nil, t.Throw("java/io/IOException", "Bad file descriptor")
}

func (t *Thread) stdinFD(stream *Object) error {
	fd, err := t.streamFD(stream)
	if err != nil {
		return err
	}
	if fd != 0 {
		return t.Throw("java/io/IOException", "Bad file descriptor")
	}
	return nil
}

// byteRange returns b[off:off+n] of a Java byte array, throwing as the JDK
// does for a null array or a range outside it.
func (t *Thread) byteRange(arr *Object, off, n Value) ([]int8, error) {
	if arr == nil {
		return nil, t.Throw("java/lang/NullPointerException", "")
	}
	b := arr.Bytes()
	o, l := int(int32(off.n)), int(int32(n.n))
	if o < 0 || l < 0 || o > len(b)-l {
		return nil, t.Throw("java/lang/IndexOutOfBoundsException", "")
	}
	return b[o : o+l], nil
}
