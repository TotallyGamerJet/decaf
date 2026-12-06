// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

// A vhandler is an exception handler with its catch type.
type vhandler struct {
	start, end, pc int
	catch          vtype
}

// handlers returns the method's exception handlers, checking that each
// catches a Throwable.
func (v *verifier) handlers() ([]vhandler, error) {
	var hs []vhandler
	for _, h := range v.m.code.ExceptionTable {
		catch := tThrowable
		if h.CatchType != "" {
			catch = refType(h.CatchType)
			ok, err := v.assignable(catch, tThrowable)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, v.fail(int(h.HandlerPC), "catch type %s is not a Throwable", h.CatchType)
			}
		}
		hs = append(hs, vhandler{int(h.StartPC), int(h.EndPC), int(h.HandlerPC), catch})
	}
	return hs, nil
}

// unconditional reports whether control never falls through an opcode.
func unconditional(op Opcode) bool {
	switch op {
	case Goto, GotoW, Ireturn, Lreturn, Freturn, Dreturn, Areturn, Return, Athrow, Tableswitch, Lookupswitch, Ret:
		return true
	}
	return false
}

// targets returns the branch targets of an instruction, not counting the
// next instruction.
func targets(ins Instruction) []int {
	switch ins.Op {
	case Ifeq, Ifne, Iflt, Ifge, Ifgt, Ifle, IfIcmpeq, IfIcmpne, IfIcmplt, IfIcmpge, IfIcmpgt, IfIcmple,
		IfAcmpeq, IfAcmpne, Ifnull, Ifnonnull, Goto, GotoW, Jsr, JsrW:
		return []int{ins.Target}
	case Tableswitch, Lookupswitch:
		return append([]int{ins.Target}, ins.Targets...)
	}
	return nil
}

// fromVerificationType turns a type of a StackMapTable into a vtype.
func (v *verifier) fromVerificationType(pc int, t VerificationType) (vtype, error) {
	switch t.Tag {
	case VTTop:
		return tTop, nil
	case VTInteger:
		return tInt, nil
	case VTFloat:
		return tFloat, nil
	case VTLong:
		return tLong, nil
	case VTDouble:
		return tDouble, nil
	case VTNull:
		return tNull, nil
	case VTUninitializedThis:
		return vtype{k: vUninitThis}, nil
	case VTObject:
		return refType(t.Class), nil
	case VTUninitialized:
		off := int(t.Offset)
		if off >= len(v.code) || v.index[off] < 0 || v.insns[v.index[off]].Op != New {
			return tTop, v.fail(pc, "stack map frame has uninitialized(%d), which is not a new instruction", off)
		}
		return vtype{k: vUninit, off: off}, nil
	}
	return tTop, v.fail(pc, "bad stack map type %d", t.Tag)
}

