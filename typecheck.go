// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"fmt"
)

// A verifier checks the types of one method's code: the structural
// constraints of JVMS §4.8.2. Two algorithms share the instruction rules
// in exec: type checking against a StackMapTable (§4.11.1 of JSR 202, for
// version 50 classes) and type inference by data flow (§4.10.2 of the
// second edition, for older classes and as HotSpot's fallback for version
// 50).
type verifier struct {
	t         *Thread
	m         *Method
	c         *Class
	cp        ConstantPool
	code      []byte
	insns     []Instruction
	index     []int // instruction index of each code offset, -1 inside one
	maxStack  int
	maxLocals int
	ret       vtype // the method's return type; tTop for void
	isInit    bool  // the method is an instance initializer
}

// errVerify is the error of a method that fails verification, before it is
// made a VerifyError with the method's name.
type errVerify struct {
	pc  int
	msg string
}

func (e *errVerify) Error() string { return fmt.Sprintf("bytecode offset %d: %s", e.pc, e.msg) }

func (v *verifier) fail(pc int, format string, args ...any) error {
	return &errVerify{pc, fmt.Sprintf(format, args...)}
}

func newVerifier(t *Thread, m *Method, insns []Instruction) *verifier {
	v := &verifier{
		t: t, m: m, c: m.class, cp: m.class.file.ConstantPool, code: m.code.Bytecode, insns: insns,
		maxStack: int(m.code.MaxStack), maxLocals: int(m.code.MaxLocals), isInit: m.name == "<init>",
		ret: tTop,
	}
	if m.ret != "V" {
		v.ret = typeOf(m.ret)
	}
	v.index = make([]int, len(v.code)+1)
	for i := range v.index {
		v.index[i] = -1
	}
	for i, ins := range insns {
		v.index[ins.PC] = i
	}
	return v
}

// initialFrame is the type state on entry: the receiver and arguments in
// the first locals, top in the rest, an empty stack.
func (v *verifier) initialFrame() *vframe {
	f := &vframe{locals: make([]vtype, v.maxLocals)}
	i := 0
	if !v.m.IsStatic() {
		if v.isInit && v.c.name != "java/lang/Object" {
			f.locals[0] = vtype{k: vUninitThis}
			f.thisUninit = true
		} else {
			f.locals[0] = refType(v.c.name)
		}
		i++
	}
	for _, p := range v.m.params {
		f.setLocal(i, typeOf(p))
		i += p.Slots()
	}
	return f
}

// load loads a class named by the method's code with the class's loader.
func (v *verifier) load(name string) (*Class, error) {
	return v.c.loader.load(v.t, name)
}

// assignable reports whether a value of type from may be used where type
// to is wanted (isAssignable of §4.11.1). Classes are loaded as needed.
func (v *verifier) assignable(from, to vtype) (bool, error) {
	if from == to {
		return true, nil
	}
	switch to.k {
	case vTop:
		return true, nil
	case vRef:
		switch from.k {
		case vNull:
			return true, nil
		case vRef:
			return v.refAssignable(from.name, to.name)
		}
	}
	return false, nil
}

// refAssignable is assignable for two reference types. As in HotSpot, an
// interface type accepts any class type: the check is made at run time.
func (v *verifier) refAssignable(from, to string) (bool, error) {
	if from == to || to == "java/lang/Object" {
		return true, nil
	}
	if to[0] == '[' {
		if from[0] != '[' {
			return false, nil
		}
		fe, te := elemDesc(from), elemDesc(to)
		if !fe.IsReference() || !te.IsReference() {
			return fe == te, nil
		}
		return v.refAssignable(fe.ClassName(), te.ClassName())
	}
	tc, err := v.load(to)
	if err != nil {
		return false, err
	}
	if tc.IsInterface() {
		if from[0] == '[' {
			return to == "java/lang/Cloneable" || to == "java/io/Serializable", nil
		}
		return true, nil
	}
	if from[0] == '[' {
		return false, nil
	}
	fc, err := v.load(from)
	if err != nil {
		return false, err
	}
	return !fc.IsInterface() && fc.isSuperclassChain(tc), nil
}

