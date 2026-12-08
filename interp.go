// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"encoding/binary"
	"errors"
	"math"
	"strconv"
)

// invoke runs m with the given arguments, one Value per argument with the
// receiver first, and returns its result. It is how Go code, native methods
// and class initialization call Java; calls between Java methods do not go
// through it.
func (t *Thread) invoke(m *Method, args []Value) (Value, error) {
	if !m.IsStatic() && (len(args) == 0 || args[0].r == nil) {
		return Value{}, t.newThrowable("java/lang/NullPointerException", "")
	}
	if len(args) != m.argCount {
		return Value{}, linkErrorf("java/lang/IllegalArgumentException", "%s takes %d arguments, not %d", m, m.argCount, len(args))
	}
	if m.flags.Has(AccAbstract) {
		return Value{}, linkErrorf("java/lang/AbstractMethodError", "%s", m)
	}
	if m.code == nil {
		return t.callNative(m, args)
	}
	if err := m.class.link(t); err != nil {
		return Value{}, err
	}
	f, err := t.pushFrame(m)
	if err != nil {
		return Value{}, err
	}
	// Spread the arguments into local slots: long and double take two.
	i := 0
	for j, a := range args {
		f.locals[i] = a
		i++
		if j >= len(args)-len(m.params) && m.params[j-(len(args)-len(m.params))].Slots() == 2 {
			i++
		}
	}
	if m.flags.Has(AccSynchronized) {
		lock, err := t.syncObject(m, args)
		if err != nil {
			t.popFrame()
			return Value{}, err
		}
		if err := t.monitorEnter(lock); err != nil {
			t.popFrame()
			return Value{}, err
		}
		f.lockObj = lock
	}
	t.goDepth++
	defer func() { t.goDepth-- }()
	return t.run(len(t.frames) - 1)
}

// syncObject returns the object a synchronized method locks: the receiver,
// or the Class object of the class for a static method.
func (t *Thread) syncObject(m *Method, args []Value) (*Object, error) {
	if m.IsStatic() {
		return t.vm.mirror(t, m.class)
	}
	return args[0].r, nil
}

// callNative calls a native method with compact arguments.
func (t *Thread) callNative(m *Method, args []Value) (Value, error) {
	fn := m.native.Load()
	if fn == nil {
		nf := t.vm.lookupNative(m)
		if nf == nil {
			return Value{}, linkErrorf("java/lang/UnsatisfiedLinkError", "%s.%s%s", m.class.JavaName(), m.name, m.desc)
		}
		m.native.Store(&nf)
		fn = &nf
	}
	f, err := t.pushFrame(m)
	if err != nil {
		return Value{}, err
	}
	if m.flags.Has(AccSynchronized) {
		lock, err := t.syncObject(m, args)
		if err == nil {
			err = t.monitorEnter(lock)
		}
		if err != nil {
			t.popFrame()
			return Value{}, err
		}
		f.lockObj = lock
	}
	v, err := (*fn)(t, args)
	if f.lockObj != nil {
		if err2 := t.monitorExit(f.lockObj); err2 != nil && err == nil {
			err = err2
		}
	}
	t.popFrame()
	if err != nil {
		var le *linkError
		if errors.As(err, &le) {
			err = t.vm.toJava(t, le)
		}
		return Value{}, err
	}
	return v, nil
}

// invokeLen returns the length of the invoke instruction at the start of
// code, to find where a call returns to.
func invokeLen(op byte) int {
	if Opcode(op) == Invokeinterface {
		return 5
	}
	return 3
}

func u16(code []byte, pc int) int { return int(binary.BigEndian.Uint16(code[pc:])) }
func s16(code []byte, pc int) int { return int(int16(binary.BigEndian.Uint16(code[pc:]))) }
func s32(code []byte, pc int) int32 {
	return int32(binary.BigEndian.Uint32(code[pc:]))
}

