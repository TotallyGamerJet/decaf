// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"encoding/binary"
	"math"
)

// classBuilder writes class files for tests that need ones javac would not
// write, such as invalid bytecode.
type classBuilder struct {
	major, minor uint16
	pool         []byte
	poolCount    uint16
	poolIndex    map[string]uint16
	flags        AccessFlags
	this, super  uint16
	interfaces   []uint16
	fields       [][]byte
	methods      [][]byte
	attrs        [][]byte
}

func newClass(name, super string) *classBuilder {
	b := &classBuilder{major: 50, poolCount: 1, poolIndex: map[string]uint16{}, flags: AccPublic | AccSuper}
	b.this = b.class(name)
	if super != "" {
		b.super = b.class(super)
	}
	return b
}

func (b *classBuilder) add(key string, slots uint16, entry ...byte) uint16 {
	if i, ok := b.poolIndex[key]; ok {
		return i
	}
	i := b.poolCount
	b.pool = append(b.pool, entry...)
	b.poolCount += slots
	b.poolIndex[key] = i
	return i
}

func u2(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func u4(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func (b *classBuilder) utf8(s string) uint16 {
	enc := encodeMUTF8(s)
	return b.add("u"+s, 1, append(append([]byte{byte(TagUtf8)}, u2(uint16(len(enc)))...), enc...)...)
}

func (b *classBuilder) class(name string) uint16 {
	n := b.utf8(name)
	return b.add("c"+name, 1, append([]byte{byte(TagClass)}, u2(n)...)...)
}

func (b *classBuilder) str(s string) uint16 {
	n := b.utf8(s)
	return b.add("s"+s, 1, append([]byte{byte(TagString)}, u2(n)...)...)
}

func (b *classBuilder) integer(v int32) uint16 {
	return b.add("i"+string(u4(uint32(v))), 1, append([]byte{byte(TagInteger)}, u4(uint32(v))...)...)
}

func (b *classBuilder) float(v float32) uint16 {
	bits := math.Float32bits(v)
	return b.add("f"+string(u4(bits)), 1, append([]byte{byte(TagFloat)}, u4(bits)...)...)
}

func (b *classBuilder) long(v int64) uint16 {
	e := binary.BigEndian.AppendUint64([]byte{byte(TagLong)}, uint64(v))
	return b.add("l"+string(e), 2, e...)
}

func (b *classBuilder) double(v float64) uint16 {
	e := binary.BigEndian.AppendUint64([]byte{byte(TagDouble)}, math.Float64bits(v))
	return b.add("d"+string(e), 2, e...)
}

func (b *classBuilder) nameAndType(name, desc string) uint16 {
	n, d := b.utf8(name), b.utf8(desc)
	return b.add("n"+name+":"+desc, 1, append(append([]byte{byte(TagNameAndType)}, u2(n)...), u2(d)...)...)
}

func (b *classBuilder) ref(tag ConstantTag, class, name, desc string) uint16 {
	c, nt := b.class(class), b.nameAndType(name, desc)
	return b.add(string(rune(tag))+class+"."+name+":"+desc, 1, append(append([]byte{byte(tag)}, u2(c)...), u2(nt)...)...)
}

func (b *classBuilder) fieldRef(class, name, desc string) uint16 {
	return b.ref(TagFieldref, class, name, desc)
}

func (b *classBuilder) methodRef(class, name, desc string) uint16 {
	return b.ref(TagMethodref, class, name, desc)
}

func (b *classBuilder) attr(name string, data []byte) []byte {
	out := append(u2(b.utf8(name)), u4(uint32(len(data)))...)
	return append(out, data...)
}

func (b *classBuilder) field(flags AccessFlags, name, desc string, attrs ...[]byte) {
	f := append(u2(uint16(flags)), u2(b.utf8(name))...)
	f = append(f, u2(b.utf8(desc))...)
	f = append(f, u2(uint16(len(attrs)))...)
	for _, a := range attrs {
		f = append(f, a...)
	}
	b.fields = append(b.fields, f)
}

// handler is an exception-table entry for code.
type handler struct {
	start, end, pc uint16
	catch          string
}

// code builds a Code attribute.
func (b *classBuilder) code(maxStack, maxLocals uint16, bytecode []byte, handlers []handler, attrs ...[]byte) []byte {
	d := append(u2(maxStack), u2(maxLocals)...)
	d = append(d, u4(uint32(len(bytecode)))...)
	d = append(d, bytecode...)
	d = append(d, u2(uint16(len(handlers)))...)
	for _, h := range handlers {
		d = append(d, u2(h.start)...)
		d = append(d, u2(h.end)...)
		d = append(d, u2(h.pc)...)
		var c uint16
		if h.catch != "" {
			c = b.class(h.catch)
		}
		d = append(d, u2(c)...)
	}
	d = append(d, u2(uint16(len(attrs)))...)
	for _, a := range attrs {
		d = append(d, a...)
	}
	return b.attr("Code", d)
}

func (b *classBuilder) method(flags AccessFlags, name, desc string, attrs ...[]byte) {
	m := append(u2(uint16(flags)), u2(b.utf8(name))...)
	m = append(m, u2(b.utf8(desc))...)
	m = append(m, u2(uint16(len(attrs)))...)
	for _, a := range attrs {
		m = append(m, a...)
	}
	b.methods = append(b.methods, m)
}

func (b *classBuilder) bytes() []byte {
	out := u4(0xcafebabe)
	out = append(out, u2(b.minor)...)
	out = append(out, u2(b.major)...)
	out = append(out, u2(b.poolCount)...)
	out = append(out, b.pool...)
	out = append(out, u2(uint16(b.flags))...)
	out = append(out, u2(b.this)...)
	out = append(out, u2(b.super)...)
	out = append(out, u2(uint16(len(b.interfaces)))...)
	for _, i := range b.interfaces {
		out = append(out, u2(i)...)
	}
	for _, list := range [][][]byte{b.fields, b.methods} {
		out = append(out, u2(uint16(len(list)))...)
		for _, m := range list {
			out = append(out, m...)
		}
	}
	out = append(out, u2(uint16(len(b.attrs)))...)
	for _, a := range b.attrs {
		out = append(out, a...)
	}
	return out
}
