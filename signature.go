// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"strings"
)

// Generic signatures (JVMS §4.4.4 in Java SE 6, §4.7.9.1 later) record the
// generic types of classes, fields and methods for compilers and reflection.
// The JVM itself does not use them; this file turns them into Java source
// form for the disassembler.

var errSignature = errors.New("invalid signature")

type sigParser struct {
	s   string
	i   int
	err error
}

func (p *sigParser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *sigParser) fail() {
	if p.err == nil {
		p.err = errSignature
	}
	p.i = len(p.s)
}

func (p *sigParser) expect(c byte) {
	if p.peek() != c {
		p.fail()
		return
	}
	p.i++
}

// ident reads an identifier, which ends at any of the signature punctuation.
func (p *sigParser) ident() string {
	start := p.i
	for p.i < len(p.s) && !strings.ContainsRune(".;[/<>:", rune(p.s[p.i])) {
		p.i++
	}
	if p.i == start {
		p.fail()
	}
	return p.s[start:p.i]
}

// typeParams reads optional type parameters, returning them as Java source
// such as "<T extends java.lang.Comparable<T>>", or "".
func (p *sigParser) typeParams() string {
	if p.peek() != '<' {
		return ""
	}
	p.i++
	var params []string
	for p.peek() != '>' && p.err == nil {
		name := p.ident()
		var bounds []string
		p.expect(':')
		// The class bound may be empty when there are interface bounds.
		if c := p.peek(); c != ':' && c != '>' {
			if b, obj := p.fieldType(); !obj {
				bounds = append(bounds, b)
			}
		}
		for p.peek() == ':' {
			p.i++
			b, _ := p.fieldType()
			bounds = append(bounds, b)
		}
		if len(bounds) > 0 {
			name += " extends " + strings.Join(bounds, " & ")
		}
		params = append(params, name)
	}
	p.expect('>')
	if len(params) == 0 {
		p.fail()
	}
	return "<" + strings.Join(params, ", ") + ">"
}

// fieldType reads a class, array or type-variable signature. It also
// reports whether the type is plain java.lang.Object, which javap leaves out
// of bounds and superclasses.
func (p *sigParser) fieldType() (string, bool) {
	switch p.peek() {
	case 'L':
		p.i++
		var sb strings.Builder
		simple := true
		for {
			name := p.ident()
			for p.peek() == '/' {
				p.i++
				name += "." + p.ident()
			}
			sb.WriteString(name)
			if p.peek() == '<' {
				simple = false
				p.i++
				var args []string
				for p.peek() != '>' && p.err == nil {
					args = append(args, p.typeArg())
				}
				p.expect('>')
				if len(args) == 0 {
					p.fail()
				}
				sb.WriteString("<" + strings.Join(args, ", ") + ">")
			}
			if p.peek() != '.' {
				break
			}
			p.i++
			simple = false
			sb.WriteByte('.')
		}
		p.expect(';')
		s := sb.String()
		return s, simple && s == "java.lang.Object"
	case 'T':
		p.i++
		name := p.ident()
		p.expect(';')
		return name, false
	case '[':
		p.i++
		return p.javaType() + "[]", false
	}
	p.fail()
	return "", false
}

func (p *sigParser) typeArg() string {
	switch p.peek() {
	case '*':
		p.i++
		return "?"
	case '+':
		p.i++
		t, _ := p.fieldType()
		return "? extends " + t
	case '-':
		p.i++
		t, _ := p.fieldType()
		return "? super " + t
	}
	t, _ := p.fieldType()
	return t
}

// javaType reads any type signature, including base types and void.
func (p *sigParser) javaType() string {
	if c := p.peek(); strings.IndexByte("BCDFIJSZV", c) >= 0 && c != 0 {
		p.i++
		return FieldType(string(c)).JavaName()
	}
	t, _ := p.fieldType()
	return t
}

func (p *sigParser) done() error {
	if p.err == nil && p.i != len(p.s) {
		p.fail()
	}
	return p.err
}

// classSignature is a class signature in Java source form.
type classSignature struct {
	typeParams string
	super      string // "" if java.lang.Object
	interfaces []string
}

func parseClassSignature(s string) (classSignature, error) {
	p := &sigParser{s: s}
	var cs classSignature
	cs.typeParams = p.typeParams()
	if super, obj := p.fieldType(); !obj {
		cs.super = super
	}
	for p.peek() == 'L' {
		t, _ := p.fieldType()
		cs.interfaces = append(cs.interfaces, t)
	}
	return cs, p.done()
}

// methodSignature is a method signature in Java source form.
type methodSignature struct {
	typeParams string
	params     []string
	ret        string
	throws     []string
}

func parseMethodSignature(s string) (methodSignature, error) {
	p := &sigParser{s: s}
	var ms methodSignature
	ms.typeParams = p.typeParams()
	p.expect('(')
	for p.peek() != ')' && p.err == nil {
		ms.params = append(ms.params, p.javaType())
	}
	p.expect(')')
	ms.ret = p.javaType()
	for p.peek() == '^' {
		p.i++
		t, _ := p.fieldType()
		ms.throws = append(ms.throws, t)
	}
	return ms, p.done()
}

func parseFieldSignature(s string) (string, error) {
	p := &sigParser{s: s}
	t, _ := p.fieldType()
	return t, p.done()
}
