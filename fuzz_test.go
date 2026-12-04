// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package jvm

import (
	"io"
	"os"
	"testing"
)

func addFixtureSeeds(f *testing.F) {
	for _, path := range fixtureClasses(f) {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
}

// FuzzParseClassFile parses arbitrary bytes as a class file and, when that
// works, disassembles it and decodes all of its code.
func FuzzParseClassFile(f *testing.F) {
	addFixtureSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		cf, err := ParseClassFile(data)
		if err != nil {
			return
		}
		if err := cf.Disassemble(io.Discard); err != nil {
			t.Fatal(err)
		}
	})
}

// FuzzConstantPool parses arbitrary bytes as a constant pool.
func FuzzConstantPool(f *testing.F) {
	f.Add([]byte{0, 3, 1, 0, 1, 'A', 7, 0, 1})
	f.Add([]byte{0, 3, 5, 0, 0, 0, 0, 0, 0, 0, 1})
	f.Add([]byte{0, 4, 12, 0, 2, 0, 3, 1, 0, 1, 'f', 1, 0, 1, 'I'})
	f.Fuzz(func(t *testing.T, data []byte) {
		cp, err := parseConstantPool(&reader{b: data}, 50)
		if err != nil {
			return
		}
		if err := cp.check(); err != nil {
			return
		}
		for i := range cp {
			cp.MemberRef(uint16(i), TagMethodref) //nolint:errcheck // only checking for panics
			cp.ClassName(uint16(i))               //nolint:errcheck
		}
	})
}

// FuzzModifiedUTF8 checks that decoding never panics and that whatever
// decodes encodes back to bytes that decode to the same string.
func FuzzModifiedUTF8(f *testing.F) {
	f.Add([]byte("hello"))
	f.Add([]byte{0xc0, 0x80})
	f.Add([]byte{0xed, 0xa0, 0xbd, 0xed, 0xb8, 0x80})
	f.Add([]byte{0xed, 0xa0, 0xbd})
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := decodeMUTF8(data)
		if err != nil {
			return
		}
		s2, err := decodeMUTF8(encodeMUTF8(s))
		if err != nil || s2 != s {
			t.Fatalf("% x: %q re-decoded as %q %v", data, s, s2, err)
		}
		if back := utf16ToString(stringToUTF16(s)); back != s {
			t.Fatalf("%q: UTF-16 round trip gave %q", s, back)
		}
	})
}

// FuzzDescriptor parses arbitrary strings as descriptors and signatures.
func FuzzDescriptor(f *testing.F) {
	for _, s := range []string{"I", "[[Ljava/lang/String;", "(IJ)V", "(La;[D)[La;",
		"<T:Ljava/lang/Object;>(TT;)TT;^Ljava/io/IOException;", "Lp/A<TT;>.B<*>;"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if ft, err := ParseFieldType(s); err == nil {
			if ft.Slots() < 1 || ft.JavaName() == "" {
				t.Fatalf("%q: slots %d name %q", s, ft.Slots(), ft.JavaName())
			}
		}
		if md, err := ParseMethodDescriptor(s); err == nil {
			if md.Return == "" {
				t.Fatalf("%q: no return type", s)
			}
		}
		parseClassSignature(s)  //nolint:errcheck // only checking for panics
		parseMethodSignature(s) //nolint:errcheck
		parseFieldSignature(s)  //nolint:errcheck
	})
}

// FuzzDecodeInstructions decodes arbitrary bytecode.
func FuzzDecodeInstructions(f *testing.F) {
	f.Add([]byte{byte(Tableswitch), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{byte(Wide), byte(Iinc), 1, 2, 3, 4, byte(Return)})
	f.Add([]byte{byte(Lookupswitch), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 2})
	f.Fuzz(func(t *testing.T, code []byte) {
		end := 0
		for ins, err := range Instructions(code, 50) {
			if err != nil {
				return
			}
			if ins.PC != end || ins.Len < 1 || ins.PC+ins.Len > len(code) {
				t.Fatalf("instruction %+v after offset %d in % x", ins, end, code)
			}
			end = ins.PC + ins.Len
		}
		if end != len(code) {
			t.Fatalf("decoded to %d of %d", end, len(code))
		}
	})
}
