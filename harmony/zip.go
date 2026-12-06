// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"bytes"
	"compress/flate"
	"errors"
	"hash"
	"hash/adler32"
	"hash/crc32"
	"io"
	"runtime"
	"sync"

	"github.com/TotallyGamerJet/decaf"
)

// java.util.zip's natives, on compress/flate. The zlib framing (RFC 1950)
// is done here, so that preset dictionaries and the exact count of input
// consumed, which GZIPInputStream and ZipInputStream need to find what
// follows the compressed data, work as zlib's do.

// zipStreams holds the open Inflater and Deflater streams by handle.
type zipStreams struct {
	mu       sync.Mutex
	next     int64
	inflates map[int64]*inflateStream
	deflates map[int64]*deflateStream
}

func (z *zipStreams) add(inf *inflateStream, def *deflateStream) int64 {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.inflates == nil {
		z.inflates = map[int64]*inflateStream{}
		z.deflates = map[int64]*deflateStream{}
	}
	z.next++
	if inf != nil {
		z.inflates[z.next] = inf
	} else {
		z.deflates[z.next] = def
	}
	return z.next
}

func (z *zipStreams) inflater(h int64) *inflateStream {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.inflates[h]
}

func (z *zipStreams) deflater(h int64) *deflateStream {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.deflates[h]
}

// end closes and forgets a stream.
func (z *zipStreams) end(h int64) {
	z.mu.Lock()
	inf := z.inflates[h]
	delete(z.inflates, h)
	delete(z.deflates, h)
	z.mu.Unlock()
	if inf != nil {
		inf.close()
	}
}

// An inflateStream decompresses on a goroutine of its own, which reads its
// input a byte at a time from the buffer Java code last set and waits when
// that runs out; inflate returns what it has produced by then.
type inflateStream struct {
	noHeader bool

	mu       sync.Mutex
	cond     *sync.Cond
	in       []byte // input not yet consumed
	reqN     int    // output requested from the goroutine, 0 for none
	inFlight bool   // the goroutine is producing output
	out      []byte // output produced, not yet returned
	starved  bool   // the goroutine is waiting for input
	needDict bool   // the goroutine is waiting for a dictionary
	dict     []byte
	dictID   uint32
	err      error // io.EOF once the stream has ended, or why it failed
	closed   bool
	totalIn  int64
	totalOut int64
	adler    hash.Hash32
}

var errDataCheck = errors.New("incorrect data check")
var errHeader = errors.New("incorrect header check")
var errStreamClosed = errors.New("stream closed")

func newInflateStream(noHeader bool) *inflateStream {
	s := &inflateStream{noHeader: noHeader, adler: adler32.New()}
	s.cond = sync.NewCond(&s.mu)
	go s.run()
	return s
}

func (s *inflateStream) close() {
	s.mu.Lock()
	s.closed = true
	s.cond.Broadcast()
	s.mu.Unlock()
}

// ReadByte gives the decompressor one byte of input, waiting for Java code
// to provide it.
func (s *inflateStream) ReadByte() (byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.in) == 0 && !s.closed {
		s.starved = true
		s.cond.Broadcast()
		s.cond.Wait()
	}
	s.starved = false
	if s.closed {
		return 0, errStreamClosed
	}
	b := s.in[0]
	s.in = s.in[1:]
	s.totalIn++
	return b, nil
}

func (s *inflateStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b, err := s.ReadByte()
	if err != nil {
		return 0, err
	}
	p[0] = b
	return 1, nil
}

