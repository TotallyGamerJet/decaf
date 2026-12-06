// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"encoding/binary"
	"fmt"
	"iter"
)

// An Instruction is one decoded bytecode instruction. Which operand fields
// are used depends on Op:
//
//   - Loads, stores and ret: Index is the local variable.
//   - iinc: Index is the local variable and Const the increment.
//   - bipush, sipush: Const is the value.
//   - newarray: Const is the array type code (4 to 11).
//   - ldc, ldc_w, ldc2_w, field and method instructions, new, anewarray,
//     checkcast, instanceof: Index is the constant-pool index.
//   - invokeinterface: also Const is the count operand.
//   - multianewarray: also Const is the number of dimensions.
//   - Branches: Target is the absolute offset of the branch target.
//   - tableswitch, lookupswitch: Target is the default target, and Keys and
//     Targets the match values and their targets. For tableswitch the keys
//     run from the low to the high value.
type Instruction struct {
	PC      int
	Len     int
	Op      Opcode
	Wide    bool // the instruction followed a wide prefix
	Index   int
	Const   int32
	Target  int
	Keys    []int32
	Targets []int
}

// A DecodeError reports bytecode that cannot be decoded.
type DecodeError struct {
	PC  int
	Msg string
}

func (e *DecodeError) Error() string { return fmt.Sprintf("bytecode offset %d: %s", e.PC, e.Msg) }

// DecodeInstruction decodes the instruction at offset pc of code, which is
// from a class file of the given major version. It checks that the opcode is
// defined and that the operands fit in code, but not that they are valid:
// that is the verifier's job.
func DecodeInstruction(code []byte, pc int, major uint16) (Instruction, error) {
	ins := Instruction{PC: pc}
	if pc < 0 || pc >= len(code) {
		return ins, &DecodeError{pc, "offset out of range"}
	}
	op := Opcode(code[pc])
	ins.Op = op
	if !validOpcode(op, major) {
		return ins, &DecodeError{pc, fmt.Sprintf("invalid opcode %#02x", uint8(op))}
	}
	need := func(n int) bool { return pc+n <= len(code) }
	short := &DecodeError{pc, op.String() + " is truncated"}
	s2 := func(off int) int32 { return int32(int16(binary.BigEndian.Uint16(code[pc+off:]))) }
	u2 := func(off int) int { return int(binary.BigEndian.Uint16(code[pc+off:])) }
	s4 := func(off int) int32 { return int32(binary.BigEndian.Uint32(code[pc+off:])) }

	switch opcodeFormats[op] {
	case fmtNone:
		ins.Len = 1
	case fmtLocal, fmtCP1, fmtNewarray:
		ins.Len = 2
		if !need(2) {
			return ins, short
		}
		ins.Index = int(code[pc+1])
		if op == Newarray {
			ins.Index = 0
			ins.Const = int32(code[pc+1])
		}
	case fmtS1:
		ins.Len = 2
		if !need(2) {
			return ins, short
		}
		ins.Const = int32(int8(code[pc+1]))
	case fmtS2:
		ins.Len = 3
		if !need(3) {
			return ins, short
		}
		ins.Const = s2(1)
	case fmtCP2:
		ins.Len = 3
		if !need(3) {
			return ins, short
		}
		ins.Index = u2(1)
	case fmtBranch2:
		ins.Len = 3
		if !need(3) {
			return ins, short
		}
		ins.Target = pc + int(s2(1))
	case fmtBranch4:
		ins.Len = 5
		if !need(5) {
			return ins, short
		}
		ins.Target = pc + int(s4(1))
	case fmtIinc:
		ins.Len = 3
		if !need(3) {
			return ins, short
		}
		ins.Index = int(code[pc+1])
		ins.Const = int32(int8(code[pc+2]))
	case fmtInterface, fmtIndy, fmtMulti:
		ins.Len = 5
		if op == Multianewarray {
			ins.Len = 4
		}
		if !need(ins.Len) {
			return ins, short
		}
		ins.Index = u2(1)
		ins.Const = int32(code[pc+3])
	case fmtTable, fmtLookup:
		// Operands start at the next multiple of four from the start of
		// the code.
		base := (pc + 4) &^ 3
		off := base - pc
		if !need(off+8) || op == Tableswitch && !need(off+12) {
			return ins, short
		}
		ins.Target = pc + int(s4(off))
		if op == Tableswitch {
			low, high := s4(off+4), s4(off+8)
			if low > high {
				return ins, &DecodeError{pc, fmt.Sprintf("tableswitch low %d is above high %d", low, high)}
			}
			n := int64(high) - int64(low) + 1
			if int64(len(code)-pc-off-12) < n*4 {
				return ins, short
			}
			ins.Keys = make([]int32, n)
			ins.Targets = make([]int, n)
			for i := range ins.Keys {
				ins.Keys[i] = low + int32(i)
				ins.Targets[i] = pc + int(s4(off+12+4*i))
			}
			ins.Len = off + 12 + 4*int(n)
		} else {
			n := int64(s4(off + 4))
			if n < 0 {
				return ins, &DecodeError{pc, fmt.Sprintf("lookupswitch has %d pairs", n)}
			}
			if int64(len(code)-pc-off-8) < n*8 {
				return ins, short
			}
			ins.Keys = make([]int32, n)
			ins.Targets = make([]int, n)
			for i := range ins.Keys {
				ins.Keys[i] = s4(off + 8 + 8*i)
				ins.Targets[i] = pc + int(s4(off+12+8*i))
			}
			ins.Len = off + 8 + 8*int(n)
		}
	case fmtWide:
		if !need(2) {
			return ins, short
		}
		ins.Op = Opcode(code[pc+1])
		ins.Wide = true
		switch {
		case ins.Op == Iinc:
			ins.Len = 6
			if !need(6) {
				return ins, short
			}
			ins.Index = u2(2)
			ins.Const = s2(4)
		case opcodeFormats[ins.Op] == fmtLocal:
			ins.Len = 4
			if !need(4) {
				return ins, short
			}
			ins.Index = u2(2)
		default:
			return ins, &DecodeError{pc, fmt.Sprintf("wide cannot modify %v", ins.Op)}
		}
	}
	return ins, nil
}

// Instructions decodes code from start to end. Decoding stops at the first
// error, which is yielded with the instruction it was found at.
func Instructions(code []byte, major uint16) iter.Seq2[Instruction, error] {
	return func(yield func(Instruction, error) bool) {
		for pc := 0; pc < len(code); {
			ins, err := DecodeInstruction(code, pc, major)
			if !yield(ins, err) || err != nil {
				return
			}
			pc += ins.Len
		}
	}
}