// stackMapFrames expands the method's StackMapTable into the type state at
// each offset it gives.
func (v *verifier) stackMapFrames() (map[int]*vframe, error) {
	// prev is the previous frame's locals, one entry per value: at first
	// the receiver and the arguments.
	var prev []vtype
	if !v.m.IsStatic() {
		prev = append(prev, v.initialFrame().locals[0])
	}
	for _, p := range v.m.params {
		prev = append(prev, typeOf(p))
	}
	frames := map[int]*vframe{}
	offset := -1
	for i, smf := range v.m.code.StackMap {
		if i == 0 {
			offset = int(smf.OffsetDelta)
		} else {
			offset += int(smf.OffsetDelta) + 1
		}
		if offset >= len(v.code) || v.index[offset] < 0 {
			return nil, v.fail(max(offset, 0), "stack map frame at %d is not at an instruction", offset)
		}
		locals := prev
		var stack []vtype
		conv := func(ts []VerificationType) ([]vtype, error) {
			out := make([]vtype, len(ts))
			for i, t := range ts {
				vt, err := v.fromVerificationType(offset, t)
				if err != nil {
					return nil, err
				}
				out[i] = vt
			}
			return out, nil
		}
		var err error
		switch t := smf.Type; {
		case t < 64, t == 251:
		case t < 128, t == 247:
			stack, err = conv(smf.Stack)
		case t < 251:
			if smf.Chop > len(prev) {
				return nil, v.fail(offset, "stack map frame chops %d of %d locals", smf.Chop, len(prev))
			}
			locals = prev[:len(prev)-smf.Chop]
		case t < 255:
			var add []vtype
			add, err = conv(smf.Locals)
			locals = append(append([]vtype(nil), prev...), add...)
		default:
			if locals, err = conv(smf.Locals); err == nil {
				stack, err = conv(smf.Stack)
			}
		}
		if err != nil {
			return nil, err
		}
		f := &vframe{locals: make([]vtype, v.maxLocals)}
		n := 0
		for _, t := range locals {
			if n+t.size() > v.maxLocals {
				return nil, v.fail(offset, "stack map frame has more locals than max_locals")
			}
			f.setLocal(n, t)
			n += t.size()
			if t.k == vUninitThis {
				f.thisUninit = true
			}
		}
		for _, t := range stack {
			if err := v.push(f, offset, t); err != nil {
				return nil, err
			}
		}
		frames[offset] = f
		prev = locals
	}
	return frames, nil
}

// frameAssignable checks that type state a may flow into the recorded
// state b (frameIsAssignable of §4.11.1).
func (v *verifier) frameAssignable(pc int, a, b *vframe) error {
	if len(a.stack) != len(b.stack) {
		return v.fail(pc, "inconsistent stack height %d != %d", len(a.stack), len(b.stack))
	}
	for i := range a.locals {
		ok, err := v.assignable(a.locals[i], b.locals[i])
		if err != nil {
			return err
		}
		if !ok {
			return v.fail(pc, "type %v (current frame, locals[%d]) is not assignable to %v (stack map, locals[%d])", a.locals[i], i, b.locals[i], i)
		}
	}
	for i := range a.stack {
		ok, err := v.assignable(a.stack[i], b.stack[i])
		if err != nil {
			return err
		}
		if !ok {
			return v.fail(pc, "type %v (current frame, stack[%d]) is not assignable to %v (stack map, stack[%d])", a.stack[i], i, b.stack[i], i)
		}
	}
	if a.thisUninit && !b.thisUninit {
		return v.fail(pc, "flags do not match the stack map frame")
	}
	return nil
}

// typecheck verifies the method against its StackMapTable.
func (v *verifier) typecheck() error {
	frames, err := v.stackMapFrames()
	if err != nil {
		return err
	}
	handlers, err := v.handlers()
	if err != nil {
		return err
	}
	cur := v.initialFrame()
	after := false // control does not fall into this instruction
	for _, ins := range v.insns {
		pc := ins.PC
		if fr, ok := frames[pc]; ok {
			if !after {
				if err := v.frameAssignable(pc, cur, fr); err != nil {
					return err
				}
			}
			cur = fr.clone()
		} else if after {
			return v.fail(pc, "expecting a stack map frame")
		}
		for _, h := range handlers {
			if pc < h.start || pc >= h.end {
				continue
			}
			hf, ok := frames[h.pc]
			if !ok {
				return v.fail(pc, "expecting a stack map frame at exception handler %d", h.pc)
			}
			ef := &vframe{locals: cur.locals, stack: []vtype{h.catch}, thisUninit: cur.thisUninit}
			if err := v.frameAssignable(h.pc, ef, hf); err != nil {
				return err
			}
		}
		if ins.Op == Jsr || ins.Op == JsrW || ins.Op == Ret {
			return v.fail(pc, "%v is not allowed in a class file of version %d", ins.Op, v.c.file.Major)
		}
		if err := v.exec(cur, ins); err != nil {
			return err
		}
		for _, t := range targets(ins) {
			tf, ok := frames[t]
			if !ok {
				return v.fail(pc, "expecting a stack map frame at branch target %d", t)
			}
			if err := v.frameAssignable(t, cur, tf); err != nil {
				return err
			}
		}
		after = unconditional(ins.Op)
	}
	if !after {
		return v.fail(v.insns[len(v.insns)-1].PC, "control flows past the end of the code")
	}
	return nil
}