// superclassNamed returns the current class or its superclass with the
// given name, or nil.
func (v *verifier) superclassNamed(name string) *Class {
	for s := v.c; s != nil; s = s.super {
		if s.name == name {
			return s
		}
	}
	return nil
}

// merge returns the type of a slot reached with types a and b, for type
// inference: the first common superclass of two references, top for
// anything else that differs.
func (v *verifier) merge(a, b vtype) (vtype, error) {
	if a == b {
		return a, nil
	}
	if a.k == vNull && b.k == vRef {
		return b, nil
	}
	if a.k == vRef && b.k == vNull {
		return a, nil
	}
	if a.k != vRef || b.k != vRef {
		return tTop, nil
	}
	name, err := v.mergeRefs(a.name, b.name)
	return refType(name), err
}

func (v *verifier) mergeRefs(a, b string) (string, error) {
	if a == b {
		return a, nil
	}
	if a[0] == '[' || b[0] == '[' {
		if a[0] != '[' || b[0] != '[' {
			return "java/lang/Object", nil
		}
		ae, be := elemDesc(a), elemDesc(b)
		if !ae.IsReference() || !be.IsReference() {
			return "java/lang/Object", nil
		}
		e, err := v.mergeRefs(ae.ClassName(), be.ClassName())
		return arrayOfName(e), err
	}
	ac, err := v.load(a)
	if err != nil {
		return "", err
	}
	bc, err := v.load(b)
	if err != nil {
		return "", err
	}
	if ac.IsInterface() || bc.IsInterface() {
		return "java/lang/Object", nil
	}
	for s := ac; s != nil; s = s.super {
		if bc.isSuperclassChain(s) {
			return s.name, nil
		}
	}
	return "java/lang/Object", nil
}

// push pushes a value, failing if the stack would pass max_stack.
func (v *verifier) push(f *vframe, pc int, t vtype) error {
	if len(f.stack)+t.size() > v.maxStack {
		return v.fail(pc, "operand stack overflow")
	}
	f.stack = append(f.stack, t)
	if t.size() == 2 {
		f.stack = append(f.stack, tTop)
	}
	return nil
}

// pop pops a value of a type assignable to want. want may be tTop for any
// category 1 value. It returns the type popped.
func (v *verifier) pop(f *vframe, pc int, want vtype) (vtype, error) {
	n := len(f.stack)
	if want.size() == 2 {
		if n < 2 || f.stack[n-2] != want || f.stack[n-1].k != vTop {
			return tTop, v.badStack(f, pc, want)
		}
		f.stack = f.stack[:n-2]
		return want, nil
	}
	if !f.cat1(1) {
		return tTop, v.badStack(f, pc, want)
	}
	got := f.stack[n-1]
	ok, err := v.assignable(got, want)
	if err != nil {
		return tTop, err
	}
	if !ok {
		return tTop, v.badStack(f, pc, want)
	}
	f.stack = f.stack[:n-1]
	return got, nil
}

// popRef pops any reference, initialized or not.
func (v *verifier) popRef(f *vframe, pc int) (vtype, error) {
	n := len(f.stack)
	if n == 0 || !f.stack[n-1].isReference() {
		return tTop, v.badStack(f, pc, vtype{k: vRef, name: "reference"})
	}
	t := f.stack[n-1]
	f.stack = f.stack[:n-1]
	return t, nil
}

// popArray pops an array reference, or null, and returns its type.
func (v *verifier) popArray(f *vframe, pc int) (vtype, error) {
	n := len(f.stack)
	if n > 0 {
		t := f.stack[n-1]
		if t.k == vNull || t.k == vRef && t.name[0] == '[' {
			f.stack = f.stack[:n-1]
			return t, nil
		}
	}
	return tTop, v.badStack(f, pc, vtype{k: vRef, name: "array"})
}

func (v *verifier) badStack(f *vframe, pc int, want vtype) error {
	if len(f.stack) == 0 {
		return v.fail(pc, "operand stack underflow")
	}
	return v.fail(pc, "bad type on operand stack: %v, want %v", f.stack[len(f.stack)-1], want)
}

