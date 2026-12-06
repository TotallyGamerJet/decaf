// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"slices"
	"strings"
	"testing"
)

// TestDecodeEveryOpcode decodes each of the 256 byte values as an opcode.
// The lengths come from the instruction descriptions of JVMS §6.5.
func TestDecodeEveryOpcode(t *testing.T) {
	lengths := map[string]int{
		"bipush": 2, "sipush": 3, "ldc": 2, "ldc_w": 3, "ldc2_w": 3,
		"iload": 2, "lload": 2, "fload": 2, "dload": 2, "aload": 2,
		"istore": 2, "lstore": 2, "fstore": 2, "dstore": 2, "astore": 2, "ret": 2,
		"iinc": 3, "newarray": 2, "multianewarray": 4, "invokeinterface": 5,
		"goto_w": 5, "jsr_w": 5,
		"getstatic": 3, "putstatic": 3, "getfield": 3, "putfield": 3,
		"invokevirtual": 3, "invokespecial": 3, "invokestatic": 3,
		"new": 3, "anewarray": 3, "checkcast": 3, "instanceof": 3,
	}
	for _, b := range []string{"ifeq", "ifne", "iflt", "ifge", "ifgt", "ifle", "if_icmpeq", "if_icmpne",
		"if_icmplt", "if_icmpge", "if_icmpgt", "if_icmple", "if_acmpeq", "if_acmpne", "goto", "jsr", "ifnull", "ifnonnull"} {
		lengths[b] = 3
	}
	for v := range 256 {
		op := Opcode(v)
		code := []byte{byte(v), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		ins, err := DecodeInstruction(code, 0, 50)
		switch {
		case v > int(JsrW) || op == Invokedynamic:
			if err == nil {
				t.Errorf("%#02x: decoded as %v", v, ins.Op)
			}
			continue
		case op == Wide:
			if err == nil {
				t.Errorf("wide nop decoded")
			}
			continue
		case op == Tableswitch:
			// low = high = 0 needs one more target than code holds.
			if err == nil {
				t.Errorf("tableswitch decoded past the end of the code")
			}
			continue
		case op == Lookupswitch:
			// Padding, default and a pair count of zero.
			if err != nil || ins.Len != 12 {
				t.Errorf("lookupswitch: len %d err %v", ins.Len, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%v: %v", op, err)
			continue
		}
		want := lengths[op.String()]
		if want == 0 {
			want = 1
		}
		if ins.Len != want {
			t.Errorf("%v: length %d, want %d", op, ins.Len, want)
		}
		// Every instruction must fail cleanly when cut short.
		if want > 1 {
			if _, err := DecodeInstruction(code[:want-1], 0, 50); err == nil {
				t.Errorf("%v: truncated instruction decoded", op)
			}
		}
		if op == Invokedynamic {
			continue
		}
		if strings.HasPrefix(op.String(), "opcode(") {
			t.Errorf("%#02x has no name", v)
		}
	}
}

func TestDecodeOperands(t *testing.T) {
	tests := []struct {
		code []byte
		pc   int
		want Instruction
	}{
		{[]byte{byte(Bipush), 0xfe}, 0, Instruction{Len: 2, Op: Bipush, Const: -2}},
		{[]byte{byte(Sipush), 0x80, 0x00}, 0, Instruction{Len: 3, Op: Sipush, Const: -32768}},
		{[]byte{byte(Ldc), 0xff}, 0, Instruction{Len: 2, Op: Ldc, Index: 255}},
		{[]byte{byte(LdcW), 0xff, 0xfe}, 0, Instruction{Len: 3, Op: LdcW, Index: 0xfffe}},
		{[]byte{byte(Iload), 200}, 0, Instruction{Len: 2, Op: Iload, Index: 200}},
		{[]byte{byte(Iinc), 3, 0xff}, 0, Instruction{Len: 3, Op: Iinc, Index: 3, Const: -1}},
		{[]byte{byte(Wide), byte(Iinc), 1, 2, 0xff, 0xfe}, 0, Instruction{Len: 6, Op: Iinc, Wide: true, Index: 258, Const: -2}},
		{[]byte{byte(Wide), byte(Ret), 1, 0}, 0, Instruction{Len: 4, Op: Ret, Wide: true, Index: 256}},
		{[]byte{byte(Wide), byte(Dstore), 0, 9}, 0, Instruction{Len: 4, Op: Dstore, Wide: true, Index: 9}},
		{[]byte{0, 0, byte(Goto), 0xff, 0xfe}, 2, Instruction{PC: 2, Len: 3, Op: Goto, Target: 0}},
		{[]byte{byte(GotoW), 0, 1, 0, 0}, 0, Instruction{Len: 5, Op: GotoW, Target: 65536}},
		{[]byte{byte(Invokeinterface), 0, 7, 3, 0}, 0, Instruction{Len: 5, Op: Invokeinterface, Index: 7, Const: 3}},
		{[]byte{byte(Multianewarray), 0, 7, 3}, 0, Instruction{Len: 4, Op: Multianewarray, Index: 7, Const: 3}},
		{[]byte{byte(Newarray), 10}, 0, Instruction{Len: 2, Op: Newarray, Const: 10}},
	}
	for _, tt := range tests {
		got, err := DecodeInstruction(tt.code, tt.pc, 50)
		tt.want.PC = tt.pc
		if err != nil || !instructionsEqual(got, tt.want) {
			t.Errorf("% x: got %+v %v, want %+v", tt.code, got, err, tt.want)
		}
	}
	for _, bad := range [][]byte{
		{byte(Wide), byte(Iadd)},
		{byte(Wide), byte(Iload), 0},
		{byte(Wide), byte(Iinc), 0, 0, 0},
		{byte(Wide)},
		{0xca}, {0xfe}, {0xff},
	} {
		if ins, err := DecodeInstruction(bad, 0, 50); err == nil {
			t.Errorf("% x decoded as %+v", bad, ins)
		}
	}
}

func instructionsEqual(a, b Instruction) bool {
	return a.PC == b.PC && a.Len == b.Len && a.Op == b.Op && a.Wide == b.Wide && a.Index == b.Index &&
		a.Const == b.Const && a.Target == b.Target && slices.Equal(a.Keys, b.Keys) && slices.Equal(a.Targets, b.Targets)
}

// TestDecodeSwitches checks the padding of the switches at each alignment.
func TestDecodeSwitches(t *testing.T) {
	for pc := range 4 {
		pad := 3 - pc%4
		code := make([]byte, pc)
		code = append(code, byte(Tableswitch))
		code = append(code, make([]byte, pad)...)
		code = append(code, u4(100)...)                // default
		code = append(code, u4(uint32(0xfffffffe))...) // low -2
		code = append(code, u4(0)...)                  // high 0
		code = append(code, u4(10)...)
		code = append(code, u4(20)...)
		code = append(code, u4(uint32(0xfffffff0))...)
		ins, err := DecodeInstruction(code, pc, 50)
		if err != nil {
			t.Fatal(err)
		}
		if ins.Len != 1+pad+24 || ins.Target != pc+100 || !slices.Equal(ins.Keys, []int32{-2, -1, 0}) ||
			!slices.Equal(ins.Targets, []int{pc + 10, pc + 20, pc - 16}) {
			t.Errorf("tableswitch at %d: %+v", pc, ins)
		}
		if _, err := DecodeInstruction(code[:len(code)-1], pc, 50); err == nil {
			t.Errorf("truncated tableswitch at %d decoded", pc)
		}

		code = append(make([]byte, pc), byte(Lookupswitch))
		code = append(code, make([]byte, pad)...)
		code = append(code, u4(7)...) // default
		code = append(code, u4(2)...) // npairs
		code = append(code, u4(uint32(0xffffffff))...)
		code = append(code, u4(30)...)
		code = append(code, u4(5)...)
		code = append(code, u4(40)...)
		ins, err = DecodeInstruction(code, pc, 50)
		if err != nil {
			t.Fatal(err)
		}
		if ins.Len != 1+pad+24 || ins.Target != pc+7 || !slices.Equal(ins.Keys, []int32{-1, 5}) ||
			!slices.Equal(ins.Targets, []int{pc + 30, pc + 40}) {
			t.Errorf("lookupswitch at %d: %+v", pc, ins)
		}
	}
	// A huge range or pair count must fail without allocating for it.
	code := []byte{byte(Tableswitch), 0, 0, 0, 0, 0, 0, 0, 0x80, 0, 0, 0, 0x7f, 0xff, 0xff, 0xff}
	if _, err := DecodeInstruction(code, 0, 50); err == nil {
		t.Error("huge tableswitch decoded")
	}
	code = []byte{byte(Lookupswitch), 0, 0, 0, 0, 0, 0, 0, 0x7f, 0xff, 0xff, 0xff}
	if _, err := DecodeInstruction(code, 0, 50); err == nil {
		t.Error("huge lookupswitch decoded")
	}
	code = []byte{byte(Lookupswitch), 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff}
	if _, err := DecodeInstruction(code, 0, 50); err == nil {
		t.Error("negative lookupswitch decoded")
	}
	// A lookupswitch with no pairs needs only its default and count.
	code = []byte{byte(Lookupswitch), 0, 0, 0, 0, 0, 0, 8, 0, 0, 0, 0}
	if ins, err := DecodeInstruction(code, 0, 50); err != nil || ins.Len != 12 || ins.Target != 8 {
		t.Errorf("empty lookupswitch at the end: %+v %v", ins, err)
	}
	if _, err := DecodeInstruction(code[:11], 0, 50); err == nil {
		t.Error("truncated empty lookupswitch decoded")
	}
	code = []byte{byte(Tableswitch), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0}
	if _, err := DecodeInstruction(code, 0, 50); err == nil {
		t.Error("tableswitch with low > high decoded")
	}
}
