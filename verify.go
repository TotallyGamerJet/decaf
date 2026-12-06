// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"fmt"
	"strings"
)

// verify checks the code of every method of the class before it is linked
// (JVMS §4.8, §4.10). A class that fails gets a VerifyError (or, for a
// method that cannot be run at all, a ClassFormatError).
//
// First come the static constraints of §4.8.1 (verifyStatic): that the
// code decodes into instructions, that branches and exception handlers land
// on instruction boundaries, that local-variable and constant-pool operands
// are in range and of the right kind, and so on. Then the structural
// constraints of §4.8.2, the types of stack and local values, are checked
// by type checking or type inference (verifyTypes). The interpreter relies
// on both.
func (c *Class) verify(t *Thread) error {
	for _, m := range c.methods {
		if err := t.stopped(); err != nil {
			return err
		}
		insns, err := m.verifyStatic()
		if err != nil {
			return err
		}
		if insns == nil {
			continue
		}
		if err := m.verifyTypes(t, insns); err != nil {
			return err
		}
	}
	return nil
}

// verifyStatic checks the static constraints of the method's code and
// returns its instructions, or nil if it has no code.
func (m *Method) verifyStatic() ([]Instruction, error) {
	code := m.code
	if code == nil {
		return nil, nil
	}
	file := m.class.file
	cp := file.ConstantPool
	major := file.Major
	fail := func(pc int, format string, args ...any) error {
		return linkErrorf("java/lang/VerifyError", "(class: %s, method: %s signature: %s) bytecode offset %d: %s",
			m.class.name, m.name, m.desc, pc, fmt.Sprintf(format, args...))
	}
	bc := code.Bytecode
	if len(bc) == 0 || len(bc) >= 65536 {
		return nil, linkErrorf("java/lang/ClassFormatError", "method %s%s in class %s has code of length %d", m.name, m.desc, m.class.name, len(bc))
	}
	if int(code.MaxLocals) < m.argSlots {
		return nil, linkErrorf("java/lang/ClassFormatError", "method %s%s in class %s has %d locals for %d argument slots",
			m.name, m.desc, m.class.name, code.MaxLocals, m.argSlots)
	}

	// Decode the code and mark where each instruction starts.
	start := make([]bool, len(bc)+1)
	var insns []Instruction
	for pc := 0; pc < len(bc); {
		ins, err := DecodeInstruction(bc, pc, major)
		if err != nil {
			return nil, fail(pc, "%s", err.(*DecodeError).Msg)
		}
		start[pc] = true
		insns = append(insns, ins)
		pc += ins.Len
	}

	local := func(ins Instruction, size int) error {
		if ins.Index+size > int(code.MaxLocals) {
			return fail(ins.PC, "%v uses local %d of %d", ins.Op, ins.Index+size-1, code.MaxLocals)
		}
		return nil
	}
	target := func(ins Instruction, to int) error {
		if to < 0 || to >= len(bc) || !start[to] {
			return fail(ins.PC, "%v branches to %d, which is not an instruction", ins.Op, to)
		}
		return nil
	}
	tag := func(ins Instruction, want ...ConstantTag) (ConstantTag, error) {
		got := cp.Tag(uint16(ins.Index))
		for _, w := range want {
			if got == w {
				return got, nil
			}
		}
		return got, fail(ins.PC, "%v refers to constant %d, a %v", ins.Op, ins.Index, got)
	}

	for _, ins := range insns {
		op := ins.Op
		switch op {
		case Iload, Fload, Aload, Istore, Fstore, Astore, Ret, Iinc:
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Lload, Dload, Lstore, Dstore:
			if err := local(ins, 2); err != nil {
				return nil, err
			}
		case Iload0, Iload1, Iload2, Iload3:
			ins.Index = int(op - Iload0)
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Fload0, Fload1, Fload2, Fload3:
			ins.Index = int(op - Fload0)
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Aload0, Aload1, Aload2, Aload3:
			ins.Index = int(op - Aload0)
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Istore0, Istore1, Istore2, Istore3:
			ins.Index = int(op - Istore0)
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Fstore0, Fstore1, Fstore2, Fstore3:
			ins.Index = int(op - Fstore0)
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Astore0, Astore1, Astore2, Astore3:
			ins.Index = int(op - Astore0)
			if err := local(ins, 1); err != nil {
				return nil, err
			}
		case Lload0, Lload1, Lload2, Lload3:
			ins.Index = int(op - Lload0)
			if err := local(ins, 2); err != nil {
				return nil, err
			}
		case Dload0, Dload1, Dload2, Dload3:
			ins.Index = int(op - Dload0)
			if err := local(ins, 2); err != nil {
				return nil, err
			}
		case Lstore0, Lstore1, Lstore2, Lstore3:
			ins.Index = int(op - Lstore0)
			if err := local(ins, 2); err != nil {
				return nil, err
			}
		case Dstore0, Dstore1, Dstore2, Dstore3:
			ins.Index = int(op - Dstore0)
			if err := local(ins, 2); err != nil {
				return nil, err
			}

		case Ifeq, Ifne, Iflt, Ifge, Ifgt, Ifle, IfIcmpeq, IfIcmpne, IfIcmplt, IfIcmpge, IfIcmpgt, IfIcmple,
			IfAcmpeq, IfAcmpne, Ifnull, Ifnonnull, Goto, GotoW, Jsr, JsrW:
			if err := target(ins, ins.Target); err != nil {
				return nil, err
			}
		case Tableswitch, Lookupswitch:
			if err := target(ins, ins.Target); err != nil {
				return nil, err
			}
			for i, to := range ins.Targets {
				if err := target(ins, to); err != nil {
					return nil, err
				}
				if op == Lookupswitch && i > 0 && ins.Keys[i] <= ins.Keys[i-1] {
					return nil, fail(ins.PC, "lookupswitch keys are not sorted")
				}
			}

		case Ldc, LdcW:
			allowed := []ConstantTag{TagInteger, TagFloat, TagString}
			if major >= 49 {
				allowed = append(allowed, TagClass)
			}
			if _, err := tag(ins, allowed...); err != nil {
				return nil, err
			}
		case Ldc2W:
			if _, err := tag(ins, TagLong, TagDouble); err != nil {
				return nil, err
			}
		case Getstatic, Putstatic, Getfield, Putfield:
			if _, err := tag(ins, TagFieldref); err != nil {
				return nil, err
			}
		case Invokevirtual, Invokespecial, Invokestatic, Invokeinterface:
			want := TagMethodref
			if op == Invokeinterface {
				want = TagInterfaceMethodref
			}
			if _, err := tag(ins, want); err != nil {
				return nil, err
			}
			ref, err := cp.MemberRef(uint16(ins.Index), want)
			if err != nil {
				return nil, fail(ins.PC, "%v", err)
			}
			if strings.HasPrefix(ref.Name, "<") && (op != Invokespecial || ref.Name != "<init>") {
				return nil, fail(ins.PC, "%v cannot call %s", op, ref.Name)
			}
			if op == Invokeinterface {
				d, err := ParseMethodDescriptor(ref.Descriptor)
				if err != nil {
					return nil, fail(ins.PC, "%v", err)
				}
				if int(ins.Const) != d.ArgSlots()+1 {
					return nil, fail(ins.PC, "invokeinterface count %d does not match %s", ins.Const, ref.Descriptor)
				}
				if bc[ins.PC+4] != 0 {
					return nil, fail(ins.PC, "invokeinterface fourth operand byte is not zero")
				}
			}
		case New, Anewarray, Checkcast, Instanceof, Multianewarray:
			if _, err := tag(ins, TagClass); err != nil {
				return nil, err
			}
			name, err := cp.ClassName(uint16(ins.Index))
			if err != nil {
				return nil, fail(ins.PC, "%v", err)
			}
			switch op {
			case New:
				if strings.HasPrefix(name, "[") {
					return nil, fail(ins.PC, "new of array class %s", name)
				}
			case Anewarray:
				if FieldType(name).Dims() >= 255 {
					return nil, fail(ins.PC, "anewarray makes an array of more than 255 dimensions")
				}
			case Multianewarray:
				if ins.Const < 1 {
					return nil, fail(ins.PC, "multianewarray with %d dimensions", ins.Const)
				}
				if FieldType(name).Dims() < int(ins.Const) {
					return nil, fail(ins.PC, "multianewarray of %d dimensions of %s", ins.Const, name)
				}
			}
		case Newarray:
			if ins.Const < 4 || ins.Const > 11 {
				return nil, fail(ins.PC, "newarray of type %d", ins.Const)
			}
		}
	}

	for _, h := range code.ExceptionTable {
		s, e, hp := int(h.StartPC), int(h.EndPC), int(h.HandlerPC)
		if s >= e || s >= len(bc) || !start[s] || e > len(bc) || !start[e] && e != len(bc) {
			return nil, fail(s, "exception handler range %d to %d is not valid", s, e)
		}
		if hp >= len(bc) || !start[hp] {
			return nil, fail(hp, "exception handler at %d is not an instruction", hp)
		}
	}
	return insns, nil
}