// local checks that local i holds a value of type want.
func (v *verifier) local(f *vframe, pc, i int, want vtype) error {
	got := f.locals[i]
	if want.size() == 2 {
		if got != want || f.locals[i+1].k != vTop {
			return v.fail(pc, "bad local variable type: local %d is %v, want %v", i, got, want)
		}
		return nil
	}
	ok, err := v.assignable(got, want)
	if err != nil {
		return err
	}
	if !ok {
		return v.fail(pc, "bad local variable type: local %d is %v, want %v", i, got, want)
	}
	return nil
}

// memberRef returns a field or method reference of the constant pool.
func (v *verifier) memberRef(ins Instruction, tag ConstantTag) (MemberRef, error) {
	ref, err := v.cp.MemberRef(uint16(ins.Index), tag)
	if err != nil {
		return ref, v.fail(ins.PC, "%v", err)
	}
	return ref, nil
}

// exec applies the instruction to the type state f, checking its operands:
// afterwards f is the state at its successors. It does not handle jsr and
// ret, which the two algorithms treat differently.
func (v *verifier) exec(f *vframe, ins Instruction) error {
	pc := ins.PC
	op := ins.Op
	pop := func(t vtype) error { _, err := v.pop(f, pc, t); return err }
	push := func(t vtype) error { return v.push(f, pc, t) }
	// unary pops a and pushes r; binary pops two a and pushes r.
	unary := func(a, r vtype) error {
		if err := pop(a); err != nil {
			return err
		}
		return push(r)
	}
	binary := func(a, b, r vtype) error {
		if err := pop(b); err != nil {
			return err
		}
		return unary(a, r)
	}
	loadLocal := func(i int, t vtype) error {
		if err := v.local(f, pc, i, t); err != nil {
			return err
		}
		return push(t)
	}
	storeLocal := func(i int, t vtype) error {
		if err := pop(t); err != nil {
			return err
		}
		f.setLocal(i, t)
		return nil
	}
	// shuffle replaces the top n slots with the slots at the given depths
	// (1 is the top), bottom first: dup is shuffle(1, 1, 1).
	shuffle := func(n int, order ...int) error {
		sp := len(f.stack)
		if sp-n+len(order) > v.maxStack {
			return v.fail(pc, "operand stack overflow")
		}
		top := append([]vtype(nil), f.stack[sp-n:]...)
		f.stack = f.stack[:sp-n]
		for _, d := range order {
			f.stack = append(f.stack, top[n-d])
		}
		return nil
	}

	switch op {
	case Nop:
	case AconstNull:
		return push(tNull)
	case IconstM1, Iconst0, Iconst1, Iconst2, Iconst3, Iconst4, Iconst5, Bipush, Sipush:
		return push(tInt)
	case Lconst0, Lconst1:
		return push(tLong)
	case Fconst0, Fconst1, Fconst2:
		return push(tFloat)
	case Dconst0, Dconst1:
		return push(tDouble)
	case Ldc, LdcW, Ldc2W:
		switch v.cp.Tag(uint16(ins.Index)) {
		case TagInteger:
			return push(tInt)
		case TagFloat:
			return push(tFloat)
		case TagString:
			return push(tString)
		case TagClass:
			return push(tClass)
		case TagLong:
			return push(tLong)
		case TagDouble:
			return push(tDouble)
		}
		return v.fail(pc, "bad ldc constant")

	case Iload, Iload0, Iload1, Iload2, Iload3:
		return loadLocal(localIndex(ins, Iload0), tInt)
	case Lload, Lload0, Lload1, Lload2, Lload3:
		return loadLocal(localIndex(ins, Lload0), tLong)
	case Fload, Fload0, Fload1, Fload2, Fload3:
		return loadLocal(localIndex(ins, Fload0), tFloat)
	case Dload, Dload0, Dload1, Dload2, Dload3:
		return loadLocal(localIndex(ins, Dload0), tDouble)
	case Aload, Aload0, Aload1, Aload2, Aload3:
		i := localIndex(ins, Aload0)
		t := f.locals[i]
		if !t.isReference() {
			return v.fail(pc, "bad local variable type: local %d is %v, want a reference", i, t)
		}
		return push(t)
	case Istore, Istore0, Istore1, Istore2, Istore3:
		return storeLocal(localIndex(ins, Istore0), tInt)
	case Lstore, Lstore0, Lstore1, Lstore2, Lstore3:
		return storeLocal(localIndex(ins, Lstore0), tLong)
	case Fstore, Fstore0, Fstore1, Fstore2, Fstore3:
		return storeLocal(localIndex(ins, Fstore0), tFloat)
	case Dstore, Dstore0, Dstore1, Dstore2, Dstore3:
		return storeLocal(localIndex(ins, Dstore0), tDouble)
	case Astore, Astore0, Astore1, Astore2, Astore3:
		// astore also stores the return addresses of jsr.
		i := localIndex(ins, Astore0)
		n := len(f.stack)
		if n == 0 || !f.cat1(1) || !f.stack[n-1].isReference() && f.stack[n-1].k != vRetAddr {
			return v.badStack(f, pc, vtype{k: vRef, name: "reference"})
		}
		t := f.stack[n-1]
		f.stack = f.stack[:n-1]
		f.setLocal(i, t)
		return nil
	case Iinc:
		return v.local(f, pc, ins.Index, tInt)

	case Iaload, Baload, Caload, Saload, Laload, Faload, Daload, Aaload:
		if err := pop(tInt); err != nil {
			return err
		}
		arr, err := v.popArray(f, pc)
		if err != nil {
			return err
		}
		if op == Aaload {
			if arr.k == vNull {
				return push(tNull)
			}
			e := elemDesc(arr.name)
			if !e.IsReference() {
				return v.fail(pc, "aaload of %v", arr)
			}
			return push(refType(e.ClassName()))
		}
		r, ok := arrayElem(op, arr)
		if !ok {
			return v.fail(pc, "%v of %v", op, arr)
		}
		return push(r)
	case Iastore, Bastore, Castore, Sastore, Lastore, Fastore, Dastore, Aastore:
		val := tObject
		if op != Aastore {
			val, _ = arrayElem(op, vtype{})
		}
		if err := pop(val); err != nil {
			return err
		}
		if err := pop(tInt); err != nil {
			return err
		}
		arr, err := v.popArray(f, pc)
		if err != nil {
			return err
		}
		if op == Aastore {
			if arr.k == vRef && !elemDesc(arr.name).IsReference() {
				return v.fail(pc, "aastore to %v", arr)
			}
			return nil
		}
		if _, ok := arrayElem(op, arr); !ok {
			return v.fail(pc, "%v to %v", op, arr)
		}
		return nil

	case Pop:
		if !f.cat1(1) {
			return v.badStack(f, pc, tTop)
		}
		f.stack = f.stack[:len(f.stack)-1]
	case Pop2:
		n := len(f.stack)
		if !f.whole(n-2, n) {
			return v.badStack(f, pc, tTop)
		}
		f.stack = f.stack[:n-2]
	case Dup:
		if !f.cat1(1) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(1, 1, 1)
	case DupX1:
		if !f.cat1(1) || !f.cat1(2) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(2, 1, 2, 1)
	case DupX2:
		n := len(f.stack)
		if !f.cat1(1) || !f.whole(n-3, n-1) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(3, 1, 3, 2, 1)
	case Dup2:
		n := len(f.stack)
		if !f.whole(n-2, n) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(2, 2, 1, 2, 1)
	case Dup2X1:
		n := len(f.stack)
		if !f.whole(n-2, n) || !f.whole(n-3, n-2) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(3, 2, 1, 3, 2, 1)
	case Dup2X2:
		n := len(f.stack)
		if !f.whole(n-2, n) || !f.whole(n-4, n-2) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(4, 2, 1, 4, 3, 2, 1)
	case Swap:
		if !f.cat1(1) || !f.cat1(2) {
			return v.badStack(f, pc, tTop)
		}
		return shuffle(2, 1, 2)

	case Iadd, Isub, Imul, Idiv, Irem, Iand, Ior, Ixor, Ishl, Ishr, Iushr:
		return binary(tInt, tInt, tInt)
	case Ladd, Lsub, Lmul, Ldiv, Lrem, Land, Lor, Lxor:
		return binary(tLong, tLong, tLong)
	case Lshl, Lshr, Lushr:
		return binary(tLong, tInt, tLong)
	case Fadd, Fsub, Fmul, Fdiv, Frem:
		return binary(tFloat, tFloat, tFloat)
	case Dadd, Dsub, Dmul, Ddiv, Drem:
		return binary(tDouble, tDouble, tDouble)
	case Ineg, I2b, I2c, I2s:
		return unary(tInt, tInt)
	case Lneg:
		return unary(tLong, tLong)
	case Fneg:
		return unary(tFloat, tFloat)
	case Dneg:
		return unary(tDouble, tDouble)
	case I2l:
		return unary(tInt, tLong)
	case I2f:
		return unary(tInt, tFloat)
	case I2d:
		return unary(tInt, tDouble)
	case L2i:
		return unary(tLong, tInt)
	case L2f:
		return unary(tLong, tFloat)
	case L2d:
		return unary(tLong, tDouble)
	case F2i:
		return unary(tFloat, tInt)
	case F2l:
		return unary(tFloat, tLong)
	case F2d:
		return unary(tFloat, tDouble)
	case D2i:
		return unary(tDouble, tInt)
	case D2l:
		return unary(tDouble, tLong)
	case D2f:
		return unary(tDouble, tFloat)
	case Lcmp:
		return binary(tLong, tLong, tInt)
	case Fcmpl, Fcmpg:
		return binary(tFloat, tFloat, tInt)
	case Dcmpl, Dcmpg:
		return binary(tDouble, tDouble, tInt)

	case Ifeq, Ifne, Iflt, Ifge, Ifgt, Ifle, Tableswitch, Lookupswitch:
		return pop(tInt)
	case IfIcmpeq, IfIcmpne, IfIcmplt, IfIcmpge, IfIcmpgt, IfIcmple:
		if err := pop(tInt); err != nil {
			return err
		}
		return pop(tInt)
	case IfAcmpeq, IfAcmpne:
		if _, err := v.popRef(f, pc); err != nil {
			return err
		}
		_, err := v.popRef(f, pc)
		return err
	case Ifnull, Ifnonnull:
		_, err := v.popRef(f, pc)
		return err
	case Goto, GotoW:

	case Ireturn, Lreturn, Freturn, Dreturn, Areturn:
		want := map[Opcode]vtype{Ireturn: tInt, Lreturn: tLong, Freturn: tFloat, Dreturn: tDouble}[op]
		if op == Areturn {
			want = tObject
		}
		if want.k != v.ret.k {
			return v.fail(pc, "%v in a method returning %s", op, v.m.ret)
		}
		return pop(v.ret)
	case Return:
		if v.ret != tTop {
			return v.fail(pc, "return in a method returning %s", v.m.ret)
		}
		if v.isInit && f.thisUninit {
			return v.fail(pc, "constructor returns before calling a superclass constructor")
		}

	case Getstatic, Putstatic, Getfield, Putfield:
		return v.field(f, ins)
	case Invokevirtual, Invokespecial, Invokestatic, Invokeinterface:
		return v.invoke(f, ins)

	case New:
		u := vtype{k: vUninit, off: pc}
		// An object of an earlier run of this new that was never
		// initialized becomes unusable.
		for i, t := range f.locals {
			if t == u {
				f.locals[i] = tTop
			}
		}
		for _, t := range f.stack {
			if t == u {
				return v.fail(pc, "new of an object already on the stack")
			}
		}
		return push(u)
	case Newarray:
		desc := map[int32]string{4: "[Z", 5: "[C", 6: "[F", 7: "[D", 8: "[B", 9: "[S", 10: "[I", 11: "[J"}[ins.Const]
		return unary(tInt, refType(desc))
	case Anewarray:
		name, err := v.cp.ClassName(uint16(ins.Index))
		if err != nil {
			return v.fail(pc, "%v", err)
		}
		return unary(tInt, refType(arrayOfName(name)))
	case Multianewarray:
		name, err := v.cp.ClassName(uint16(ins.Index))
		if err != nil {
			return v.fail(pc, "%v", err)
		}
		for range ins.Const {
			if err := pop(tInt); err != nil {
				return err
			}
		}
		return push(refType(name))
	case Arraylength:
		if _, err := v.popArray(f, pc); err != nil {
			return err
		}
		return push(tInt)
	case Athrow:
		return pop(tThrowable)
	case Checkcast:
		name, err := v.cp.ClassName(uint16(ins.Index))
		if err != nil {
			return v.fail(pc, "%v", err)
		}
		return unary(tObject, refType(name))
	case Instanceof:
		return unary(tObject, tInt)
	case Monitorenter, Monitorexit:
		return pop(tObject)
	default:
		return v.fail(pc, "%v is not allowed here", op)
	}
	return nil
}

