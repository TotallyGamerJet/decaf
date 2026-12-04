// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package jvm

import "testing"

// TestVerifyStatic checks that code breaking the static constraints of
// JVMS §4.8.1 is rejected with a VerifyError before it runs.
func TestVerifyStatic(t *testing.T) {
	for _, c := range []struct {
		name     string
		m        method
		ex       string
		handlers []handler
	}{
		{"branch into an instruction", method{desc: "()V", code: code(Goto, w(1), Return)}, "", nil},
		{"branch past the end", method{desc: "()V", code: code(Goto, w(10), Return)}, "", nil},
		{"branch before the start", method{desc: "()V", code: code(Nop, Goto, w(-2), Return)}, "", nil},
		{"switch target", method{desc: "(I)V", code: code(Iload0, Lookupswitch, 0, 0, dw(1), dw(0), Return)}, "", nil},
		{"unsorted lookupswitch", method{desc: "(I)V", code: code(Iload0, Lookupswitch, 0, 0, dw(27), dw(2), dw(5), dw(27), dw(1), dw(27), Return)}, "", nil},
		{"local out of range", method{desc: "()I", locals: 2, code: code(Iload2, Ireturn)}, "", nil},
		{"long local out of range", method{desc: "()J", locals: 2, code: code(Lload1, Lreturn)}, "", nil},
		{"wide local out of range", method{desc: "()I", locals: 2, code: code(Wide, Iload, w(2), Ireturn)}, "", nil},
		{"iinc local out of range", method{desc: "()V", locals: 1, code: code(Iinc, 1, 1, Return)}, "", nil},
		{"ret local out of range", method{desc: "()V", locals: 1, code: code(Ret, 1)}, "", nil},
		{"ldc of a long", method{desc: "()V", code: func(b *classBuilder) []byte { return bc(Ldc, int(b.long(1)), Pop, Return) }}, "", nil},
		{"ldc2_w of an int", method{desc: "()V", code: func(b *classBuilder) []byte { return bc(Ldc2W, w(int(b.integer(1))), Pop2, Return) }}, "", nil},
		{"ldc of a class before 49", method{major: 48, desc: "()V", code: func(b *classBuilder) []byte { return bc(Ldc, int(b.class("T")), Pop, Return) }}, "", nil},
		{"getfield of a method", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Getstatic, w(int(b.methodRef("T", "add", "(II)I"))), Pop, Return)
		}}, "", nil},
		{"invokevirtual of a field", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Invokestatic, w(int(b.fieldRef("T", "si", "I"))), Return)
		}}, "", nil},
		{"invokeinterface of a Methodref", method{desc: "(Ljava/lang/Object;)V", code: func(b *classBuilder) []byte {
			return bc(Aload0, Invokeinterface, w(int(b.methodRef("java/lang/Object", "hashCode", "()I"))), 1, 0, Pop, Return)
		}}, "", nil},
		{"invokeinterface count", method{desc: "(Ljava/lang/CharSequence;)V", code: func(b *classBuilder) []byte {
			return bc(Aload0, Invokeinterface, w(int(b.ref(TagInterfaceMethodref, "java/lang/CharSequence", "length", "()I"))), 2, 0, Pop, Return)
		}}, "", nil},
		{"invokeinterface zero byte", method{desc: "(Ljava/lang/CharSequence;)V", code: func(b *classBuilder) []byte {
			return bc(Aload0, Invokeinterface, w(int(b.ref(TagInterfaceMethodref, "java/lang/CharSequence", "length", "()I"))), 1, 1, Pop, Return)
		}}, "", nil},
		{"invokevirtual <init>", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(AconstNull, Invokevirtual, w(int(b.methodRef("T", "<init>", "()V"))), Return)
		}}, "", nil},
		{"invokestatic <clinit>", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Invokestatic, w(int(b.methodRef("T", "<clinit>", "()V"))), Return)
		}}, "java/lang/ClassFormatError", nil},
		{"new of an array", method{desc: "()V", code: func(b *classBuilder) []byte { return bc(New, w(int(b.class("[I"))), Pop, Return) }}, "", nil},
		{"newarray type", method{desc: "()V", code: code(Iconst1, Newarray, 12, Pop, Return)}, "", nil},
		{"multianewarray dimensions", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Iconst1, Iconst1, Multianewarray, w(int(b.class("[I"))), 2, Pop, Return)
		}}, "", nil},
		{"multianewarray zero dimensions", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Multianewarray, w(int(b.class("[I"))), 0, Pop, Return)
		}}, "", nil},
		{"undefined opcode", method{desc: "()V", code: code(0xcb, Return)}, "", nil},
		{"invokedynamic", method{desc: "()V", code: code(Invokedynamic, w(1), 0, 0, Return)}, "", nil},
		{"truncated", method{desc: "()V", code: code(Return, Sipush, 1)}, "", nil},
		// Exception table ranges are checked when the class file is parsed.
		{"handler range", method{desc: "()V", code: code(Nop, Nop, Return)}, "java/lang/ClassFormatError", []handler{{2, 1, 0, ""}}},
		{"handler range end", method{desc: "()V", code: code(Nop, Nop, Return)}, "java/lang/ClassFormatError", []handler{{0, 4, 0, ""}}},
		{"handler range start", method{desc: "()V", code: code(Sipush, w(1), Pop, Return)}, "", []handler{{1, 3, 3, ""}}},
		{"handler target", method{desc: "()V", code: code(Sipush, w(1), Pop, Return)}, "", []handler{{0, 3, 1, ""}}},
		{"few locals", method{desc: "(JJ)V", locals: 3, code: code(Return)}, "java/lang/ClassFormatError", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.m.handlers = c.handlers
			_, _, err := c.m.run(t)
			ex := c.ex
			if ex == "" {
				ex = "java/lang/VerifyError"
			}
			wantException(t, err, ex)
		})
	}
	// The same code, valid, runs.
	if _, _, err := (method{desc: "(I)V", args: ints(1), code: code(Iload0, Lookupswitch, 0, 0, dw(19), dw(1), dw(5), dw(19), Return)}).run(t); err != nil {
		t.Errorf("valid lookupswitch: %v", err)
	}
}
