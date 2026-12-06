// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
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

// FuzzVerifyCode puts fuzzed bytecode in a method and links its class. The
// verifier must not panic, and code it accepts must run without failing
// inside the VM: the interpreter trusts verified code.
func FuzzVerifyCode(f *testing.F) {
	f.Add([]byte{byte(Iload0), byte(Iconst1), byte(Iadd), byte(Ireturn)}, uint8(2), uint8(1), false)
	f.Add([]byte{byte(Iload0), byte(Ifeq), 0, 5, byte(Iconst1), byte(Ireturn), byte(Iconst2), byte(Ireturn)}, uint8(1), uint8(1), true)
	f.Add([]byte{byte(Jsr), 0, 5, byte(Iload0), byte(Ireturn), byte(Astore1), byte(Iinc), 0, 10, byte(Ret), 1}, uint8(1), uint8(2), true)
	f.Add([]byte{byte(Iconst2), byte(Newarray), 10, byte(Dup), byte(Iconst1), byte(Iload0), byte(Iastore), byte(Iconst1), byte(Iaload), byte(Ireturn)}, uint8(4), uint8(1), false)
	f.Add([]byte{byte(Iload0), byte(Lookupswitch), 0, 0, 0, 0, 0, 19, 0, 0, 0, 1, 0, 0, 0, 5, 0, 0, 0, 21, byte(Iconst0), byte(Ireturn), byte(Iconst1), byte(Ireturn)}, uint8(1), uint8(1), false)
	f.Fuzz(func(t *testing.T, code []byte, stack, locals uint8, old bool) {
		if len(code) == 0 || len(code) > 512 {
			return
		}
		m := method{desc: "(I)I", stack: uint16(stack), locals: max(uint16(locals), 1), code: func(b *classBuilder) []byte {
			// Give the code constants of every kind to refer to.
			b.integer(7)
			b.float(1.5)
			b.long(9)
			b.double(2.5)
			b.str("s")
			b.fieldRef("T", "si", "I")
			b.fieldRef("T", "fo", "Ljava/lang/Object;")
			b.methodRef("java/lang/String", "length", "()I")
			b.ref(TagInterfaceMethodref, "java/lang/CharSequence", "length", "()I")
			b.class("[I")
			return code
		}}
		m.major = 50
		if old {
			m.major = 49
		}
		m.opts.Limits = Limits{MaxInstructions: 20000, MaxStackDepth: 64, MaxAllocation: 1 << 22, MaxArrayLength: 1 << 16, MaxThreads: 4}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		m.ctx = ctx
		_, _, err := m.run(t)
		var ie *InternalError
		if errors.As(err, &ie) {
			t.Fatalf("verified code failed inside the VM: %v\n%s", ie, ie.Stack)
		}
	})
}