// localIndex returns the local variable of a load or store: its operand,
// or the number in the name of the short forms.
func localIndex(ins Instruction, short0 Opcode) int {
	if ins.Op >= short0 && ins.Op < short0+4 {
		return int(ins.Op - short0)
	}
	return ins.Index
}

// arrayElem returns the value type of an array load or store instruction
// and whether arr, an array type or null, is an array it may use.
func arrayElem(op Opcode, arr vtype) (vtype, bool) {
	var t vtype
	var descs string
	switch op {
	case Iaload, Iastore:
		t, descs = tInt, "[I"
	case Baload, Bastore:
		t, descs = tInt, "[B[Z"
	case Caload, Castore:
		t, descs = tInt, "[C"
	case Saload, Sastore:
		t, descs = tInt, "[S"
	case Laload, Lastore:
		t, descs = tLong, "[J"
	case Faload, Fastore:
		t, descs = tFloat, "[F"
	case Daload, Dastore:
		t, descs = tDouble, "[D"
	}
	if arr.k == vNull {
		return t, true
	}
	if arr.k != vRef || len(arr.name) != 2 {
		return t, false
	}
	for i := 0; i < len(descs); i += 2 {
		if descs[i:i+2] == arr.name {
			return t, true
		}
	}
	return t, false
}