// run executes frames until the frame at index base returns or throws.
// Java-to-Java calls push frames and continue in this loop.
func (t *Thread) run(base int) (ret Value, err error) {
	vm := t.vm
	f := t.frames[len(t.frames)-1]
	code, pc, locals, stack, sp := f.code, f.pc, f.locals, f.stack, f.sp

	var (
		obj   *Object
		ex    *Exception
		m     *Method
		class *Class
		fld   *Field
		i, n  int
		a, b  int32
		la    int64
		v     Value
	)

	for {
		t.budget--
		if t.budget < 0 {
			f.pc, f.sp = pc, sp
			if err = t.safepoint(); err != nil {
				goto exception
			}
		}
		switch Opcode(code[pc]) {
		case Nop:
			pc++
		case AconstNull:
			stack[sp] = Value{}
			sp++
			pc++
		case IconstM1, Iconst0, Iconst1, Iconst2, Iconst3, Iconst4, Iconst5:
			stack[sp] = Value{n: int64(code[pc]) - int64(Iconst0)}
			sp++
			pc++
		case Lconst0, Lconst1:
			stack[sp] = Value{n: int64(code[pc] - byte(Lconst0))}
			stack[sp+1] = Value{}
			sp += 2
			pc++
		case Fconst0, Fconst1, Fconst2:
			stack[sp] = Value{n: int64(math.Float32bits(float32(code[pc] - byte(Fconst0))))}
			sp++
			pc++
		case Dconst0, Dconst1:
			stack[sp] = Value{n: int64(math.Float64bits(float64(code[pc] - byte(Dconst0))))}
			stack[sp+1] = Value{}
			sp += 2
			pc++
		case Bipush:
			stack[sp] = Value{n: int64(int8(code[pc+1]))}
			sp++
			pc += 2
		case Sipush:
			stack[sp] = Value{n: int64(s16(code, pc+1))}
			sp++
			pc += 3
		case Ldc, LdcW, Ldc2W:
			op := Opcode(code[pc])
			if op == Ldc {
				i = int(code[pc+1])
			} else {
				i = u16(code, pc+1)
			}
			f.pc, f.sp = pc, sp
			if v, err = t.ldc(f.class, i); err != nil {
				goto exception
			}
			stack[sp] = v
			sp++
			switch op {
			case Ldc:
				pc += 2
			case LdcW:
				pc += 3
			default:
				stack[sp] = Value{}
				sp++
				pc += 3
			}

		// Loads. Two-slot values are copied with their second slot.
		case Iload, Fload, Aload:
			stack[sp] = locals[code[pc+1]]
			sp++
			pc += 2
		case Lload, Dload:
			stack[sp] = locals[code[pc+1]]
			stack[sp+1] = Value{}
			sp += 2
			pc += 2
		case Iload0, Iload1, Iload2, Iload3:
			stack[sp] = locals[code[pc]-byte(Iload0)]
			sp++
			pc++
		case Fload0, Fload1, Fload2, Fload3:
			stack[sp] = locals[code[pc]-byte(Fload0)]
			sp++
			pc++
		case Aload0, Aload1, Aload2, Aload3:
			stack[sp] = locals[code[pc]-byte(Aload0)]
			sp++
			pc++
		case Lload0, Lload1, Lload2, Lload3:
			stack[sp] = locals[code[pc]-byte(Lload0)]
			stack[sp+1] = Value{}
			sp += 2
			pc++
		case Dload0, Dload1, Dload2, Dload3:
			stack[sp] = locals[code[pc]-byte(Dload0)]
			stack[sp+1] = Value{}
			sp += 2
			pc++

		// Stores.
		case Istore, Fstore, Astore:
			sp--
			locals[code[pc+1]] = stack[sp]
			pc += 2
		case Lstore, Dstore:
			sp -= 2
			i = int(code[pc+1])
			locals[i] = stack[sp]
			locals[i+1] = Value{}
			pc += 2
		case Istore0, Istore1, Istore2, Istore3:
			sp--
			locals[code[pc]-byte(Istore0)] = stack[sp]
			pc++
		case Fstore0, Fstore1, Fstore2, Fstore3:
			sp--
			locals[code[pc]-byte(Fstore0)] = stack[sp]
			pc++
		case Astore0, Astore1, Astore2, Astore3:
			sp--
			locals[code[pc]-byte(Astore0)] = stack[sp]
			pc++
		case Lstore0, Lstore1, Lstore2, Lstore3:
			sp -= 2
			i = int(code[pc] - byte(Lstore0))
			locals[i] = stack[sp]
			locals[i+1] = Value{}
			pc++
		case Dstore0, Dstore1, Dstore2, Dstore3:
			sp -= 2
			i = int(code[pc] - byte(Dstore0))
			locals[i] = stack[sp]
			locals[i+1] = Value{}
			pc++

		// Array loads and stores. The verifier checks that each array
		// has the element type of its instruction; badArray is for the
		// unverified case where it does not.
		case Iaload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int32); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: int64(arr[i])}
			}
			pc++
		case Laload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int64); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: arr[i]}
				stack[sp] = Value{}
				sp++
			}
			pc++
		case Faload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]float32); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: int64(math.Float32bits(arr[i]))}
			}
			pc++
		case Daload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]float64); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: int64(math.Float64bits(arr[i]))}
				stack[sp] = Value{}
				sp++
			}
			pc++
		case Aaload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]*Object); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{r: arr[i]}
			}
			pc++
		case Baload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int8); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: int64(arr[i])}
			}
			pc++
		case Caload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]uint16); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: int64(arr[i])}
			}
			pc++
		case Saload:
			sp--
			i = int(int32(stack[sp].n))
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int16); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				stack[sp-1] = Value{n: int64(arr[i])}
			}
			pc++
		case Iastore:
			sp -= 3
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int32); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = int32(stack[sp+2].n)
			}
			pc++
		case Fastore:
			sp -= 3
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]float32); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = math.Float32frombits(uint32(stack[sp+2].n))
			}
			pc++
		case Bastore:
			sp -= 3
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int8); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = int8(stack[sp+2].n)
			}
			pc++
		case Castore:
			sp -= 3
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]uint16); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = uint16(stack[sp+2].n)
			}
			pc++
		case Sastore:
			sp -= 3
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int16); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = int16(stack[sp+2].n)
			}
			pc++
		case Lastore:
			sp -= 4
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]int64); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = stack[sp+2].n
			}
			pc++
		case Dastore:
			sp -= 4
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]float64); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				arr[i] = math.Float64frombits(uint64(stack[sp+2].n))
			}
			pc++
		case Aastore:
			sp -= 3
			obj = stack[sp].r
			i = int(int32(stack[sp+1].n))
			v = stack[sp+2]
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if arr, ok := obj.data.([]*Object); !ok {
				f.pc = pc
				err = badArray(obj)
				goto exception
			} else if uint(i) >= uint(len(arr)) {
				f.pc = pc
				err = t.indexError(i)
				goto exception
			} else {
				if v.r != nil && v.r.class != obj.class.elem && !v.r.class.assignableTo(obj.class.elem) {
					f.pc = pc
					err = t.newThrowable("java/lang/ArrayStoreException", v.r.class.JavaName())
					goto exception
				}
				arr[i] = v.r
			}
			pc++

		// Stack manipulation, slot by slot (JVMS §2.11.1 categories).
		case Pop:
			sp--
			pc++
		case Pop2:
			sp -= 2
			pc++
		case Dup:
			stack[sp] = stack[sp-1]
			sp++
			pc++
		case DupX1:
			stack[sp] = stack[sp-1]
			stack[sp-1] = stack[sp-2]
			stack[sp-2] = stack[sp]
			sp++
			pc++
		case DupX2:
			stack[sp] = stack[sp-1]
			stack[sp-1] = stack[sp-2]
			stack[sp-2] = stack[sp-3]
			stack[sp-3] = stack[sp]
			sp++
			pc++
		case Dup2:
			stack[sp] = stack[sp-2]
			stack[sp+1] = stack[sp-1]
			sp += 2
			pc++
		case Dup2X1:
			stack[sp+1] = stack[sp-1]
			stack[sp] = stack[sp-2]
			stack[sp-1] = stack[sp-3]
			stack[sp-2] = stack[sp+1]
			stack[sp-3] = stack[sp]
			sp += 2
			pc++
		case Dup2X2:
			stack[sp+1] = stack[sp-1]
			stack[sp] = stack[sp-2]
			stack[sp-1] = stack[sp-3]
			stack[sp-2] = stack[sp-4]
			stack[sp-3] = stack[sp+1]
			stack[sp-4] = stack[sp]
			sp += 2
			pc++
		case Swap:
			stack[sp-1], stack[sp-2] = stack[sp-2], stack[sp-1]
			pc++

		// int arithmetic.
		case Iadd:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) + int32(stack[sp].n))}
			pc++
		case Isub:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) - int32(stack[sp].n))}
			pc++
		case Imul:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) * int32(stack[sp].n))}
			pc++
		case Idiv, Irem:
			sp--
			a, b = int32(stack[sp-1].n), int32(stack[sp].n)
			if b == 0 {
				f.pc = pc
				err = t.newThrowable("java/lang/ArithmeticException", "/ by zero")
				goto exception
			}
			if Opcode(code[pc]) == Idiv {
				stack[sp-1] = Value{n: int64(a / b)}
			} else {
				stack[sp-1] = Value{n: int64(a % b)}
			}
			pc++
		case Ineg:
			stack[sp-1] = Value{n: int64(-int32(stack[sp-1].n))}
			pc++
		case Ishl:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) << (stack[sp].n & 31))}
			pc++
		case Ishr:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) >> (stack[sp].n & 31))}
			pc++
		case Iushr:
			sp--
			stack[sp-1] = Value{n: int64(int32(uint32(stack[sp-1].n) >> (stack[sp].n & 31)))}
			pc++
		case Iand:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) & int32(stack[sp].n))}
			pc++
		case Ior:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) | int32(stack[sp].n))}
			pc++
		case Ixor:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n) ^ int32(stack[sp].n))}
			pc++
		case Iinc:
			i = int(code[pc+1])
			locals[i] = Value{n: int64(int32(locals[i].n) + int32(int8(code[pc+2])))}
			pc += 3

		// long arithmetic. A long is in the lower of its two slots.
		case Ladd:
			sp -= 2
			stack[sp-2].n += stack[sp].n
			pc++
		case Lsub:
			sp -= 2
			stack[sp-2].n -= stack[sp].n
			pc++
		case Lmul:
			sp -= 2
			stack[sp-2].n *= stack[sp].n
			pc++
		case Ldiv, Lrem:
			sp -= 2
			if stack[sp].n == 0 {
				f.pc = pc
				err = t.newThrowable("java/lang/ArithmeticException", "/ by zero")
				goto exception
			}
			if Opcode(code[pc]) == Ldiv {
				stack[sp-2].n /= stack[sp].n
			} else {
				stack[sp-2].n %= stack[sp].n
			}
			pc++
		case Lneg:
			stack[sp-2].n = -stack[sp-2].n
			pc++
		case Lshl:
			sp--
			stack[sp-2].n <<= stack[sp].n & 63
			pc++
		case Lshr:
			sp--
			stack[sp-2].n >>= stack[sp].n & 63
			pc++
		case Lushr:
			sp--
			stack[sp-2].n = int64(uint64(stack[sp-2].n) >> (stack[sp].n & 63))
			pc++
		case Land:
			sp -= 2
			stack[sp-2].n &= stack[sp].n
			pc++
		case Lor:
			sp -= 2
			stack[sp-2].n |= stack[sp].n
			pc++
		case Lxor:
			sp -= 2
			stack[sp-2].n ^= stack[sp].n
			pc++

		// float arithmetic, rounded to float after each operation.
		case Fadd, Fsub, Fmul, Fdiv, Frem:
			sp--
			fa, fb := math.Float32frombits(uint32(stack[sp-1].n)), math.Float32frombits(uint32(stack[sp].n))
			var r float32
			switch Opcode(code[pc]) {
			case Fadd:
				r = float32(fa + fb)
			case Fsub:
				r = float32(fa - fb)
			case Fmul:
				r = float32(fa * fb)
			case Fdiv:
				r = float32(fa / fb)
			default:
				r = frem(fa, fb)
			}
			stack[sp-1] = Value{n: int64(math.Float32bits(r))}
			pc++
		case Fneg:
			stack[sp-1] = Value{n: int64(uint32(stack[sp-1].n) ^ 0x80000000)}
			pc++
		case Dadd, Dsub, Dmul, Ddiv, Drem:
			sp -= 2
			da, db := math.Float64frombits(uint64(stack[sp-2].n)), math.Float64frombits(uint64(stack[sp].n))
			var r float64
			switch Opcode(code[pc]) {
			case Dadd:
				r = float64(da + db)
			case Dsub:
				r = float64(da - db)
			case Dmul:
				r = float64(da * db)
			case Ddiv:
				r = float64(da / db)
			default:
				r = drem(da, db)
			}
			stack[sp-2] = Value{n: int64(math.Float64bits(r))}
			pc++
		case Dneg:
			stack[sp-2] = Value{n: stack[sp-2].n ^ math.MinInt64}
			pc++

		// Conversions.
		case I2l:
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n))}
			stack[sp] = Value{}
			sp++
			pc++
		case I2f:
			stack[sp-1] = Value{n: int64(math.Float32bits(float32(int32(stack[sp-1].n))))}
			pc++
		case I2d:
			stack[sp-1] = Value{n: int64(math.Float64bits(float64(int32(stack[sp-1].n))))}
			stack[sp] = Value{}
			sp++
			pc++
		case L2i:
			sp--
			stack[sp-1] = Value{n: int64(int32(stack[sp-1].n))}
			pc++
		case L2f:
			sp--
			stack[sp-1] = Value{n: int64(math.Float32bits(float32(stack[sp-1].n)))}
			pc++
		case L2d:
			stack[sp-2] = Value{n: int64(math.Float64bits(float64(stack[sp-2].n)))}
			pc++
		case F2i:
			stack[sp-1] = Value{n: int64(f2i(float64(math.Float32frombits(uint32(stack[sp-1].n)))))}
			pc++
		case F2l:
			stack[sp-1] = Value{n: f2l(float64(math.Float32frombits(uint32(stack[sp-1].n))))}
			stack[sp] = Value{}
			sp++
			pc++
		case F2d:
			stack[sp-1] = Value{n: int64(math.Float64bits(float64(math.Float32frombits(uint32(stack[sp-1].n)))))}
			stack[sp] = Value{}
			sp++
			pc++
		case D2i:
			sp--
			stack[sp-1] = Value{n: int64(f2i(math.Float64frombits(uint64(stack[sp-1].n))))}
			pc++
		case D2l:
			stack[sp-2] = Value{n: f2l(math.Float64frombits(uint64(stack[sp-2].n)))}
			pc++
		case D2f:
			sp--
			stack[sp-1] = Value{n: int64(math.Float32bits(d2f(math.Float64frombits(uint64(stack[sp-1].n)))))}
			pc++
		case I2b:
			stack[sp-1] = Value{n: int64(int8(stack[sp-1].n))}
			pc++
		case I2c:
			stack[sp-1] = Value{n: int64(uint16(stack[sp-1].n))}
			pc++
		case I2s:
			stack[sp-1] = Value{n: int64(int16(stack[sp-1].n))}
			pc++

		// Comparisons.
		case Lcmp:
			sp -= 3
			la = stack[sp-1].n
			switch lb := stack[sp+1].n; {
			case la > lb:
				stack[sp-1] = Value{n: 1}
			case la == lb:
				stack[sp-1] = Value{n: 0}
			default:
				stack[sp-1] = Value{n: -1}
			}
			pc++
		case Fcmpl, Fcmpg:
			sp--
			stack[sp-1] = Value{n: int64(fcmp(
				float64(math.Float32frombits(uint32(stack[sp-1].n))),
				float64(math.Float32frombits(uint32(stack[sp].n))),
				int32(code[pc]-byte(Fcmpl))*2-1))}
			pc++
		case Dcmpl, Dcmpg:
			sp -= 3
			stack[sp-1] = Value{n: int64(fcmp(
				math.Float64frombits(uint64(stack[sp-1].n)),
				math.Float64frombits(uint64(stack[sp+1].n)),
				int32(code[pc]-byte(Dcmpl))*2-1))}
			pc++

		// Branches. A backward branch is where a loop goes round, so
		// the budget check there bounds every loop.
		case Ifeq, Ifne, Iflt, Ifge, Ifgt, Ifle:
			sp--
			a = int32(stack[sp].n)
			var take bool
			switch Opcode(code[pc]) {
			case Ifeq:
				take = a == 0
			case Ifne:
				take = a != 0
			case Iflt:
				take = a < 0
			case Ifge:
				take = a >= 0
			case Ifgt:
				take = a > 0
			default:
				take = a <= 0
			}
			if take {
				pc += s16(code, pc+1)
			} else {
				pc += 3
			}
		case IfIcmpeq, IfIcmpne, IfIcmplt, IfIcmpge, IfIcmpgt, IfIcmple:
			sp -= 2
			a, b = int32(stack[sp].n), int32(stack[sp+1].n)
			var take bool
			switch Opcode(code[pc]) {
			case IfIcmpeq:
				take = a == b
			case IfIcmpne:
				take = a != b
			case IfIcmplt:
				take = a < b
			case IfIcmpge:
				take = a >= b
			case IfIcmpgt:
				take = a > b
			default:
				take = a <= b
			}
			if take {
				pc += s16(code, pc+1)
			} else {
				pc += 3
			}
		case IfAcmpeq, IfAcmpne:
			sp -= 2
			if (stack[sp].r == stack[sp+1].r) == (Opcode(code[pc]) == IfAcmpeq) {
				pc += s16(code, pc+1)
			} else {
				pc += 3
			}
		case Ifnull, Ifnonnull:
			sp--
			if (stack[sp].r == nil) == (Opcode(code[pc]) == Ifnull) {
				pc += s16(code, pc+1)
			} else {
				pc += 3
			}
		case Goto:
			pc += s16(code, pc+1)
		case GotoW:
			pc += int(s32(code, pc+1))
		case Jsr:
			stack[sp] = Value{n: int64(pc + 3)}
			sp++
			pc += s16(code, pc+1)
		case JsrW:
			stack[sp] = Value{n: int64(pc + 5)}
			sp++
			pc += int(s32(code, pc+1))
		case Ret:
			pc = int(locals[code[pc+1]].n)
		case Tableswitch:
			sp--
			a = int32(stack[sp].n)
			i = (pc + 4) &^ 3
			lo, hi := s32(code, i+4), s32(code, i+8)
			if a >= lo && a <= hi {
				pc += int(s32(code, i+12+4*int(a-lo)))
			} else {
				pc += int(s32(code, i))
			}
		case Lookupswitch:
			sp--
			a = int32(stack[sp].n)
			i = (pc + 4) &^ 3
			n = int(s32(code, i+4))
			// The keys are sorted (the verifier checks), so search.
			lo, hi := 0, n
			for lo < hi {
				mid := int(uint(lo+hi) >> 1)
				if s32(code, i+8+8*mid) < a {
					lo = mid + 1
				} else {
					hi = mid
				}
			}
			if lo < n && s32(code, i+8+8*lo) == a {
				pc += int(s32(code, i+12+8*lo))
			} else {
				pc += int(s32(code, i))
			}

		// Returns.
		case Ireturn, Freturn, Areturn, Lreturn, Dreturn, Return:
			if code[pc] != byte(Return) {
				if code[pc] == byte(Lreturn) || code[pc] == byte(Dreturn) {
					v = stack[sp-2]
				} else {
					v = stack[sp-1]
				}
			} else {
				v = Value{}
			}
			f.pc, f.sp = pc, sp
			if len(f.locks) > 0 {
				// Structured locking (JVMS §2.11.10): a method may not
				// return holding a monitor it entered.
				for _, l := range f.locks {
					t.monitorExit(l) //nolint:errcheck // releasing what is held
				}
				f.locks = f.locks[:0]
				f.pc = pc
				err = t.newThrowable("java/lang/IllegalMonitorStateException", "")
				goto exception
			}
			if f.lockObj != nil {
				if err = t.monitorExit(f.lockObj); err != nil {
					goto exception
				}
				f.lockObj = nil
			}
			n = f.m.retSlots
			t.popFrame()
			if len(t.frames) == base {
				return v, nil
			}
			f = t.frames[len(t.frames)-1]
			code, locals, stack, sp = f.code, f.locals, f.stack, f.sp
			pc = f.pc + invokeLen(code[f.pc])
			if n > 0 {
				stack[sp] = v
				if n == 2 {
					stack[sp+1] = Value{}
				}
				sp += n
			}

		// Fields.
		case Getstatic, Putstatic, Getfield, Putfield:
			f.pc, f.sp = pc, sp
			if fld, err = t.resolveFieldFor(f.class, u16(code, pc+1), Opcode(code[pc])); err != nil {
				goto exception
			}
			n = fld.slots
			switch Opcode(code[pc]) {
			case Getstatic:
				stack[sp] = fld.class.getStatic(fld)
				if n == 2 {
					stack[sp+1] = Value{}
				}
				sp += n
			case Putstatic:
				sp -= n
				fld.class.putStatic(fld, stack[sp])
			case Getfield:
				obj = stack[sp-1].r
				if obj == nil {
					f.pc = pc
					err = t.newThrowable("java/lang/NullPointerException", "")
					goto exception
				}
				stack[sp-1] = obj.getField(fld)
				if n == 2 {
					stack[sp] = Value{}
				}
				sp += n - 1
			default:
				sp -= n + 1
				obj = stack[sp].r
				if obj == nil {
					f.pc = pc
					err = t.newThrowable("java/lang/NullPointerException", "")
					goto exception
				}
				obj.putField(fld, stack[sp+1])
			}
			pc += 3

		// Invocation.
		case Invokevirtual, Invokespecial, Invokestatic, Invokeinterface:
			f.pc, f.sp = pc, sp
			if m, err = t.resolveInvoke(f.class, Opcode(code[pc]), u16(code, pc+1)); err != nil {
				goto exception
			}
			n = m.argSlots
			if !m.IsStatic() {
				obj = stack[sp-n].r
				if obj == nil {
					f.pc = pc
					err = t.newThrowable("java/lang/NullPointerException", "")
					goto exception
				}
				op := Opcode(code[pc])
				r := f.class.cached(u16(code, pc+1))
				if cs := r.site.Load(); cs != nil && cs.recv == obj.class && cs.op == op {
					m = cs.sel
				} else {
					if m, err = t.dispatch(f.class, op, obj.class, m); err != nil {
						goto exception
					}
					if cs == nil {
						r.site.CompareAndSwap(nil, &callSite{op: op, recv: obj.class, sel: m})
					}
				}
			}
			sp -= n
			f.sp = sp
			if m.code == nil {
				// A native method: call it with compact arguments.
				args := make([]Value, 0, m.argCount)
				i = sp
				if !m.IsStatic() {
					args = append(args, stack[i])
					i++
				}
				for _, p := range m.params {
					args = append(args, stack[i])
					i += p.Slots()
				}
				if v, err = t.callNative(m, args); err != nil {
					goto exception
				}
				if n = m.retSlots; n > 0 {
					stack[sp] = v
					if n == 2 {
						stack[sp+1] = Value{}
					}
					sp += n
				}
				pc += invokeLen(code[pc])
				continue
			}
			if err = m.class.link(t); err != nil {
				goto exception
			}
			if m.empty {
				// Such as Object.<init>, which every constructor calls:
				// there is nothing to run, so no frame is made.
				clear(stack[sp : sp+n])
				pc += invokeLen(code[pc])
				continue
			}
			{
				callee, perr := t.pushFrame(m)
				if perr != nil {
					err = perr
					goto exception
				}
				copy(callee.locals, stack[sp:sp+n])
				clear(stack[sp : sp+n])
				if m.flags.Has(AccSynchronized) {
					lock := obj
					if m.IsStatic() {
						if lock, err = vm.mirror(t, m.class); err != nil {
							t.popFrame()
							goto exception
						}
					}
					if err = t.monitorEnter(lock); err != nil {
						t.popFrame()
						goto exception
					}
					callee.lockObj = lock
				}
				f = callee
				code, pc, locals, stack, sp = f.code, 0, f.locals, f.stack, 0
			}

		// Objects.
		case New:
			f.pc, f.sp = pc, sp
			if class, err = f.class.resolveClass(t, u16(code, pc+1)); err != nil {
				goto exception
			}
			if class.flags&(AccInterface|AccAbstract) != 0 {
				err = linkErrorf("java/lang/InstantiationError", "%s", class.JavaName())
				goto exception
			}
			if err = class.initialize(t); err != nil {
				goto exception
			}
			if obj, err = t.newObject(class); err != nil {
				goto exception
			}
			stack[sp] = Value{r: obj}
			sp++
			pc += 3
		case Newarray:
			f.pc, f.sp = pc, sp
			class = vm.primitive("ZCFDBSIJ"[code[pc+1]-4]).arrayOf()
			if obj, err = t.newArray(class, int(int32(stack[sp-1].n))); err != nil {
				goto exception
			}
			stack[sp-1] = Value{r: obj}
			pc += 2
		case Anewarray:
			f.pc, f.sp = pc, sp
			if class, err = f.class.resolveClass(t, u16(code, pc+1)); err != nil {
				goto exception
			}
			if obj, err = t.newArray(class.arrayOf(), int(int32(stack[sp-1].n))); err != nil {
				goto exception
			}
			stack[sp-1] = Value{r: obj}
			pc += 3
		case Multianewarray:
			f.pc, f.sp = pc, sp
			if class, err = f.class.resolveClass(t, u16(code, pc+1)); err != nil {
				goto exception
			}
			n = int(code[pc+3])
			dims := make([]int, n)
			for i := range dims {
				dims[i] = int(int32(stack[sp-n+i].n))
			}
			if obj, err = t.newMultiArray(class, dims); err != nil {
				goto exception
			}
			sp -= n
			stack[sp] = Value{r: obj}
			sp++
			pc += 4
		case Arraylength:
			obj = stack[sp-1].r
			if obj == nil {
				f.pc, f.sp = pc, sp
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			stack[sp-1] = Value{n: int64(obj.Len())}
			pc++
		case Athrow:
			obj = stack[sp-1].r
			f.pc, f.sp = pc, sp
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
			} else {
				err = &Exception{Object: obj}
			}
			goto exception
		case Checkcast, Instanceof:
			obj = stack[sp-1].r
			if obj == nil {
				if Opcode(code[pc]) == Instanceof {
					stack[sp-1] = Value{}
				}
				pc += 3
				continue
			}
			f.pc, f.sp = pc, sp
			if class, err = f.class.resolveClass(t, u16(code, pc+1)); err != nil {
				goto exception
			}
			ok := obj.class.assignableTo(class)
			if Opcode(code[pc]) == Instanceof {
				stack[sp-1] = Bool(ok)
			} else if !ok {
				f.pc = pc
				err = t.newThrowable("java/lang/ClassCastException", obj.class.JavaName()+" cannot be cast to "+class.JavaName())
				goto exception
			}
			pc += 3
		case Monitorenter:
			f.pc, f.sp = pc, sp
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			if err = t.monitorEnter(obj); err != nil {
				goto exception
			}
			f.locks = append(f.locks, obj)
			sp--
			pc++
		case Monitorexit:
			f.pc, f.sp = pc, sp
			obj = stack[sp-1].r
			if obj == nil {
				f.pc = pc
				err = t.newThrowable("java/lang/NullPointerException", "")
				goto exception
			}
			// Structured locking: the frame must have entered it.
			i = -1
			for j := len(f.locks) - 1; j >= 0; j-- {
				if f.locks[j] == obj {
					i = j
					break
				}
			}
			if i < 0 {
				f.pc = pc
				err = t.newThrowable("java/lang/IllegalMonitorStateException", "")
				goto exception
			}
			if err = t.monitorExit(obj); err != nil {
				goto exception
			}
			f.locks = append(f.locks[:i], f.locks[i+1:]...)
			sp--
			pc++
		case Wide:
			i = u16(code, pc+2)
			switch Opcode(code[pc+1]) {
			case Iload, Fload, Aload:
				stack[sp] = locals[i]
				sp++
			case Lload, Dload:
				stack[sp] = locals[i]
				stack[sp+1] = Value{}
				sp += 2
			case Istore, Fstore, Astore:
				sp--
				locals[i] = stack[sp]
			case Lstore, Dstore:
				sp -= 2
				locals[i] = stack[sp]
				locals[i+1] = Value{}
			case Ret:
				pc = int(locals[i].n)
				continue
			case Iinc:
				locals[i] = Value{n: int64(int32(locals[i].n) + int32(s16(code, pc+4)))}
				pc += 6
				continue
			}
			pc += 4
		default:
			f.pc, f.sp = pc, sp
			err = linkErrorf("java/lang/VerifyError", "illegal opcode %d at %d in %s", code[pc], pc, f.m)
			goto exception
		}
		continue

	exception:
		f.pc, f.sp = pc, sp
		// Something went wrong at f.pc. Java exceptions look for a
		// handler in each frame, unwinding until one is found or the
		// frame at base is gone; other errors unwind without handlers.
		if le, ok := err.(*linkError); ok {
			err = vm.toJava(t, le)
		}
		ex, _ = err.(*Exception)
		retries := 0 // catch-type failures in this frame
		for {
			f = t.frames[len(t.frames)-1]
			// Each restart below moves to a handler whose catch type
			// failed; more restarts than handlers means a handler covers
			// its own start, and the search would never end.
			if ex != nil && !f.native && retries <= len(f.m.code.ExceptionTable) {
				h, herr := t.findHandler(f, ex.Object)
				if herr != nil {
					retries++
					// Resolving a catch type failed: that error
					// replaces the exception and is looked up as if
					// thrown at the start of the handler, as in
					// HotSpot, so the same handler is not tried again.
					if le, ok := herr.(*linkError); ok {
						herr = vm.toJava(t, le)
					}
					err = herr
					ex, _ = herr.(*Exception)
					f.pc = h
					continue
				}
				if h >= 0 {
					code, pc, locals, stack = f.code, h, f.locals, f.stack
					stack[0] = Value{r: ex.Object}
					sp = 1
					break
				}
			}
			t.unwindFrame(f)
			t.popFrame()
			retries = 0
			if len(t.frames) == base {
				return Value{}, err
			}
		}
	}
}

