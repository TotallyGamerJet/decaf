// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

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

// TestVerifyCompiled runs both verifiers on every method javac compiled
// for the tests (except the disassembler's fixtures, compiled against the
// JDK's library): type checking must accept every version 50 method without
// falling back to inference, and inference must accept every method.
func TestVerifyCompiled(t *testing.T) {
	dirs := []string{"classes-rt", "classes", "classes-old/1.1", "classes-old/1.2", "classes-old/1.3", "classes-old/1.4", "classes-old/1.5"}
	var checked, inferred int
	for _, dir := range dirs {
		vm := newTestVM(t, Options{}, os.DirFS(filepath.Join("testdata", dir)))
		var names []string
		err := fs.WalkDir(os.DirFS(filepath.Join("testdata", dir)), ".", func(path string, d fs.DirEntry, err error) error {
			// The disassembler fixtures need the JDK's own library.
			if err == nil && strings.HasSuffix(path, ".class") && !strings.HasPrefix(path, "disasm/") {
				names = append(names, strings.TrimSuffix(path, ".class"))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		err = vm.Do(context.Background(), func(th *Thread) error {
			for _, name := range names {
				c, err := vm.app.load(th, name)
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				if err := c.link(th); err != nil {
					t.Errorf("%s/%s: %v", dir, name, err)
					continue
				}
				for _, m := range c.methods {
					insns, err := m.verifyStatic()
					if err != nil || insns == nil {
						continue
					}
					if c.file.Major >= 50 {
						if err := newVerifier(th, m, insns).typecheck(); err != nil {
							t.Errorf("type checking %s/%s: %v", dir, m, err)
						}
						checked++
					}
					if err := newVerifier(th, m, insns).infer(); err != nil {
						t.Errorf("type inference %s/%s: %v", dir, m, err)
					}
					inferred++
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("type checked %d methods, inferred %d", checked, inferred)
	if checked < 400 || inferred < checked {
		t.Errorf("only %d and %d methods verified", checked, inferred)
	}
}

// TestVerifyTypes checks that code breaking the structural constraints of
// JVMS §4.8.2 fails with VerifyError, both by type inference (version 49)
// and in version 50, where the missing stack map fails type checking and
// inference, the fallback, must fail too.
func TestVerifyTypes(t *testing.T) {
	for _, c := range []struct {
		name string
		m    method
	}{
		{"stack underflow", method{desc: "()V", code: code(Pop, Return)}},
		{"max_stack", method{desc: "()V", stack: 1, code: code(Iconst0, Iconst0, Pop2, Return)}},
		{"long past max_stack", method{desc: "()V", stack: 1, code: code(Lconst0, Pop2, Return)}},
		{"float as int", method{desc: "()I", code: code(Fconst0, Ireturn)}},
		{"int as long", method{desc: "()V", code: code(Iconst0, Iconst0, Ladd, Pop2, Return)}},
		{"null as int", method{desc: "()V", code: code(AconstNull, Iconst0, Iadd, Pop, Return)}},
		{"half a long", method{desc: "()V", code: code(Lconst0, Pop, Pop, Return)}},
		{"dup a long", method{desc: "()V", code: code(Lconst0, Dup, Pop, Pop2, Return)}},
		{"swap a long", method{desc: "()V", code: code(Iconst0, Lconst0, Swap, Pop, Pop2, Return)}},
		{"unset local", method{desc: "()I", code: code(Iload1, Ireturn)}},
		{"float local as int", method{desc: "(F)I", code: code(Iload0, Ireturn)}},
		{"second half of a long", method{desc: "(J)I", code: code(Iload1, Ireturn)}},
		{"long local split by a store", method{desc: "(J)J", code: code(Iconst0, Istore1, Lload0, Lreturn)}},
		{"return in an int method", method{desc: "()I", code: code(Return)}},
		{"ireturn in a void method", method{desc: "()V", code: code(Iconst0, Ireturn)}},
		{"areturn of the wrong class", method{desc: "(Ljava/lang/Object;)Ljava/lang/String;", code: code(Aload0, Areturn)}},
		{"argument type", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(Fconst0, Iconst0, Invokestatic, w(int(b.methodRef("T", "add", "(II)I"))), Ireturn)
		}}},
		{"receiver type", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(Ldc, int(b.str("s")), Invokevirtual, w(int(b.methodRef("java/lang/Integer", "intValue", "()I"))), Ireturn)
		}}},
		{"uninitialized receiver", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(New, w(int(b.class("T"))), Invokevirtual, w(int(b.methodRef("java/lang/Object", "hashCode", "()I"))), Ireturn)
		}}},
		{"uninitialized return", method{desc: "()Ljava/lang/Object;", code: func(b *classBuilder) []byte {
			return bc(New, w(int(b.class("T"))), Areturn)
		}}},
		{"wrong constructor class", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(New, w(int(b.class("T"))), Invokespecial, w(int(b.methodRef("java/lang/Object", "<init>", "()V"))), Return)
		}}},
		{"falls off the end", method{desc: "()V", code: code(Iconst0, Pop)}},
		{"stack heights differ", method{desc: "(I)V", code: code(Iload0, Ifeq, w(4), Iconst0, Return)}},
		{"getfield on a String", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(Ldc, int(b.str("s")), Getfield, w(int(b.fieldRef("T", "fi", "I"))), Ireturn)
		}}},
		{"putfield of a float", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(New, w(int(b.class("T"))), Dup, Invokespecial, w(int(b.methodRef("T", "<init>", "()V"))),
				Fconst0, Putfield, w(int(b.fieldRef("T", "fi", "I"))), Return)
		}}},
		{"putstatic of a String", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Ldc, int(b.str("s")), Putstatic, w(int(b.fieldRef("T", "si", "I"))), Return)
		}}},
		{"athrow of a String", method{desc: "()V", code: func(b *classBuilder) []byte { return bc(Ldc, int(b.str("s")), Athrow) }}},
		{"aaload of an int array", method{desc: "()V", code: code(Iconst1, Newarray, 10, Iconst0, Aaload, Pop, Return)}},
		{"iaload of a byte array", method{desc: "()V", code: code(Iconst1, Newarray, 8, Iconst0, Iaload, Pop, Return)}},
		{"aastore of an int", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Iconst1, Anewarray, w(int(b.class("java/lang/Object"))), Iconst0, Iconst0, Aastore, Return)
		}}},
		{"arraylength of a String", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(Ldc, int(b.str("s")), Arraylength, Ireturn)
		}}},
		{"monitorenter of an int", method{desc: "()V", code: code(Iconst0, Monitorenter, Return)}},
		{"ret of an int", method{desc: "()V", code: code(Iconst0, Istore1, Ret, 1)}},
		{"aload of a return address", method{desc: "()V", code: code(Jsr, w(4), Return, Astore1, Aload1, Pop, Ret, 1)}},
		{"recursive subroutine", method{desc: "()V", code: code(Jsr, w(4), Return, Astore1, Jsr, w(0), Ret, 1)}},
		{"protected clone of another class", method{desc: "()Ljava/lang/Object;", code: func(b *classBuilder) []byte {
			return bc(Ldc, int(b.str("s")), Invokevirtual, w(int(b.methodRef("java/lang/Object", "clone", "()Ljava/lang/Object;"))), Areturn)
		}}},
		{"invokespecial of an unrelated class", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(New, w(int(b.class("T"))), Dup, Invokespecial, w(int(b.methodRef("T", "<init>", "()V"))),
				Invokespecial, w(int(b.methodRef("java/lang/String", "length", "()I"))), Ireturn)
		}}},
		{"constructor without super", method{desc: "()V", code: code(Return), extra: func(b *classBuilder) {
			b.method(AccPublic, "<init>", "(I)V", b.code(1, 2, bc(Return), nil))
		}}},
		{"catch of a non-Throwable", method{desc: "()V", code: code(Nop, Return, Pop, Return),
			handlers: []handler{{0, 1, 2, "java/lang/String"}}}},
	} {
		for _, major := range []uint16{49, 50} {
			t.Run(fmt.Sprintf("%s/%d", c.name, major), func(t *testing.T) {
				m := c.m
				m.major = major
				_, _, err := m.run(t)
				wantException(t, err, "java/lang/VerifyError")
			})
		}
	}
}