// field checks a field instruction.
func (v *verifier) field(f *vframe, ins Instruction) error {
	pc := ins.PC
	ref, err := v.memberRef(ins, TagFieldref)
	if err != nil {
		return err
	}
	ft := typeOf(FieldType(ref.Descriptor))
	switch ins.Op {
	case Getstatic:
		return v.push(f, pc, ft)
	case Putstatic:
		_, err := v.pop(f, pc, ft)
		return err
	case Getfield:
		obj, err := v.pop(f, pc, refType(ref.Class))
		if err != nil {
			return err
		}
		if err := v.protected(pc, ref, false, obj); err != nil {
			return err
		}
		return v.push(f, pc, ft)
	}
	// putfield: a constructor may set the fields its class declares
	// before calling the superclass constructor.
	if _, err := v.pop(f, pc, ft); err != nil {
		return err
	}
	n := len(f.stack)
	if n > 0 && f.stack[n-1].k == vUninitThis && ref.Class == v.c.name {
		if fld := v.c.DeclaredField(ref.Name, ref.Descriptor); fld != nil && !fld.IsStatic() {
			f.stack = f.stack[:n-1]
			return nil
		}
	}
	obj, err := v.pop(f, pc, refType(ref.Class))
	if err != nil {
		return err
	}
	return v.protected(pc, ref, false, obj)
}

