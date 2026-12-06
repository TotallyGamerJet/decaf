// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package harmony

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"

	"codeberg.org/totallygamerjet/media/jvm"
)

// OSMemory's "native" memory, behind direct NIO buffers and memory-mapped
// files, is simulated: blocks of Go memory at made-up addresses. An access
// outside every block throws, instead of corrupting anything.

// defaultMaxNativeMemory bounds the simulated native memory when
// Options.MaxNativeMemory is not set.
const defaultMaxNativeMemory = 256 << 20

// memBase is the address of the first block; blocks are 16-byte aligned
// and separated by a guard gap, so that an address never belongs to two.
const (
	memBase  = 0x10000
	memAlign = 16
	memGap   = 64
)

type memory struct {
	mu     sync.Mutex
	blocks map[int64][]byte
	bases  []int64 // sorted
	next   int64
	used   int64
	limit  int64
	maps   map[int64]*mapping // memory-mapped files, by address
}

// A mapping is a file mapped with mmapImpl, written back on flush and
// unmap if it was mapped read-write.
type mapping struct {
	fd     int64
	offset int64
	write  bool
}

var errBadAddress = errors.New("invalid native memory address")

func (m *memory) malloc(n int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.limit == 0 {
		m.limit = defaultMaxNativeMemory
	}
	if n < 0 || n > m.limit-m.used {
		return 0, fmt.Errorf("native memory exhausted: %d bytes requested", n)
	}
	if m.blocks == nil {
		m.blocks = map[int64][]byte{}
		m.maps = map[int64]*mapping{}
		m.next = memBase
	}
	addr := m.next
	m.next += (max(n, 1) + memGap + memAlign - 1) / memAlign * memAlign
	m.blocks[addr] = make([]byte, n)
	m.bases = append(m.bases, addr) // addresses only grow
	m.used += n
	return addr, nil
}

func (m *memory) free(addr int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.blocks[addr]
	if !ok {
		return errBadAddress
	}
	delete(m.blocks, addr)
	delete(m.maps, addr)
	i, _ := slices.BinarySearch(m.bases, addr)
	m.bases = slices.Delete(m.bases, i, i+1)
	m.used -= int64(len(b))
	return nil
}

// span returns the n bytes at addr, which must lie in one block. m.mu is
// held.
func (m *memory) span(addr, n int64) ([]byte, error) {
	i, found := slices.BinarySearch(m.bases, addr)
	if !found {
		i--
	}
	if i < 0 || n < 0 {
		return nil, errBadAddress
	}
	base := m.bases[i]
	b := m.blocks[base]
	off := addr - base
	if off > int64(len(b)) || n > int64(len(b))-off {
		return nil, errBadAddress
	}
	return b[off : off+n], nil
}

// read copies n bytes at addr.
func (m *memory) read(addr, n int64) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.span(addr, n)
	if err != nil {
		return nil, err
	}
	return slices.Clone(s), nil
}

// write copies b to addr.
func (m *memory) write(addr int64, b []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.span(addr, int64(len(b)))
	if err != nil {
		return err
	}
	copy(s, b)
	return nil
}

// with runs fn on the n bytes at addr while holding the lock.
func (m *memory) with(addr, n int64, fn func(b []byte)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.span(addr, n)
	if err != nil {
		return err
	}
	fn(s)
	return nil
}