// subroutines finds the subroutines (the targets of jsr) and, for each,
// the local variables it or the subroutines it calls may store into. At a
// ret, those locals keep the subroutine's types and the others get back
// the types they had at the jsr (§4.10.2.4).
func (v *verifier) subroutines() (map[int][]bool, error) {
	mod := map[int][]bool{}
	calls := map[int][]int{}
	for _, ins := range v.insns {
		if ins.Op != Jsr && ins.Op != JsrW {
			continue
		}
		s := ins.Target
		if _, ok := mod[s]; ok {
			continue
		}
		m := make([]bool, v.maxLocals)
		seen := make([]bool, len(v.insns))
		work := []int{v.index[s]}
		for len(work) > 0 {
			i := work[len(work)-1]
			work = work[:len(work)-1]
			if i < 0 || i >= len(v.insns) || seen[i] {
				continue
			}
			seen[i] = true
			in := v.insns[i]
			if n, size, ok := storeTo(in); ok {
				for k := n; k < n+size && k < v.maxLocals; k++ {
					m[k] = true
				}
			}
			switch in.Op {
			case Ret:
				continue
			case Jsr, JsrW:
				calls[s] = append(calls[s], in.Target)
				work = append(work, i+1)
				continue
			}
			for _, t := range targets(in) {
				work = append(work, v.index[t])
			}
			if !unconditional(in.Op) {
				work = append(work, i+1)
			}
		}
		mod[s] = m
	}
	// Add what nested subroutines modify, and refuse recursion.
	for changed := true; changed; {
		changed = false
		for s, cs := range calls {
			for _, c := range cs {
				if c == s {
					return nil, v.fail(s, "recursive call to the subroutine at %d", s)
				}
				for k, b := range mod[c] {
					if b && !mod[s][k] {
						mod[s][k] = true
						changed = true
					}
				}
				for _, cc := range calls[c] {
					if !containsInt(calls[s], cc) {
						calls[s] = append(calls[s], cc)
						changed = true
					}
				}
			}
		}
	}
	return mod, nil
}

func containsInt(s []int, x int) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}

// storeTo returns the local variables an instruction stores into.
func storeTo(ins Instruction) (n, size int, ok bool) {
	switch ins.Op {
	case Istore, Istore0, Istore1, Istore2, Istore3:
		return localIndex(ins, Istore0), 1, true
	case Fstore, Fstore0, Fstore1, Fstore2, Fstore3:
		return localIndex(ins, Fstore0), 1, true
	case Astore, Astore0, Astore1, Astore2, Astore3:
		return localIndex(ins, Astore0), 1, true
	case Lstore, Lstore0, Lstore1, Lstore2, Lstore3:
		return localIndex(ins, Lstore0), 2, true
	case Dstore, Dstore0, Dstore1, Dstore2, Dstore3:
		return localIndex(ins, Dstore0), 2, true
	case Iinc:
		return ins.Index, 1, true
	}
	return 0, 0, false
}