// protected checks the rule of §4.10.1.8 (§5.4.4): a protected member of a
// superclass in another runtime package may be used only on objects of the
// current class or its subclasses.
func (v *verifier) protected(pc int, ref MemberRef, method bool, obj vtype) error {
	if obj.k != vRef || ref.Class == v.c.name {
		return nil
	}
	if method && ref.Name == "clone" && obj.name[0] == '[' {
		return nil // arrays override Object.clone with a public method
	}
	sup := v.superclassNamed(ref.Class)
	if sup == nil {
		return nil
	}
	var flags AccessFlags
	var decl *Class
	if method {
		m := sup.lookupMethod(ref.Name, ref.Descriptor)
		if m == nil {
			return nil
		}
		flags, decl = m.flags, m.class
	} else {
		fld := sup.lookupField(ref.Name, ref.Descriptor)
		if fld == nil {
			return nil
		}
		flags, decl = fld.flags, fld.class
	}
	if !flags.Has(AccProtected) || decl.samePackage(v.c) {
		return nil
	}
	ok, err := v.refAssignable(obj.name, v.c.name)
	if err != nil {
		return err
	}
	if !ok {
		return v.fail(pc, "bad access to protected data: %s.%s on %v", ref.Class, ref.Name, obj)
	}
	return nil
}