func (s *inflateStream) readFull(n int) ([]byte, error) {
	b := make([]byte, n)
	for i := range b {
		var err error
		if b[i], err = s.ReadByte(); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// fail records the end of the stream.
func (s *inflateStream) fail(err error) {
	s.mu.Lock()
	s.err = err
	s.inFlight = false
	s.cond.Broadcast()
	s.mu.Unlock()
}

// run is the decompressing goroutine.
func (s *inflateStream) run() {
	var dict []byte
	if !s.noHeader {
		h, err := s.readFull(2)
		if err != nil {
			s.fail(err)
			return
		}
		if h[0]&0x0f != 8 || h[0]>>4 > 7 || (uint16(h[0])<<8|uint16(h[1]))%31 != 0 {
			s.fail(errHeader)
			return
		}
		if h[1]&0x20 != 0 {
			id, err := s.readFull(4)
			if err != nil {
				s.fail(err)
				return
			}
			s.mu.Lock()
			s.dictID = uint32(id[0])<<24 | uint32(id[1])<<16 | uint32(id[2])<<8 | uint32(id[3])
			s.needDict = true
			s.cond.Broadcast()
			for s.dict == nil && !s.closed {
				s.cond.Wait()
			}
			dict, s.needDict = s.dict, false
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
		}
	}
	zr := flate.NewReaderDict(s, dict)
	var buf []byte
	for {
		s.mu.Lock()
		for s.reqN == 0 && !s.closed {
			s.cond.Wait()
		}
		n, closed := s.reqN, s.closed
		s.reqN = 0
		s.mu.Unlock()
		if closed {
			return
		}
		if cap(buf) < n {
			buf = make([]byte, n)
		}
		k, err := zr.Read(buf[:n])
		if errors.Is(err, io.ErrUnexpectedEOF) && s.isClosed() {
			return
		}
		s.mu.Lock()
		s.out = append(s.out, buf[:k]...)
		s.totalOut += int64(k)
		s.adler.Write(buf[:k]) //nolint:errcheck // hashes do not fail
		s.inFlight = false
		s.cond.Broadcast()
		s.mu.Unlock()
		if err == io.EOF {
			if !s.noHeader {
				trailer, terr := s.readFull(4)
				if terr != nil {
					s.fail(terr)
					return
				}
				want := uint32(trailer[0])<<24 | uint32(trailer[1])<<16 | uint32(trailer[2])<<8 | uint32(trailer[3])
				if s.adler.Sum32() != want {
					s.fail(errDataCheck)
					return
				}
			}
			s.fail(io.EOF)
			return
		}
		if err != nil {
			s.fail(err)
			return
		}
	}
}

func (s *inflateStream) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// inflate returns up to n bytes of output: what is ready, or what the
// decompressor produces before it needs more input or a dictionary.
func (s *inflateStream) inflate(n int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.out) == 0 && s.err == nil && n > 0 {
		if !s.inFlight && !s.needDict {
			s.reqN, s.inFlight = n, true
			s.cond.Broadcast()
		}
		for s.inFlight && s.err == nil && (!s.starved || len(s.in) != 0) && !s.needDict {
			s.cond.Wait()
		}
	}
	k := min(n, len(s.out))
	b := s.out[:k:k]
	s.out = s.out[k:]
	if s.err != nil && s.err != io.EOF && len(b) == 0 {
		return nil, s.err
	}
	return b, nil
}

// A deflateStream compresses with flate.Writer into a buffer that deflate
// drains.
type deflateStream struct {
	noHeader bool
	level    int
	strategy int
	dict     []byte

	w        *flate.Writer
	out      bytes.Buffer
	adler    hash.Hash32
	started  bool // the zlib header has been written
	finished bool // the stream has been closed
	totalIn  int64
	totalOut int64
}

// Deflater's strategies.
const (
	zFiltered    = 1
	zHuffmanOnly = 2
	zNoFlush     = 0
	zSyncFlush   = 2
	zFinish      = 4
)

func (d *deflateStream) reset() {
	d.w, d.started, d.finished = nil, false, false
	d.out.Reset()
	d.adler = adler32.New()
	d.totalIn, d.totalOut = 0, 0
}

// start writes the zlib header and makes the compressor, once.
func (d *deflateStream) start() error {
	if d.started {
		return nil
	}
	d.started = true
	level := d.level
	if level < 0 {
		level = flate.DefaultCompression
	}
	if d.strategy == zHuffmanOnly {
		level = flate.HuffmanOnly
	}
	if !d.noHeader {
		// CMF: deflate, 32K window. FLG: the level's class, the dictionary
		// flag, and the check bits.
		lv := byte(2)
		switch {
		case d.level == 0 || d.level == 1 || d.strategy == zHuffmanOnly:
			lv = 0
		case d.level >= 2 && d.level <= 5:
			lv = 1
		case d.level == 7 || d.level == 8 || d.level == 9:
			lv = 3
		}
		flg := lv << 6
		if d.dict != nil {
			flg |= 0x20
		}
		cmf := byte(0x78)
		flg += byte(31 - (uint16(cmf)<<8|uint16(flg))%31)
		d.out.Write([]byte{cmf, flg}) //nolint:errcheck // bytes.Buffer
		if d.dict != nil {
			id := adler32.Checksum(d.dict)
			d.out.Write([]byte{byte(id >> 24), byte(id >> 16), byte(id >> 8), byte(id)}) //nolint:errcheck
		}
	}
	w, err := flate.NewWriterDict(&d.out, level, d.dict)
	d.w = w
	return err
}

func (d *deflateStream) write(b []byte) error {
	if err := d.start(); err != nil {
		return err
	}
	d.totalIn += int64(len(b))
	d.adler.Write(b) //nolint:errcheck // hashes do not fail
	_, err := d.w.Write(b)
	return err
}

func (d *deflateStream) flush(mode int32) error {
	if d.finished {
		return nil
	}
	if err := d.start(); err != nil {
		return err
	}
	switch mode {
	case zSyncFlush:
		return d.w.Flush()
	case zFinish:
		d.finished = true
		if err := d.w.Close(); err != nil {
			return err
		}
		if !d.noHeader {
			s := d.adler.Sum32()
			d.out.Write([]byte{byte(s >> 24), byte(s >> 16), byte(s >> 8), byte(s)}) //nolint:errcheck
		}
	}
	return nil
}

func (l *library) registerZip(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	nothing := func(*decaf.Thread, []decaf.Value) (decaf.Value, error) { return decaf.Value{}, nil }
	setField := func(o *decaf.Object, name, desc string, v decaf.Value) {
		if f := o.Class().DeclaredField(name, desc); f != nil {
			o.Set(f, v)
		}
	}

	reg("java/util/zip/CRC32", "updateImpl", "([BIIJ)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		return decaf.Long(int64(crc32.Update(uint32(a[4].Long()), crc32.IEEETable, goBytes(b)))), nil
	})
	reg("java/util/zip/CRC32", "updateByteImpl", "(BJ)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Long(int64(crc32.Update(uint32(a[2].Long()), crc32.IEEETable, []byte{byte(a[1].Int())}))), nil
	})
	reg("java/util/zip/Adler32", "updateImpl", "([BIIJ)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		return decaf.Long(int64(adler32Update(uint32(a[4].Long()), goBytes(b)))), nil
	})
	reg("java/util/zip/Adler32", "updateByteImpl", "(IJ)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Long(int64(adler32Update(uint32(a[2].Long()), []byte{byte(a[1].Int())}))), nil
	})

	const inf = "java/util/zip/Inflater"
	reg(inf, "oneTimeInitialization", "()V", nothing)
	reg(inf, "createStream", "(Z)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		s := newInflateStream(a[1].Bool())
		h := l.zip.add(s, nil)
		// The VM runs no finalizers: end the stream when its Inflater is
		// collected, if Java code did not.
		runtime.AddCleanup(a[0].Ref(), l.zip.end, h)
		return decaf.Long(h), nil
	})
	infl := func(t *decaf.Thread, h decaf.Value) (*inflateStream, error) {
		s := l.zip.inflater(h.Long())
		if s == nil {
			return nil, t.Throw("java/lang/IllegalStateException", "")
		}
		return s, nil
	}
	reg(inf, "endImpl", "(J)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		l.zip.end(a[1].Long())
		return decaf.Value{}, nil
	})
	reg(inf, "resetImpl", "(J)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		old, err := infl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		old.close()
		l.zip.mu.Lock()
		l.zip.inflates[a[1].Long()] = newInflateStream(old.noHeader)
		l.zip.mu.Unlock()
		return decaf.Value{}, nil
	})
	reg(inf, "setInputImpl", "([BIIJ)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		s, err := infl(t, a[4])
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		s.mu.Lock()
		s.in = goBytes(b)
		s.cond.Broadcast()
		s.mu.Unlock()
		return decaf.Value{}, nil
	})
	reg(inf, "setDictionaryImpl", "([BIIJ)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		s, err := infl(t, a[4])
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		dict := goBytes(b)
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.needDict || adler32.Checksum(dict) != s.dictID {
			return decaf.Value{}, t.Throw("java/lang/IllegalArgumentException", "")
		}
		s.dict = dict
		s.cond.Broadcast()
		return decaf.Value{}, nil
	})
	reg(inf, "inflateImpl", "([BIIJ)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		self := a[0].Ref()
		s, err := infl(t, a[4])
		if err != nil {
			return decaf.Value{}, err
		}
		dst, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := s.inflate(len(dst))
		if err != nil {
			return decaf.Value{}, t.Throw("java/util/zip/DataFormatException", err.Error())
		}
		putBytes(dst, b)
		s.mu.Lock()
		finished := s.err == io.EOF && len(s.out) == 0
		needDict := s.needDict
		left := len(s.in)
		s.mu.Unlock()
		setField(self, "finished", "Z", decaf.Bool(finished))
		setField(self, "needsDictionary", "Z", decaf.Bool(needDict))
		if f := self.Class().DeclaredField("inLength", "I"); f != nil {
			setField(self, "inRead", "I", decaf.Int(self.Get(f).Int()-int32(left)))
		}
		return decaf.Int(int32(len(b))), nil
	})
	reg(inf, "getAdlerImpl", "(J)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		s, err := infl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case s.needDict:
			return decaf.Int(int32(s.dictID)), nil
		case s.noHeader:
			return decaf.Int(1), nil
		}
		return decaf.Int(int32(s.adler.Sum32())), nil
	})
	reg(inf, "getTotalInImpl", "(J)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		s, err := infl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return decaf.Long(s.totalIn), nil
	})
	reg(inf, "getTotalOutImpl", "(J)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		s, err := infl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return decaf.Long(s.totalOut - int64(len(s.out))), nil
	})

	const def = "java/util/zip/Deflater"
	reg(def, "oneTimeInitialization", "()V", nothing)
	reg(def, "createStream", "(IIZ)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d := &deflateStream{level: int(a[1].Int()), strategy: int(a[2].Int()), noHeader: a[3].Bool()}
		d.reset()
		return decaf.Long(l.zip.add(nil, d)), nil
	})
	defl := func(t *decaf.Thread, h decaf.Value) (*deflateStream, error) {
		d := l.zip.deflater(h.Long())
		if d == nil {
			return nil, t.Throw("java/lang/IllegalStateException", "")
		}
		return d, nil
	}
	reg(def, "endImpl", "(J)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		l.zip.end(a[1].Long())
		return decaf.Value{}, nil
	})
	reg(def, "resetImpl", "(J)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		d.reset()
		d.dict = nil
		return decaf.Value{}, nil
	})
	reg(def, "setLevelsImpl", "(IIJ)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[3])
		if err != nil {
			return decaf.Value{}, err
		}
		if !d.started {
			d.level, d.strategy = int(a[1].Int()), int(a[2].Int())
		}
		return decaf.Value{}, nil
	})
	reg(def, "setDictionaryImpl", "([BIIJ)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[4])
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		if d.started {
			return decaf.Value{}, t.Throw("java/lang/IllegalStateException", "")
		}
		d.dict = goBytes(b)
		if !d.noHeader {
			d.adler = adler32.New()
		}
		return decaf.Value{}, nil
	})
	reg(def, "setInputImpl", "([BIIJ)V", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[4])
		if err != nil {
			return decaf.Value{}, err
		}
		b, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		if d.finished {
			return decaf.Value{}, nil
		}
		// The input is compressed at once: the output waits in the buffer.
		if err := d.write(goBytes(b)); err != nil {
			return decaf.Value{}, t.Throw("java/lang/IllegalArgumentException", err.Error())
		}
		return decaf.Value{}, nil
	})
	reg(def, "deflateImpl", "([BIIJI)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		self := a[0].Ref()
		d, err := defl(t, a[4])
		if err != nil {
			return decaf.Value{}, err
		}
		dst, err := byteRange(t, a[1].Ref(), a[2].Int(), a[3].Int())
		if err != nil {
			return decaf.Value{}, err
		}
		if mode := a[5].Int(); mode != zNoFlush {
			if err := d.flush(mode); err != nil {
				return decaf.Value{}, t.Throw("java/lang/IllegalArgumentException", err.Error())
			}
		}
		b := d.out.Next(len(dst))
		putBytes(dst, b)
		d.totalOut += int64(len(b))
		if f := self.Class().DeclaredField("inLength", "I"); f != nil {
			setField(self, "inRead", "I", self.Get(f))
		}
		setField(self, "finished", "Z", decaf.Bool(d.finished && d.out.Len() == 0))
		return decaf.Int(int32(len(b))), nil
	})
	reg(def, "getAdlerImpl", "(J)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		if d.noHeader {
			return decaf.Int(1), nil
		}
		return decaf.Int(int32(d.adler.Sum32())), nil
	})
	reg(def, "getTotalInImpl", "(J)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		return decaf.Long(d.totalIn), nil
	})
	reg(def, "getTotalOutImpl", "(J)J", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		d, err := defl(t, a[1])
		if err != nil {
			return decaf.Value{}, err
		}
		return decaf.Long(d.totalOut), nil
	})
}

// adler32Update continues an Adler-32 checksum.
func adler32Update(adler uint32, p []byte) uint32 {
	const mod = 65521
	s1, s2 := adler&0xffff, adler>>16
	for len(p) > 0 {
		n := min(len(p), 5552)
		for _, b := range p[:n] {
			s1 += uint32(b)
			s2 += s1
		}
		s1 %= mod
		s2 %= mod
		p = p[n:]
	}
	return s2<<16 | s1
}