// unwindFrame releases the monitors a frame holds when it completes
// abruptly.
func (t *Thread) unwindFrame(f *frame) {
	for i := len(f.locks) - 1; i >= 0; i-- {
		t.monitorExit(f.locks[i]) //nolint:errcheck // the frame held it
	}
	f.locks = f.locks[:0]
	if f.lockObj != nil {
		t.monitorExit(f.lockObj) //nolint:errcheck // the frame held it
		f.lockObj = nil
	}
}

// findHandler returns where the frame handles an exception thrown at f.pc,
// or -1 (JVMS §3.10, §6 athrow). Catch types are resolved, with access
// checks, when an exception reaches their handler. If that fails, it
// returns the error and the pc of the handler whose type failed.
func (t *Thread) findHandler(f *frame, ex *Object) (int, error) {
	m := f.m
	for _, h := range m.code.ExceptionTable {
		if f.pc < int(h.StartPC) || f.pc >= int(h.EndPC) {
			continue
		}
		if h.CatchTypeIndex == 0 {
			return int(h.HandlerPC), nil
		}
		catch, err := m.class.resolveClass(t, int(h.CatchTypeIndex))
		if err != nil {
			return int(h.HandlerPC), err
		}
		if ex.class.assignableTo(catch) {
			return int(h.HandlerPC), nil
		}
	}
	return -1, nil
}