// invoke checks a method invocation.
func (v *verifier) invoke(f *vframe, ins Instruction) error {
	pc := ins.PC
	tag := TagMethodref
	if ins.Op == Invokeinterface {
		tag = TagInterfaceMethodref
	}
	ref, err := v.memberRef(ins, tag)
	if err != nil {
		return err
	}
	d, err := ParseMethodDescriptor(ref.Descriptor)
	if err != nil {
		return v.fail(pc, "%v", err)
	}
	for i := len(d.Params) - 1; i >= 0; i-- {
		if _, err := v.pop(f, pc, typeOf(d.Params[i])); err != nil {
			return err
		}
	}
	switch ins.Op {
	case Invokestatic:
	case Invokeinterface:
		if _, err := v.pop(f, pc, tObject); err != nil {
			return err
		}
	case Invokevirtual:
		obj, err := v.pop(f, pc, refType(ref.Class))
		if err != nil {
			return err
		}
		if err := v.protected(pc, ref, true, obj); err != nil {
			return err
		}
	case Invokespecial:
		if ref.Name == "<init>" {
			return v.construct(f, pc, ref)
		}
		if _, err := v.pop(f, pc, refType(v.c.name)); err != nil {
			return err
		}
		if v.superclassNamed(ref.Class) == nil {
			return v.fail(pc, "invokespecial of %s.%s outside the class and its superclasses", ref.Class, ref.Name)
		}
	}
	if d.Return != "V" {
		return v.push(f, pc, typeOf(d.Return))
	}
	return nil
}

// construct checks invokespecial of an instance initializer: the receiver
// must be uninitialized, and every copy of it becomes initialized.
func (v *verifier) construct(f *vframe, pc int, ref MemberRef) error {
	n := len(f.stack)
	if n == 0 {
		return v.fail(pc, "operand stack underflow")
	}
	u := f.stack[n-1]
	f.stack = f.stack[:n-1]
	var init vtype
	switch u.k {
	case vUninitThis:
		if ref.Class != v.c.name && (v.c.super == nil || ref.Class != v.c.super.name) {
			return v.fail(pc, "bad <init> method call: %s is not this class or its superclass", ref.Class)
		}
		init = refType(v.c.name)
		f.thisUninit = false
	case vUninit:
		i := v.index[u.off]
		if i < 0 || v.insns[i].Op != New {
			return v.fail(pc, "bad uninitialized type %v", u)
		}
		name, err := v.cp.ClassName(uint16(v.insns[i].Index))
		if err != nil {
			return v.fail(pc, "%v", err)
		}
		if name != ref.Class {
			return v.fail(pc, "bad <init> method call: %s on a new %s", ref.Class, name)
		}
		init = refType(name)
	default:
		return v.fail(pc, "bad <init> method call on %v", u)
	}
	f.replace(u, init)
	return nil
}

// verifyTypes checks the types of the method's code with the algorithm
// for its class-file version.
func (m *Method) verifyTypes(t *Thread, insns []Instruction) error {
	v := newVerifier(t, m, insns)
	var err error
	if m.class.file.Major >= 50 {
		err = v.typecheck()
		var ve *errVerify
		if errors.As(err, &ve) {
			// HotSpot falls back to type inference for version 50.
			err = v.infer()
		}
	} else {
		err = v.infer()
	}
	var ve *errVerify
	if errors.As(err, &ve) {
		return linkErrorf("java/lang/VerifyError", "(class: %s, method: %s signature: %s) %v", m.class.name, m.name, m.desc, ve)
	}
	return err
}