// TestVerifyStackMap checks type checking against a StackMapTable: a
// method whose stack map is wrong fails type checking, and, as in HotSpot,
// still runs when type inference accepts it.
func TestVerifyStackMap(t *testing.T) {
	// static int m(int x) { return x != 0 ? 1 : 2; }
	//  0 iload_0; 1 ifeq 7; 4 iconst_1; 5 ireturn; 6 nop; 7 iconst_2; 8 ireturn
	// with a frame at 6 (after ireturn, needed for nop) and 7.
	body := bc(Iload0, Ifeq, w(6), Iconst1, Ireturn, Nop, Iconst2, Ireturn)
	build := func(local VerificationTag) []byte {
		b := newClass("T", "java/lang/Object")
		b.major = 50
		// full_frame at 6 and same_frame at 7: locals [local].
		smt := bc(w(2), 255, w(6), w(1), int(local), w(0), 0)
		b.method(AccPublic|AccStatic, "m", "(I)I", b.code(1, 1, body, nil, b.attr("StackMapTable", smt)))
		return b.bytes()
	}
	for _, c := range []struct {
		local VerificationTag
		ok    bool
	}{{VTInteger, true}, {VTTop, true}, {VTFloat, false}} {
		vm := newTestVM(t, Options{}, fstest.MapFS{"T.class": {Data: build(c.local)}})
		err := vm.Do(context.Background(), func(th *Thread) error {
			cls, err := vm.app.load(th, "T")
			if err != nil {
				return err
			}
			m := cls.DeclaredMethod("m", "(I)I")
			insns, err := m.verifyStatic()
			if err != nil {
				return err
			}
			if err := newVerifier(th, m, insns).typecheck(); (err == nil) != c.ok {
				t.Errorf("stack map local %v: type checking gives %v", c.local, err)
			}
			if err := newVerifier(th, m, insns).infer(); err != nil {
				t.Errorf("stack map local %v: type inference gives %v", c.local, err)
			}
			v, err := th.CallStatic(cls, "m", "(I)I", Int(0))
			if err != nil || v.Int() != 2 {
				t.Errorf("stack map local %v: m(0) = %d, %v", c.local, v.Int(), err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