// ldc pushes a constant: int, float, String, or (from version 49) Class;
// or, for ldc2_w, a long or double.
func (t *Thread) ldc(c *Class, idx int) (Value, error) {
	k := c.file.ConstantPool[idx]
	switch k.Tag {
	case TagInteger, TagFloat:
		return Value{n: int64(int32(uint32(k.Bits)))}, nil
	case TagLong, TagDouble:
		return Value{n: int64(k.Bits)}, nil
	case TagString:
		o, err := c.resolveString(t, idx)
		return Value{r: o}, err
	case TagClass:
		d, err := c.resolveClass(t, idx)
		if err != nil {
			return Value{}, err
		}
		o, err := t.vm.mirror(t, d)
		return Value{r: o}, err
	}
	return Value{}, linkErrorf("java/lang/VerifyError", "bad ldc constant %d", idx)
}

// resolveFieldFor resolves a field for a field instruction and checks that
// the instruction can use it (JVMS §6 getfield, putfield, getstatic,
// putstatic), initializing the class for static fields.
func (t *Thread) resolveFieldFor(c *Class, idx int, op Opcode) (*Field, error) {
	static := op == Getstatic || op == Putstatic
	if r := c.cached(idx); r != nil && r.checked.Load()&opcodeBit(op) != 0 {
		if static {
			if err := r.field.class.initialize(t); err != nil {
				return nil, err
			}
		}
		return r.field, nil
	}
	f, err := c.resolveField(t, idx)
	if err != nil {
		return nil, err
	}
	if f.IsStatic() != static {
		kind := "Expected static field "
		if static {
			kind = "Expected non-static field "
		}
		return nil, linkErrorf("java/lang/IncompatibleClassChangeError", "%s%s.%s", kind, f.class.JavaName(), f.name)
	}
	if (op == Putfield || op == Putstatic) && f.flags.Has(AccFinal) && f.class != c {
		return nil, linkErrorf("java/lang/IllegalAccessError", "Field %s.%s is final", f.class.JavaName(), f.name)
	}
	c.cached(idx).checked.Or(opcodeBit(op))
	if static {
		if err := f.class.initialize(t); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// resolveInvoke resolves the method of an invoke instruction and checks
// the instruction can call it, initializing the class for invokestatic.
func (t *Thread) resolveInvoke(c *Class, op Opcode, idx int) (*Method, error) {
	if r := c.cached(idx); r != nil && r.checked.Load()&opcodeBit(op) != 0 {
		if op == Invokestatic {
			if err := r.method.class.initialize(t); err != nil {
				return nil, err
			}
		}
		return r.method, nil
	}
	k := c.file.ConstantPool[idx]
	if (op == Invokeinterface) != (k.Tag == TagInterfaceMethodref) {
		return nil, linkErrorf("java/lang/VerifyError", "%v of %v entry", op, k.Tag)
	}
	m, err := c.resolveMethod(t, idx)
	if err != nil {
		return nil, err
	}
	if (op == Invokestatic) != m.IsStatic() {
		kind := "Expecting non-static method "
		if op == Invokestatic {
			kind = "Expected static method "
		}
		return nil, linkErrorf("java/lang/IncompatibleClassChangeError", "%s%s", kind, m)
	}
	if op == Invokespecial && m.name == "<init>" {
		if name, _ := c.file.ConstantPool.ClassName(k.Index1); name != m.class.name { //nolint:errcheck // resolved above
			return nil, linkErrorf("java/lang/NoSuchMethodError", "%s", m)
		}
	}
	c.cached(idx).checked.Or(opcodeBit(op))
	if op == Invokestatic {
		if err := m.class.initialize(t); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// dispatch selects the method that invokevirtual, invokeinterface or
// invokespecial in class c calls on an object of class recv for the
// resolved method m, or returns the error the instruction throws.
func (t *Thread) dispatch(c *Class, op Opcode, recv *Class, m *Method) (*Method, error) {
	switch op {
	case Invokevirtual:
		if sel := recv.selectVirtual(m); sel != nil {
			return sel, nil
		}
		return nil, linkErrorf("java/lang/AbstractMethodError", "%s", m)
	case Invokeinterface:
		if sel, ok := recv.iselected.Load(m); ok {
			return sel.(*Method), nil
		}
		if !recv.implements(m.class) && m.class != t.vm.objectClass {
			return nil, linkErrorf("java/lang/IncompatibleClassChangeError", "Class %s does not implement the requested interface %s",
				recv.JavaName(), m.class.JavaName())
		}
		sel := recv.selectInterface(m)
		switch {
		case sel == nil, sel.flags.Has(AccAbstract):
			return nil, linkErrorf("java/lang/AbstractMethodError", "%s.%s%s", recv.JavaName(), m.name, m.desc)
		case !sel.flags.Has(AccPublic):
			return nil, linkErrorf("java/lang/IllegalAccessError", "%s.%s%s", recv.JavaName(), m.name, m.desc)
		}
		recv.iselected.Store(m, sel)
		return sel, nil
	default: // Invokespecial
		sel := c.selectSpecial(m)
		if sel == nil || sel.flags.Has(AccAbstract) {
			return nil, linkErrorf("java/lang/AbstractMethodError", "%s", m)
		}
		return sel, nil
	}
}

// badArray is the error of an array instruction used on an array of
// another element type, which verified code does not do.
func badArray(obj *Object) error {
	return linkErrorf("java/lang/VerifyError", "array instruction on %s", obj.class.JavaName())
}

// indexError makes an ArrayIndexOutOfBoundsException for index i.
func (t *Thread) indexError(i int) error {
	return t.newThrowable("java/lang/ArrayIndexOutOfBoundsException", strconv.Itoa(i))
}