func (l *library) registerMemory(reg func(class, name, desc string, fn jvm.NativeFunc)) {
	l.mem.limit = l.opts.MaxNativeMemory
	const osm = "org/apache/harmony/luni/platform/OSMemory"
	le := binary.LittleEndian
	bad := func(t *jvm.Thread, err error) error {
		return t.Throw("java/lang/IllegalArgumentException", err.Error())
	}
	reg(osm, "isLittleEndianImpl", "()Z", func(*jvm.Thread, []jvm.Value) (jvm.Value, error) { return jvm.Bool(true), nil })
	reg(osm, "getPointerSizeImpl", "()I", func(*jvm.Thread, []jvm.Value) (jvm.Value, error) { return jvm.Int(8), nil })
	reg(osm, "malloc", "(J)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		addr, err := l.mem.malloc(a[1].Long())
		if err != nil {
			return jvm.Value{}, t.Throw("java/lang/OutOfMemoryError", err.Error())
		}
		return jvm.Long(addr), nil
	})
	reg(osm, "free", "(J)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if err := l.mem.free(a[1].Long()); err != nil {
			return jvm.Value{}, bad(t, err)
		}
		return jvm.Value{}, nil
	})
	reg(osm, "memset", "(JBJ)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		v := byte(a[2].Int())
		err := l.mem.with(a[1].Long(), a[3].Long(), func(b []byte) {
			for i := range b {
				b[i] = v
			}
		})
		if err != nil {
			return jvm.Value{}, bad(t, err)
		}
		return jvm.Value{}, nil
	})
	reg(osm, "memmove", "(JJJ)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		src, err := l.mem.read(a[2].Long(), a[3].Long())
		if err == nil {
			err = l.mem.write(a[1].Long(), src)
		}
		if err != nil {
			return jvm.Value{}, bad(t, err)
		}
		return jvm.Value{}, nil
	})
	reg(osm, "getByteArray", "(J[BII)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		dst, err := byteRange(t, a[2].Ref(), a[3].Int(), a[4].Int())
		if err != nil {
			return jvm.Value{}, err
		}
		b, err := l.mem.read(a[1].Long(), int64(len(dst)))
		if err != nil {
			return jvm.Value{}, bad(t, err)
		}
		putBytes(dst, b)
		return jvm.Value{}, nil
	})
	reg(osm, "setByteArray", "(J[BII)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		src, err := byteRange(t, a[2].Ref(), a[3].Int(), a[4].Int())
		if err != nil {
			return jvm.Value{}, err
		}
		if err := l.mem.write(a[1].Long(), goBytes(src)); err != nil {
			return jvm.Value{}, bad(t, err)
		}
		return jvm.Value{}, nil
	})
	type accessor struct {
		name, desc string
		size       int64
		get        func(b []byte) jvm.Value
		put        func(b []byte, v jvm.Value)
	}
	for _, acc := range []accessor{
		{"Byte", "B", 1, func(b []byte) jvm.Value { return jvm.Int(int32(int8(b[0]))) },
			func(b []byte, v jvm.Value) { b[0] = byte(v.Int()) }},
		{"Short", "S", 2, func(b []byte) jvm.Value { return jvm.Int(int32(int16(le.Uint16(b)))) },
			func(b []byte, v jvm.Value) { le.PutUint16(b, uint16(v.Int())) }},
		{"Int", "I", 4, func(b []byte) jvm.Value { return jvm.Int(int32(le.Uint32(b))) },
			func(b []byte, v jvm.Value) { le.PutUint32(b, uint32(v.Int())) }},
		{"Long", "J", 8, func(b []byte) jvm.Value { return jvm.Long(int64(le.Uint64(b))) },
			func(b []byte, v jvm.Value) { le.PutUint64(b, uint64(v.Long())) }},
		{"Address", "J", 8, func(b []byte) jvm.Value { return jvm.Long(int64(le.Uint64(b))) },
			func(b []byte, v jvm.Value) { le.PutUint64(b, uint64(v.Long())) }},
		{"Float", "F", 4, func(b []byte) jvm.Value { return jvm.Float(math.Float32frombits(le.Uint32(b))) },
			func(b []byte, v jvm.Value) { le.PutUint32(b, math.Float32bits(v.Float())) }},
		{"Double", "D", 8, func(b []byte) jvm.Value { return jvm.Double(math.Float64frombits(le.Uint64(b))) },
			func(b []byte, v jvm.Value) { le.PutUint64(b, math.Float64bits(v.Double())) }},
	} {
		reg(osm, "get"+acc.name, "(J)"+acc.desc, func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			var v jvm.Value
			if err := l.mem.with(a[1].Long(), acc.size, func(b []byte) { v = acc.get(b) }); err != nil {
				return jvm.Value{}, bad(t, err)
			}
			return v, nil
		})
		reg(osm, "set"+acc.name, "(J"+acc.desc+")V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			if err := l.mem.with(a[1].Long(), acc.size, func(b []byte) { acc.put(b, a[2]) }); err != nil {
				return jvm.Value{}, bad(t, err)
			}
			return jvm.Value{}, nil
		})
	}

	// Memory-mapped files are copies: read-write mappings are written back
	// on flush and unmap.
	reg(osm, "mmapImpl", "(JJJI)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		fd, off, size, mode := a[1].Long(), a[2].Long(), a[3].Long(), a[4].Int()
		f := l.file(fd)
		if f == nil || f.file == nil {
			return jvm.Value{}, t.Throw("java/io/IOException", "mmap: bad file descriptor")
		}
		write := mode == 2
		if write && f.wfile == nil {
			return jvm.Value{}, t.Throw("java/io/IOException", "mmap: file not open for writing")
		}
		s, ok := f.file.(io.ReadSeeker)
		if !ok {
			return jvm.Value{}, t.Throw("java/io/IOException", "mmap: file cannot seek")
		}
		addr, err := l.mem.malloc(size)
		if err != nil {
			return jvm.Value{}, t.Throw("java/io/IOException", err.Error())
		}
		f.mu.Lock()
		pos, err := s.Seek(0, io.SeekCurrent)
		buf := make([]byte, size)
		if err == nil {
			if _, err = s.Seek(off, io.SeekStart); err == nil {
				_, err = io.ReadFull(s, buf)
				if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
					err = nil // the rest of the mapping reads as zeros
				}
			}
			if _, serr := s.Seek(pos, io.SeekStart); err == nil {
				err = serr
			}
		}
		f.mu.Unlock()
		if err != nil {
			l.mem.free(addr) //nolint:errcheck // just allocated
			return jvm.Value{}, t.Throw("java/io/IOException", err.Error())
		}
		l.mem.write(addr, buf) //nolint:errcheck // just allocated
		l.mem.mu.Lock()
		l.mem.maps[addr] = &mapping{fd: fd, offset: off, write: write}
		l.mem.mu.Unlock()
		return jvm.Long(addr), nil
	})
	reg(osm, "flushImpl", "(JJ)I", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if err := l.writeBack(a[1].Long(), a[2].Long()); err != nil {
			return jvm.Int(-1), nil
		}
		return jvm.Int(0), nil
	})
	reg(osm, "unmapImpl", "(JJ)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		err := l.writeBack(a[1].Long(), a[2].Long())
		l.mem.free(a[1].Long()) //nolint:errcheck // unmapping an unknown address does nothing
		if err != nil {
			return jvm.Value{}, t.Throw("java/io/IOException", err.Error())
		}
		return jvm.Value{}, nil
	})
	reg(osm, "loadImpl", "(JJ)I", func(*jvm.Thread, []jvm.Value) (jvm.Value, error) { return jvm.Int(0), nil })
	reg(osm, "isLoadedImpl", "(JJ)Z", func(*jvm.Thread, []jvm.Value) (jvm.Value, error) { return jvm.Bool(true), nil })

	reg("org/apache/harmony/nio/AddressUtil", "getFDAddress", "(Ljava/io/FileDescriptor;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if a[0].IsNull() {
			return jvm.Long(0), nil
		}
		fd := a[0].Ref()
		f := fd.Class().DeclaredField("descriptor", "J")
		if f == nil {
			return jvm.Long(0), nil
		}
		return fd.Get(f), nil
	})
}

// writeBack writes a read-write mapping at addr back to its file.
func (l *library) writeBack(addr, size int64) error {
	l.mem.mu.Lock()
	mp := l.mem.maps[addr]
	l.mem.mu.Unlock()
	if mp == nil || !mp.write {
		return nil
	}
	f := l.file(mp.fd)
	if f == nil || f.wfile == nil {
		return errors.New("mapped file is closed")
	}
	b, err := l.mem.read(addr, size)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	pos, err := f.wfile.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err := f.wfile.Seek(mp.offset, io.SeekStart); err != nil {
		return err
	}
	_, err = f.wfile.Write(b)
	if _, serr := f.wfile.Seek(pos, io.SeekStart); err == nil {
		err = serr
	}
	return err
}