// infer verifies the method by type inference: a data-flow analysis that
// merges the type states reaching each instruction until none changes.
func (v *verifier) infer() error {
	n := len(v.insns)
	frames := make([]*vframe, n)
	queued := make([]bool, n)
	var work []int
	handlers, err := v.handlers()
	if err != nil {
		return err
	}
	subs, err := v.subroutines()
	if err != nil {
		return err
	}
	callers := map[int][]int{} // subroutine start -> jsr instructions
	rets := map[int][]int{}    // subroutine start -> ret instructions

	// flow merges state f into the state before instruction i.
	flow := func(from, i int, f *vframe) error {
		if i < 0 || i >= n {
			return v.fail(from, "control flows past the end of the code")
		}
		old := frames[i]
		if old == nil {
			frames[i] = f.clone()
		} else {
			changed, err := v.mergeFrame(v.insns[i].PC, old, f)
			if err != nil {
				return err
			}
			if !changed {
				return nil
			}
		}
		if !queued[i] {
			queued[i] = true
			work = append(work, i)
		}
		return nil
	}
	if err := flow(0, 0, v.initialFrame()); err != nil {
		return err
	}
	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		queued[i] = false
		ins := v.insns[i]
		pc := ins.PC
		f := frames[i].clone()
		for _, h := range handlers {
			if pc >= h.start && pc < h.end {
				hf := &vframe{locals: f.locals, stack: []vtype{h.catch}, thisUninit: f.thisUninit}
				if err := flow(pc, v.index[h.pc], hf); err != nil {
					return err
				}
			}
		}
		switch ins.Op {
		case Jsr, JsrW:
			s := ins.Target
			if err := v.push(f, pc, vtype{k: vRetAddr, off: s}); err != nil {
				return err
			}
			if !containsInt(callers[s], i) {
				callers[s] = append(callers[s], i)
			}
			if err := flow(pc, v.index[s], f); err != nil {
				return err
			}
			// The rets of the subroutine return here too.
			for _, r := range rets[s] {
				if !queued[r] {
					queued[r] = true
					work = append(work, r)
				}
			}
			continue
		case Ret:
			ra := f.locals[ins.Index]
			if ra.k != vRetAddr {
				return v.fail(pc, "ret of local %d, which is %v", ins.Index, ra)
			}
			s := ra.off
			if !containsInt(rets[s], i) {
				rets[s] = append(rets[s], i)
			}
			mod := subs[s]
			for _, j := range callers[s] {
				jf := frames[j]
				rf := &vframe{locals: make([]vtype, v.maxLocals), stack: f.stack, thisUninit: f.thisUninit}
				for k := range rf.locals {
					if mod[k] {
						rf.locals[k] = f.locals[k]
					} else {
						rf.locals[k] = jf.locals[k]
					}
				}
				if err := flow(pc, j+1, rf); err != nil {
					return err
				}
			}
			continue
		}
		if err := v.exec(f, ins); err != nil {
			return err
		}
		for _, t := range targets(ins) {
			if err := flow(pc, v.index[t], f); err != nil {
				return err
			}
		}
		if !unconditional(ins.Op) {
			if err := flow(pc, i+1, f); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeFrame merges state f into old, reporting whether old changed.
// Locals that disagree become unusable; operand stacks must agree, except
// that references merge to a common superclass.
func (v *verifier) mergeFrame(pc int, old, f *vframe) (bool, error) {
	if len(old.stack) != len(f.stack) {
		return false, v.fail(pc, "inconsistent stack height %d != %d", len(old.stack), len(f.stack))
	}
	changed := false
	for k := range old.locals {
		m, err := v.merge(old.locals[k], f.locals[k])
		if err != nil {
			return false, err
		}
		if m != old.locals[k] {
			old.locals[k] = m
			changed = true
		}
	}
	for k := range old.stack {
		a, b := old.stack[k], f.stack[k]
		m, err := v.merge(a, b)
		if err != nil {
			return false, err
		}
		if m.k == vTop && (a.k != vTop || b.k != vTop) {
			return false, v.fail(pc, "mismatched stack types %v and %v", a, b)
		}
		if m != a {
			old.stack[k] = m
			changed = true
		}
	}
	if f.thisUninit && !old.thisUninit {
		old.thisUninit = true
		changed = true
	}
	return changed, nil
}
