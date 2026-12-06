// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"testing"
	"testing/fstest"
)

// bc assembles bytecode: an Opcode or int is one byte, a w two bytes and a
// dw four, big-endian; a []byte is copied.
func bc(parts ...any) []byte {
	var out []byte
	for _, p := range parts {
		switch v := p.(type) {
		case Opcode:
			out = append(out, byte(v))
		case int:
			out = append(out, byte(v))
		case w:
			out = binary.BigEndian.AppendUint16(out, uint16(v))
		case dw:
			out = binary.BigEndian.AppendUint32(out, uint32(v))
		case []byte:
			out = append(out, v...)
		default:
			panic(fmt.Sprintf("bc: %T", p))
		}
	}
	return out
}

type (
	w  int // two-byte operand
	dw int // four-byte operand
)

// method is a static method T.m to run, with what it should do.
type method struct {
	major         uint16 // default 49, which needs no StackMapTable
	desc          string
	stack, locals uint16
	code          func(b *classBuilder) []byte
	handlers      []handler
	args          func(t *Thread) []Value // nil for none
	opts          Options                 // for the VM
	ctx           context.Context         // nil for context.Background
	setup         func(t *testing.T, vm *VM)
	extra         func(b *classBuilder) // adds more methods to T
}

// testClass builds class T: static fields si, sl, sf, sd, so; instance
// fields fi, fl, fo; a no-argument constructor; static add(II)I; private
// priv()I returning 5; and m.
func (m method) class() []byte {
	b := newClass("T", "java/lang/Object")
	b.major = 49
	if m.major != 0 {
		b.major = m.major
	}
	if b.major == 45 {
		b.minor = 3 // 45.0 to 45.2 have a different Code layout
	}
	for _, f := range []struct{ name, desc string }{{"si", "I"}, {"sl", "J"}, {"sf", "F"}, {"sd", "D"}, {"so", "Ljava/lang/Object;"}} {
		b.field(AccStatic, f.name, f.desc)
	}
	for _, f := range []struct{ name, desc string }{{"fi", "I"}, {"fl", "J"}, {"fo", "Ljava/lang/Object;"}} {
		b.field(0, f.name, f.desc)
	}
	b.method(AccPublic, "<init>", "()V", b.code(1, 1, bc(Aload0, Invokespecial, w(b.methodRef("java/lang/Object", "<init>", "()V")), Return), nil))
	b.method(AccStatic, "add", "(II)I", b.code(2, 2, bc(Iload0, Iload1, Iadd, Ireturn), nil))
	b.method(AccPrivate, "priv", "()I", b.code(1, 1, bc(Iconst5, Ireturn), nil))
	if m.stack == 0 {
		m.stack = 8
	}
	if m.locals == 0 {
		d, err := ParseMethodDescriptor(m.desc)
		if err != nil {
			panic(err)
		}
		m.locals = uint16(max(d.ArgSlots(), 4))
	}
	code := m.code(b)
	b.method(AccPublic|AccStatic, "m", m.desc, b.code(m.stack, m.locals, code, m.handlers))
	if m.extra != nil {
		m.extra(b)
	}
	return b.bytes()
}

// run runs m in a new VM and returns its result.
func (m method) run(t *testing.T) (Value, *VM, error) {
	t.Helper()
	vm := newTestVM(t, m.opts, fstest.MapFS{"T.class": {Data: m.class()}})
	if m.setup != nil {
		m.setup(t, vm)
	}
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	var v Value
	err := vm.Do(ctx, func(th *Thread) error {
		c, err := th.LoadClass("T")
		if err != nil {
			return err
		}
		var args []Value
		if m.args != nil {
			args = m.args(th)
		}
		v, err = th.CallStatic(c, "m", m.desc, args...)
		return err
	})
	return v, vm, err
}

// wantException checks that err is a Java exception of the named class.
func wantException(t *testing.T, err error, class string) {
	t.Helper()
	var ex *Exception
	if !errors.As(err, &ex) {
		t.Fatalf("got error %v, want %s", err, class)
	}
	if ex.ClassName() != class {
		t.Fatalf("got %v, want %s", ex, class)
	}
}

func ints(vs ...int32) func(*Thread) []Value {
	return func(*Thread) []Value {
		out := make([]Value, len(vs))
		for i, v := range vs {
			out[i] = Int(v)
		}
		return out
	}
}

func values(vs ...Value) func(*Thread) []Value { return func(*Thread) []Value { return vs } }

func code(parts ...any) func(*classBuilder) []byte {
	return func(*classBuilder) []byte { return bc(parts...) }
}

// sameFloat compares floating-point bits, treating all NaNs as equal.
func sameFloat(a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return math.Float64bits(a) == math.Float64bits(b)
}

var (
	testInts    = []int32{0, 1, -1, 7, -7, 31, 32, 33, math.MaxInt32, math.MinInt32, 0x12345678}
	testLongs   = []int64{0, 1, -1, 7, -7, 63, 64, math.MaxInt64, math.MinInt64, 0x123456789abcdef}
	testFloats  = []float32{0, float32(math.Copysign(0, -1)), 1, -1.5, 3.7, 1e10, 3e9, math.MaxFloat32, math.SmallestNonzeroFloat32, float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())}
	testDoubles = []float64{0, math.Copysign(0, -1), 1, -1.5, 3.7, 1e10, 1e19, -1e19, math.MaxFloat64, math.SmallestNonzeroFloat64, math.Inf(1), math.Inf(-1), math.NaN()}
)

func TestIntOps(t *testing.T) {
	ops := []struct {
		op Opcode
		fn func(a, b int32) int32
	}{
		{Iadd, func(a, b int32) int32 { return a + b }},
		{Isub, func(a, b int32) int32 { return a - b }},
		{Imul, func(a, b int32) int32 { return a * b }},
		{Idiv, func(a, b int32) int32 { return a / b }},
		{Irem, func(a, b int32) int32 { return a % b }},
		{Iand, func(a, b int32) int32 { return a & b }},
		{Ior, func(a, b int32) int32 { return a | b }},
		{Ixor, func(a, b int32) int32 { return a ^ b }},
		{Ishl, func(a, b int32) int32 { return a << (b & 31) }},
		{Ishr, func(a, b int32) int32 { return a >> (b & 31) }},
		{Iushr, func(a, b int32) int32 { return int32(uint32(a) >> (b & 31)) }},
	}
	for _, o := range ops {
		t.Run(o.op.String(), func(t *testing.T) {
			t.Parallel()
			m := method{desc: "(II)I", code: code(Iload0, Iload1, o.op, Ireturn)}
			for _, a := range testInts {
				for _, b := range testInts {
					if b == 0 && (o.op == Idiv || o.op == Irem) {
						continue
					}
					m.args = ints(a, b)
					v, _, err := m.run(t)
					if err != nil {
						t.Fatal(err)
					}
					if want := o.fn(a, b); v.Int() != want {
						t.Errorf("%d %v %d = %d, want %d", a, o.op, b, v.Int(), want)
					}
				}
			}
		})
	}
	for _, op := range []Opcode{Idiv, Irem} {
		_, _, err := method{desc: "(II)I", code: code(Iload0, Iload1, op, Ireturn), args: ints(1, 0)}.run(t)
		wantException(t, err, "java/lang/ArithmeticException")
	}
}

func TestLongOps(t *testing.T) {
	ops := []struct {
		op Opcode
		fn func(a, b int64) int64
	}{
		{Ladd, func(a, b int64) int64 { return a + b }},
		{Lsub, func(a, b int64) int64 { return a - b }},
		{Lmul, func(a, b int64) int64 { return a * b }},
		{Ldiv, func(a, b int64) int64 { return a / b }},
		{Lrem, func(a, b int64) int64 { return a % b }},
		{Land, func(a, b int64) int64 { return a & b }},
		{Lor, func(a, b int64) int64 { return a | b }},
		{Lxor, func(a, b int64) int64 { return a ^ b }},
		{Lshl, func(a, b int64) int64 { return a << (b & 63) }},
		{Lshr, func(a, b int64) int64 { return a >> (b & 63) }},
		{Lushr, func(a, b int64) int64 { return int64(uint64(a) >> (b & 63)) }},
	}
	for _, o := range ops {
		t.Run(o.op.String(), func(t *testing.T) {
			t.Parallel()
			shift := o.op == Lshl || o.op == Lshr || o.op == Lushr
			m := method{desc: "(JJ)J", code: code(Lload0, Lload2, o.op, Lreturn)}
			if shift {
				m = method{desc: "(JI)J", code: code(Lload0, Iload2, o.op, Lreturn)}
			}
			for _, a := range testLongs {
				for _, b := range testLongs {
					if b == 0 && (o.op == Ldiv || o.op == Lrem) {
						continue
					}
					m.args = values(Long(a), Long(b))
					if shift {
						m.args = values(Long(a), Int(int32(b)))
						b = int64(int32(b))
					}
					v, _, err := m.run(t)
					if err != nil {
						t.Fatal(err)
					}
					if want := o.fn(a, b); v.Long() != want {
						t.Errorf("%d %v %d = %d, want %d", a, o.op, b, v.Long(), want)
					}
				}
			}
		})
	}
	for _, op := range []Opcode{Ldiv, Lrem} {
		_, _, err := method{desc: "(JJ)J", code: code(Lload0, Lload2, op, Lreturn), args: values(Long(1), Long(0))}.run(t)
		wantException(t, err, "java/lang/ArithmeticException")
	}
}

func TestFloatOps(t *testing.T) {
	ops := []struct {
		op Opcode
		fn func(a, b float32) float32
	}{
		{Fadd, func(a, b float32) float32 { return a + b }},
		{Fsub, func(a, b float32) float32 { return a - b }},
		{Fmul, func(a, b float32) float32 { return a * b }},
		{Fdiv, func(a, b float32) float32 { return a / b }},
		{Frem, func(a, b float32) float32 { return float32(math.Mod(float64(a), float64(b))) }},
	}
	for _, o := range ops {
		t.Run(o.op.String(), func(t *testing.T) {
			t.Parallel()
			m := method{desc: "(FF)F", code: code(Fload0, Fload1, o.op, Freturn)}
			for _, a := range testFloats {
				for _, b := range testFloats {
					m.args = values(Float(a), Float(b))
					v, _, err := m.run(t)
					if err != nil {
						t.Fatal(err)
					}
					if want := o.fn(a, b); !sameFloat(float64(v.Float()), float64(want)) {
						t.Errorf("%v %v %v = %v, want %v", a, o.op, b, v.Float(), want)
					}
				}
			}
		})
	}
}

func TestDoubleOps(t *testing.T) {
	ops := []struct {
		op Opcode
		fn func(a, b float64) float64
	}{
		{Dadd, func(a, b float64) float64 { return a + b }},
		{Dsub, func(a, b float64) float64 { return a - b }},
		{Dmul, func(a, b float64) float64 { return a * b }},
		{Ddiv, func(a, b float64) float64 { return a / b }},
		{Drem, math.Mod},
	}
	for _, o := range ops {
		t.Run(o.op.String(), func(t *testing.T) {
			t.Parallel()
			m := method{desc: "(DD)D", code: code(Dload0, Dload2, o.op, Dreturn)}
			for _, a := range testDoubles {
				for _, b := range testDoubles {
					m.args = values(Double(a), Double(b))
					v, _, err := m.run(t)
					if err != nil {
						t.Fatal(err)
					}
					if want := o.fn(a, b); !sameFloat(v.Double(), want) {
						t.Errorf("%v %v %v = %v, want %v", a, o.op, b, v.Double(), want)
					}
				}
			}
		})
	}
}

func TestUnaryAndConversions(t *testing.T) {
	type conv struct {
		op   Opcode
		desc string
		load Opcode
		ret  Opcode
	}
	intIn := []conv{
		{Ineg, "(I)I", Iload0, Ireturn}, {I2l, "(I)J", Iload0, Lreturn}, {I2f, "(I)F", Iload0, Freturn},
		{I2d, "(I)D", Iload0, Dreturn}, {I2b, "(I)I", Iload0, Ireturn}, {I2c, "(I)I", Iload0, Ireturn}, {I2s, "(I)I", Iload0, Ireturn},
	}
	for _, c := range intIn {
		for _, a := range testInts {
			v, _, err := method{desc: c.desc, code: code(c.load, c.op, c.ret), args: ints(a)}.run(t)
			if err != nil {
				t.Fatal(err)
			}
			var ok bool
			switch c.op {
			case Ineg:
				ok = v.Int() == -a
			case I2l:
				ok = v.Long() == int64(a)
			case I2f:
				ok = v.Float() == float32(a)
			case I2d:
				ok = v.Double() == float64(a)
			case I2b:
				ok = v.Int() == int32(int8(a))
			case I2c:
				ok = v.Int() == int32(uint16(a))
			case I2s:
				ok = v.Int() == int32(int16(a))
			}
			if !ok {
				t.Errorf("%v %d = %#x", c.op, a, v.n)
			}
		}
	}
	for _, a := range testLongs {
		for _, c := range []conv{{Lneg, "(J)J", Lload0, Lreturn}, {L2i, "(J)I", Lload0, Ireturn}, {L2f, "(J)F", Lload0, Freturn}, {L2d, "(J)D", Lload0, Dreturn}} {
			v, _, err := method{desc: c.desc, code: code(c.load, c.op, c.ret), args: values(Long(a))}.run(t)
			if err != nil {
				t.Fatal(err)
			}
			ok := map[Opcode]bool{
				Lneg: v.Long() == -a, L2i: v.Int() == int32(a), L2f: v.Float() == float32(a), L2d: v.Double() == float64(a),
			}[c.op]
			if !ok {
				t.Errorf("%v %d = %#x", c.op, a, v.n)
			}
		}
	}
	// Float to integer conversions saturate and take NaN to 0.
	sat32 := func(f float64) int32 {
		switch {
		case math.IsNaN(f):
			return 0
		case f >= math.MaxInt32:
			return math.MaxInt32
		case f <= math.MinInt32:
			return math.MinInt32
		}
		return int32(f)
	}
	sat64 := func(f float64) int64 {
		switch {
		case math.IsNaN(f):
			return 0
		case f >= math.MaxInt64:
			return math.MaxInt64
		case f <= math.MinInt64:
			return math.MinInt64
		}
		return int64(f)
	}
	for _, a := range testFloats {
		for _, c := range []conv{{Fneg, "(F)F", Fload0, Freturn}, {F2i, "(F)I", Fload0, Ireturn}, {F2l, "(F)J", Fload0, Lreturn}, {F2d, "(F)D", Fload0, Dreturn}} {
			v, _, err := method{desc: c.desc, code: code(c.load, c.op, c.ret), args: values(Float(a))}.run(t)
			if err != nil {
				t.Fatal(err)
			}
			ok := map[Opcode]bool{
				Fneg: sameFloat(float64(v.Float()), float64(-a)), F2i: v.Int() == sat32(float64(a)),
				F2l: v.Long() == sat64(float64(a)), F2d: sameFloat(v.Double(), float64(a)),
			}[c.op]
			if !ok {
				t.Errorf("%v %v = %#x", c.op, a, v.n)
			}
		}
	}
	for _, a := range testDoubles {
		for _, c := range []conv{{Dneg, "(D)D", Dload0, Dreturn}, {D2i, "(D)I", Dload0, Ireturn}, {D2l, "(D)J", Dload0, Lreturn}, {D2f, "(D)F", Dload0, Freturn}} {
			v, _, err := method{desc: c.desc, code: code(c.load, c.op, c.ret), args: values(Double(a))}.run(t)
			if err != nil {
				t.Fatal(err)
			}
			ok := map[Opcode]bool{
				Dneg: sameFloat(v.Double(), -a), D2i: v.Int() == sat32(a), D2l: v.Long() == sat64(a),
				D2f: sameFloat(float64(v.Float()), float64(float32(a))),
			}[c.op]
			if !ok {
				t.Errorf("%v %v = %#x", c.op, a, v.n)
			}
		}
	}
}

func TestCompare(t *testing.T) {
	cmp := func(a, b float64, nan int32) int32 {
		switch {
		case a > b:
			return 1
		case a == b:
			return 0
		case a < b:
			return -1
		}
		return nan
	}
	for _, a := range testLongs {
		for _, b := range testLongs {
			v, _, err := method{desc: "(JJ)I", code: code(Lload0, Lload2, Lcmp, Ireturn), args: values(Long(a), Long(b))}.run(t)
			if err != nil {
				t.Fatal(err)
			}
			want := int32(0)
			if a < b {
				want = -1
			} else if a > b {
				want = 1
			}
			if v.Int() != want {
				t.Errorf("lcmp %d %d = %d", a, b, v.Int())
			}
		}
	}
	for _, op := range []Opcode{Fcmpl, Fcmpg} {
		nan := map[Opcode]int32{Fcmpl: -1, Fcmpg: 1}[op]
		for _, a := range testFloats {
			for _, b := range testFloats {
				v, _, err := method{desc: "(FF)I", code: code(Fload0, Fload1, op, Ireturn), args: values(Float(a), Float(b))}.run(t)
				if err != nil {
					t.Fatal(err)
				}
				if want := cmp(float64(a), float64(b), nan); v.Int() != want {
					t.Errorf("%v %v %v = %d, want %d", op, a, b, v.Int(), want)
				}
			}
		}
	}
	for _, op := range []Opcode{Dcmpl, Dcmpg} {
		nan := map[Opcode]int32{Dcmpl: -1, Dcmpg: 1}[op]
		for _, a := range testDoubles {
			for _, b := range testDoubles {
				v, _, err := method{desc: "(DD)I", code: code(Dload0, Dload2, op, Ireturn), args: values(Double(a), Double(b))}.run(t)
				if err != nil {
					t.Fatal(err)
				}
				if want := cmp(a, b, nan); v.Int() != want {
					t.Errorf("%v %v %v = %d, want %d", op, a, b, v.Int(), want)
				}
			}
		}
	}
}

// TestBranches runs each conditional branch: "branch; iconst_0; ireturn;
// iconst_1; ireturn", so the result is 1 if the branch was taken.
func TestBranches(t *testing.T) {
	taken := bc(5, Iconst0, Ireturn, Iconst1, Ireturn) // the offset, then both ends
	unary := []struct {
		op   Opcode
		cond func(a int32) bool
	}{
		{Ifeq, func(a int32) bool { return a == 0 }}, {Ifne, func(a int32) bool { return a != 0 }},
		{Iflt, func(a int32) bool { return a < 0 }}, {Ifge, func(a int32) bool { return a >= 0 }},
		{Ifgt, func(a int32) bool { return a > 0 }}, {Ifle, func(a int32) bool { return a <= 0 }},
	}
	for _, u := range unary {
		for _, a := range []int32{-5, 0, 5, math.MinInt32} {
			v, _, err := method{desc: "(I)I", code: code(Iload0, u.op, 0, taken)}.withArgs(ints(a)).run(t)
			if err != nil {
				t.Fatal(err)
			}
			if got := v.Int() == 1; got != u.cond(a) {
				t.Errorf("%v %d: taken %v", u.op, a, got)
			}
		}
	}
	binary := []struct {
		op   Opcode
		cond func(a, b int32) bool
	}{
		{IfIcmpeq, func(a, b int32) bool { return a == b }}, {IfIcmpne, func(a, b int32) bool { return a != b }},
		{IfIcmplt, func(a, b int32) bool { return a < b }}, {IfIcmpge, func(a, b int32) bool { return a >= b }},
		{IfIcmpgt, func(a, b int32) bool { return a > b }}, {IfIcmple, func(a, b int32) bool { return a <= b }},
	}
	for _, o := range binary {
		for _, a := range []int32{-5, 0, 5} {
			for _, b := range []int32{-5, 0, 5} {
				v, _, err := method{desc: "(II)I", code: code(Iload0, Iload1, o.op, 0, taken)}.withArgs(ints(a, b)).run(t)
				if err != nil {
					t.Fatal(err)
				}
				if got := v.Int() == 1; got != o.cond(a, b) {
					t.Errorf("%v %d %d: taken %v", o.op, a, b, got)
				}
			}
		}
	}
	objs := func(same, null bool) func(*Thread) []Value {
		return func(th *Thread) []Value {
			a := mustString(th, "a")
			b := mustString(th, "b")
			switch {
			case null:
				return []Value{Null, Null}
			case same:
				return []Value{Ref(a), Ref(a)}
			}
			return []Value{Ref(a), Ref(b)}
		}
	}
	for _, c := range []struct {
		op          Opcode
		two         bool
		same, null  bool
		wantTaken   bool
		description string
	}{
		{IfAcmpeq, true, true, false, true, "same"}, {IfAcmpeq, true, false, false, false, "different"},
		{IfAcmpne, true, true, false, false, "same"}, {IfAcmpne, true, false, false, true, "different"},
		{IfAcmpeq, true, false, true, true, "nulls"},
		{Ifnull, false, false, true, true, "null"}, {Ifnull, false, false, false, false, "object"},
		{Ifnonnull, false, false, true, false, "null"}, {Ifnonnull, false, false, false, true, "object"},
	} {
		m := method{desc: "(Ljava/lang/Object;Ljava/lang/Object;)I", args: objs(c.same, c.null)}
		if c.two {
			m.code = code(Aload0, Aload1, c.op, 0, taken)
		} else {
			m.code = code(Aload0, c.op, 0, taken)
		}
		v, _, err := m.run(t)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.Int() == 1; got != c.wantTaken {
			t.Errorf("%v %s: taken %v", c.op, c.description, got)
		}
	}
	// goto and goto_w skip "iconst_0; ireturn".
	for _, c := range []struct {
		m    method
		want int32
	}{
		{method{desc: "()I", code: code(Goto, w(5), Iconst0, Ireturn, Iconst1, Ireturn)}, 1},
		{method{desc: "()I", code: code(GotoW, dw(7), Iconst0, Ireturn, Iconst1, Ireturn)}, 1},
		// A backward branch: add 3 to local 1 while counting local 0 down.
		{method{desc: "(I)I", args: ints(10), code: code(Iconst0, Istore1, Iinc, 1, 3, Iinc, 0, 0xff, Iload0, Ifgt, w(-7), Iload1, Ireturn)}, 30},
	} {
		v, _, err := c.m.run(t)
		if err != nil {
			t.Fatal(err)
		}
		if v.Int() != c.want {
			t.Errorf("%x: got %d, want %d", c.m.code(nil), v.Int(), c.want)
		}
	}
}

func (m method) withArgs(a func(*Thread) []Value) method { m.args = a; return m }

// TestSwitches checks tableswitch and lookupswitch with cases returning
// key*10 and a default returning -1.
func TestSwitches(t *testing.T) {
	build := func(op Opcode, keys []int32) []byte {
		head := bc(Iload0, op)
		for len(head)%4 != 0 {
			head = append(head, 0)
		}
		n := len(keys)
		var size int
		if op == Tableswitch {
			size = len(head) + 12 + 4*n
		} else {
			size = len(head) + 8 + 8*n
		}
		at := 1                   // the switch instruction
		caseAt := size            // each case is "sipush v; ireturn", 4 bytes
		defaultAt := caseAt + 4*n // then "iconst_m1; ireturn"
		out := append(head, bc(dw(defaultAt-at))...)
		if op == Tableswitch {
			out = append(out, bc(dw(int(keys[0])), dw(int(keys[n-1])))...)
			for i := range keys {
				out = append(out, bc(dw(caseAt+4*i-at))...)
			}
		} else {
			out = append(out, bc(dw(n))...)
			for i, k := range keys {
				out = append(out, bc(dw(int(k)), dw(caseAt+4*i-at))...)
			}
		}
		for _, k := range keys {
			out = append(out, bc(Sipush, w(int(k)*10), Ireturn)...)
		}
		return append(out, bc(IconstM1, Ireturn)...)
	}
	for _, c := range []struct {
		op    Opcode
		keys  []int32
		tries []int32
	}{
		{Tableswitch, []int32{-2, -1, 0, 1, 2}, []int32{-3, -2, 0, 2, 3, math.MinInt32, math.MaxInt32}},
		{Tableswitch, []int32{100}, []int32{99, 100, 101}},
		{Lookupswitch, []int32{-1000, -3, 0, 7, 3000}, []int32{-1000, -999, -3, 0, 1, 7, 3000, math.MaxInt32}},
		{Lookupswitch, nil, []int32{0, 1}},
	} {
		m := method{desc: "(I)I", code: func(*classBuilder) []byte { return build(c.op, c.keys) }}
		for _, k := range c.tries {
			v, _, err := m.withArgs(ints(k)).run(t)
			if err != nil {
				t.Fatal(err)
			}
			want := int32(-1)
			for _, key := range c.keys {
				if key == k {
					want = k * 10
				}
			}
			if v.Int() != want {
				t.Errorf("%v %v: %d gives %d, want %d", c.op, c.keys, k, v.Int(), want)
			}
		}
	}
}

// fold appends code that turns n ints on the stack, each 1 to 9, into one
// decimal number with the bottom value as the leading digit.
func fold(n int) []byte {
	var out []byte
	for k := 1; k < n; k++ {
		out = append(out, byte(Swap))
		for range k {
			out = append(out, bc(Bipush, 10, Imul)...)
		}
		out = append(out, byte(Iadd))
	}
	return out
}

func TestStackOps(t *testing.T) {
	push := func(vals ...int) []byte {
		var out []byte
		for _, v := range vals {
			out = append(out, bc(Bipush, v)...)
		}
		return out
	}
	for _, c := range []struct {
		name string
		code []byte
		want int32
	}{
		{"nop", bc(push(1, 2), Nop, fold(2)), 12},
		{"pop", bc(push(1, 2, 3), Pop, fold(2)), 12},
		{"pop2", bc(push(1, 2, 3), Pop2, fold(1)), 1},
		{"pop2 long", bc(push(1), Lconst1, Pop2), 1},
		// value2 a long, value1 an int: [5, J, 4] -> [5, 4, J, 4]. Store
		// the top 4, drop the long, load the 4 back and fold.
		{"dup_x2 long", bc(push(5), Lconst1, push(4), DupX2, Istore1, Pop2, Iload1, fold(3)), 544},
		{"dup", bc(push(1, 2), Dup, fold(3)), 122},
		{"dup_x1", bc(push(1, 2, 3), DupX1, fold(4)), 1323},
		{"dup_x2", bc(push(1, 2, 3, 4), DupX2, fold(5)), 14234},
		{"dup2", bc(push(1, 2, 3), Dup2, fold(5)), 12323},
		{"dup2_x1", bc(push(1, 2, 3, 4), Dup2X1, fold(6)), 134234},
		{"dup2_x2", bc(push(1, 2, 3, 4, 5), Dup2X2, fold(7)), 1452345},
		{"swap", bc(push(1, 2, 3), Swap, fold(3)), 132},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, _, err := method{desc: "()I", code: code(c.code, Ireturn)}.run(t)
			if err != nil {
				t.Fatal(err)
			}
			if v.Int() != c.want {
				t.Errorf("got %d, want %d", v.Int(), c.want)
			}
		})
	}
	// The category-2 forms of dup2, dup2_x1 and dup2_x2.
	for _, c := range []struct {
		name string
		code []byte
		want int64
	}{
		// [J] -> [J, J]: 7+7.
		{"dup2 long", bc(Ldc2W, w(0), Dup2, Ladd), 14},
		// [I, J] -> [J, I, J]: store the J, pop the I, J - stored.
		{"dup2_x1 long", bc(Iconst3, Ldc2W, w(0), Dup2X1, Lstore1, Pop, Lload1, Lsub), 0},
		// [J1, J7] -> [J7, J1, J7]: store a 7, (7-1)*7.
		{"dup2_x2 long", bc(Lconst1, Ldc2W, w(0), Dup2X2, Lstore1, Lsub, Lload1, Lmul), 42},
		// [I, I, J] -> [J, I, I, J].
		{"dup2_x2 ints long", bc(Iconst1, Iconst2, Ldc2W, w(0), Dup2X2, Lstore1, Iadd, I2l, Ladd, Lload1, Ladd), 17},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := method{desc: "()J", locals: 4, code: func(b *classBuilder) []byte {
				code := bytesReplaceLdc(c.code, b.long(7))
				return append(code, byte(Lreturn))
			}}
			v, _, err := m.run(t)
			if err != nil {
				t.Fatal(err)
			}
			if v.Long() != c.want {
				t.Errorf("got %d, want %d", v.Long(), c.want)
			}
		})
	}
}

// bytesReplaceLdc patches the operand of every ldc2_w in code, which the
// tables write as 0, with idx.
func bytesReplaceLdc(code []byte, idx uint16) []byte {
	code = append([]byte(nil), code...)
	for pc := 0; pc < len(code); {
		ins, err := DecodeInstruction(code, pc, 49)
		if err != nil {
			panic(err)
		}
		if ins.Op == Ldc2W {
			binary.BigEndian.PutUint16(code[pc+1:], idx)
		}
		pc += ins.Len
	}
	return code
}

func TestConstants(t *testing.T) {
	for _, c := range []struct {
		desc string
		code func(b *classBuilder) []byte
		want Value
	}{
		{"()Ljava/lang/Object;", code(AconstNull, Areturn), Null},
		{"()I", code(IconstM1, Ireturn), Int(-1)},
		{"()I", code(Iconst0, Ireturn), Int(0)},
		{"()I", code(Iconst1, Ireturn), Int(1)},
		{"()I", code(Iconst2, Ireturn), Int(2)},
		{"()I", code(Iconst3, Ireturn), Int(3)},
		{"()I", code(Iconst4, Ireturn), Int(4)},
		{"()I", code(Iconst5, Ireturn), Int(5)},
		{"()J", code(Lconst0, Lreturn), Long(0)},
		{"()J", code(Lconst1, Lreturn), Long(1)},
		{"()F", code(Fconst0, Freturn), Float(0)},
		{"()F", code(Fconst1, Freturn), Float(1)},
		{"()F", code(Fconst2, Freturn), Float(2)},
		{"()D", code(Dconst0, Dreturn), Double(0)},
		{"()D", code(Dconst1, Dreturn), Double(1)},
		{"()I", code(Bipush, 0x80, Ireturn), Int(-128)},
		{"()I", code(Sipush, w(-32768), Ireturn), Int(-32768)},
		{"()I", func(b *classBuilder) []byte { return bc(Ldc, int(b.integer(-123456)), Ireturn) }, Int(-123456)},
		{"()F", func(b *classBuilder) []byte { return bc(Ldc, int(b.float(2.5)), Freturn) }, Float(2.5)},
		{"()I", func(b *classBuilder) []byte { return bc(LdcW, w(int(b.integer(99999))), Ireturn) }, Int(99999)},
		{"()J", func(b *classBuilder) []byte { return bc(Ldc2W, w(int(b.long(math.MinInt64))), Lreturn) }, Long(math.MinInt64)},
		{"()D", func(b *classBuilder) []byte { return bc(Ldc2W, w(int(b.double(-0.25))), Dreturn) }, Double(-0.25)},
	} {
		v, _, err := method{desc: c.desc, code: c.code}.run(t)
		if err != nil {
			t.Fatal(err)
		}
		if v != c.want {
			t.Errorf("%s %x: got %#x, want %#x", c.desc, c.code(newClass("X", "")), v.n, c.want.n)
		}
	}
	// ldc of a string gives the same interned object each time, and the
	// same as String.intern.
	v, _, err := method{desc: "()Z", code: func(b *classBuilder) []byte {
		s := b.str("héllo")
		return bc(Ldc, int(s), Ldc, int(s), IfAcmpne, w(5), Iconst1, Ireturn, Iconst0, Ireturn)
	}}.run(t)
	if err != nil || !v.Bool() {
		t.Errorf("ldc string twice: %v %v", v.Bool(), err)
	}
	v, vm, err := method{desc: "()Ljava/lang/String;", code: func(b *classBuilder) []byte { return bc(LdcW, w(int(b.str("héllo"))), Areturn) }}.run(t)
	if err != nil || vm.GoString(v.Ref()) != "héllo" {
		t.Errorf("ldc_w string: %v %v", v, err)
	}
	// ldc of a class (version 49 and later) gives its Class object.
	v, vm, err = method{desc: "()Ljava/lang/Class;", code: func(b *classBuilder) []byte { return bc(Ldc, int(b.class("[I")), Areturn) }}.run(t)
	if err != nil {
		t.Fatal(err)
	}
	if c := vm.ClassOf(v.Ref()); c == nil || c.Name() != "[I" {
		t.Errorf("ldc class: %v", c)
	}
}

func TestLocals(t *testing.T) {
	type kind struct {
		desc            string
		loads, stores   [4]Opcode
		load, store, rt Opcode
		val             Value
		size            int
	}
	kinds := []kind{
		{"(IIII)I", [4]Opcode{Iload0, Iload1, Iload2, Iload3}, [4]Opcode{Istore0, Istore1, Istore2, Istore3}, Iload, Istore, Ireturn, Int(-9), 1},
		{"(FFFF)F", [4]Opcode{Fload0, Fload1, Fload2, Fload3}, [4]Opcode{Fstore0, Fstore1, Fstore2, Fstore3}, Fload, Fstore, Freturn, Float(-9.5), 1},
		{"(JJ)J", [4]Opcode{Lload0, Lload1, Lload2, Lload3}, [4]Opcode{Lstore0, Lstore1, Lstore2, Lstore3}, Lload, Lstore, Lreturn, Long(-1 << 40), 2},
		{"(DD)D", [4]Opcode{Dload0, Dload1, Dload2, Dload3}, [4]Opcode{Dstore0, Dstore1, Dstore2, Dstore3}, Dload, Dstore, Dreturn, Double(-9.25), 2},
		{"(Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;",
			[4]Opcode{Aload0, Aload1, Aload2, Aload3}, [4]Opcode{Astore0, Astore1, Astore2, Astore3}, Aload, Astore, Areturn, Null, 1},
	}
	for _, k := range kinds {
		for i := range 4 {
			// Store the argument in local i, then load it back three ways:
			// the short form, the indexed form and the wide form.
			for form := range 3 {
				var load []byte
				switch form {
				case 0:
					load = bc(k.loads[i])
				case 1:
					load = bc(k.load, i)
				case 2:
					load = bc(Wide, k.load, w(i))
				}
				m := method{desc: "(" + k.desc[1:2] + ")" + k.desc[len(k.desc)-1:], locals: 6,
					code: code(k.loads[0], k.stores[i], load, k.rt)}
				if k.rt == Areturn {
					m.desc = "(Ljava/lang/Object;)Ljava/lang/Object;"
					m.args = func(th *Thread) []Value { s := mustString(th, "x"); return []Value{Ref(s)} }
				} else {
					m.args = values(k.val)
				}
				v, vm, err := m.run(t)
				if err != nil {
					t.Fatalf("%v %d form %d: %v", k.stores[i], i, form, err)
				}
				if k.rt == Areturn {
					if v.Ref() == nil || vm.GoString(v.Ref()) != "x" {
						t.Errorf("%v %d form %d: got %v", k.stores[i], i, form, v)
					}
				} else if v != k.val {
					t.Errorf("%v %d form %d: got %#x", k.stores[i], i, form, v.n)
				}
			}
		}
		// Indexed and wide stores to a high local.
		for _, store := range [][]byte{bc(k.store, 200), bc(Wide, k.store, w(300))} {
			idx := int(store[1])
			if store[0] == byte(Wide) {
				idx = int(binary.BigEndian.Uint16(store[2:]))
			}
			if k.rt == Areturn {
				continue
			}
			m := method{desc: "(" + k.desc[1:2] + ")" + k.desc[len(k.desc)-1:], locals: 302, args: values(k.val),
				code: code(k.loads[0], store, Wide, k.load, w(idx), k.rt)}
			v, _, err := m.run(t)
			if err != nil {
				t.Fatal(err)
			}
			if v != k.val {
				t.Errorf("%v %d: got %#x", k.store, idx, v.n)
			}
		}
	}
	// iinc, narrow and wide.
	for _, c := range []struct {
		code []byte
		want int32
	}{
		{bc(Iinc, 0, 0x80, Iload0, Ireturn), 1000 - 128},
		{bc(Wide, Iinc, w(0), w(-30000), Iload0, Ireturn), 1000 - 30000},
		{bc(Wide, Iinc, w(0), w(30000), Iload0, Ireturn), 1000 + 30000},
	} {
		v, _, err := method{desc: "(I)I", args: ints(1000), code: code(c.code)}.run(t)
		if err != nil {
			t.Fatal(err)
		}
		if v.Int() != c.want {
			t.Errorf("%x: got %d, want %d", c.code, v.Int(), c.want)
		}
	}
}

func TestArrays(t *testing.T) {
	// Store the argument at index 1 of a new array of each type and load
	// it back: the narrow types truncate on store and extend on load.
	for _, c := range []struct {
		atype       int
		store, load Opcode
		desc        string
		arg, want   Value
		ret         Opcode
	}{
		{4, Bastore, Baload, "(I)I", Int(1), Int(1), Ireturn},
		{5, Castore, Caload, "(I)I", Int(-1), Int(65535), Ireturn},
		{6, Fastore, Faload, "(F)F", Float(1.5), Float(1.5), Freturn},
		{7, Dastore, Daload, "(D)D", Double(-2.5), Double(-2.5), Dreturn},
		{8, Bastore, Baload, "(I)I", Int(200), Int(-56), Ireturn},
		{9, Sastore, Saload, "(I)I", Int(70000), Int(4464), Ireturn},
		{10, Iastore, Iaload, "(I)I", Int(-7), Int(-7), Ireturn},
		{11, Lastore, Laload, "(J)J", Long(1 << 50), Long(1 << 50), Lreturn},
	} {
		load := map[Opcode]Opcode{Ireturn: Iload0, Freturn: Fload0, Dreturn: Dload0, Lreturn: Lload0}[c.ret]
		m := method{desc: c.desc, args: values(c.arg), code: code(Iconst2, Newarray, c.atype, Astore3,
			Aload3, Iconst1, load, c.store, Aload3, Iconst1, c.load, c.ret)}
		v, _, err := m.run(t)
		if err != nil {
			t.Fatalf("newarray %d: %v", c.atype, err)
		}
		if v != c.want {
			t.Errorf("newarray %d: got %#x, want %#x", c.atype, v.n, c.want.n)
		}
		// Default values are zero.
		v, _, err = method{desc: c.desc, args: values(c.arg), code: code(Iconst2, Newarray, c.atype, Iconst0, c.load, c.ret)}.run(t)
		if err != nil || v.n != 0 {
			t.Errorf("newarray %d: default %#x %v", c.atype, v.n, err)
		}
	}
	// anewarray, aastore, aaload and arraylength.
	v, vm, err := method{desc: "(Ljava/lang/Object;)Ljava/lang/Object;", locals: 2,
		args: func(th *Thread) []Value { s := mustString(th, "e"); return []Value{Ref(s)} },
		code: func(b *classBuilder) []byte {
			return bc(Iconst3, Anewarray, w(int(b.class("java/lang/String"))), Astore1, Aload1, Iconst2, Aload0,
				Checkcast, w(int(b.class("java/lang/String"))), Aastore, Aload1, Aload1, Arraylength, Iconst1, Isub, Aaload, Areturn)
		}}.run(t)
	if err != nil || vm.GoString(v.Ref()) != "e" {
		t.Errorf("anewarray: %v %v", v, err)
	}
	// multianewarray with fewer dimensions than the type.
	v, _, err = method{desc: "()Ljava/lang/Object;", code: func(b *classBuilder) []byte {
		return bc(Iconst2, Iconst3, Multianewarray, w(int(b.class("[[[J"))), 2, Areturn)
	}}.run(t)
	if err != nil {
		t.Fatal(err)
	}
	outer := v.Ref()
	if outer.Class().Name() != "[[[J" || outer.Len() != 2 {
		t.Fatalf("multianewarray: %v %d", outer.Class(), outer.Len())
	}
	inner := outer.Refs()[1]
	if inner.Class().Name() != "[[J" || inner.Len() != 3 || inner.Refs()[2] != nil {
		t.Errorf("multianewarray inner: %v %d", inner.Class(), inner.Len())
	}

	// The exceptions of array instructions.
	for _, c := range []struct {
		name string
		m    method
		ex   string
	}{
		{"iaload null", method{desc: "()I", code: code(AconstNull, Iconst0, Iaload, Ireturn)}, "java/lang/NullPointerException"},
		{"iastore null", method{desc: "()V", code: code(AconstNull, Iconst0, Iconst0, Iastore, Return)}, "java/lang/NullPointerException"},
		{"arraylength null", method{desc: "()I", code: code(AconstNull, Arraylength, Ireturn)}, "java/lang/NullPointerException"},
		{"iaload -1", method{desc: "()I", code: code(Iconst1, Newarray, 10, IconstM1, Iaload, Ireturn)}, "java/lang/ArrayIndexOutOfBoundsException"},
		{"laload 1", method{desc: "()J", code: code(Iconst1, Newarray, 11, Iconst1, Laload, Lreturn)}, "java/lang/ArrayIndexOutOfBoundsException"},
		{"newarray -1", method{desc: "()V", code: code(IconstM1, Newarray, 10, Return)}, "java/lang/NegativeArraySizeException"},
		{"anewarray -1", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(IconstM1, Anewarray, w(int(b.class("java/lang/Object"))), Return)
		}}, "java/lang/NegativeArraySizeException"},
		{"multianewarray -1", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Iconst1, IconstM1, Multianewarray, w(int(b.class("[[I"))), 2, Return)
		}}, "java/lang/NegativeArraySizeException"},
		{"aastore wrong type", method{desc: "()V", code: func(b *classBuilder) []byte {
			return bc(Iconst1, Anewarray, w(int(b.class("java/lang/String"))), Iconst0, Iconst0, Newarray, 10, Aastore, Return)
		}}, "java/lang/ArrayStoreException"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := c.m.run(t)
			wantException(t, err, c.ex)
		})
	}
}

func TestFieldsAndObjects(t *testing.T) {
	// Static fields of each kind round-trip.
	for _, c := range []struct {
		name, desc string
		load, ret  Opcode
		val        Value
	}{
		{"si", "I", Iload0, Ireturn, Int(-5)},
		{"sl", "J", Lload0, Lreturn, Long(-5 << 40)},
		{"sf", "F", Fload0, Freturn, Float(0.75)},
		{"sd", "D", Dload0, Dreturn, Double(0.125)},
	} {
		v, _, err := method{desc: "(" + c.desc + ")" + c.desc, args: values(c.val), code: func(b *classBuilder) []byte {
			f := b.fieldRef("T", c.name, c.desc)
			return bc(c.load, Putstatic, w(int(f)), Getstatic, w(int(f)), c.ret)
		}}.run(t)
		if err != nil || v != c.val {
			t.Errorf("static %s: %#x %v", c.name, v.n, err)
		}
	}
	// new, invokespecial <init>, putfield and getfield.
	v, _, err := method{desc: "(J)J", locals: 3, args: values(Long(77)), code: func(b *classBuilder) []byte {
		cls := b.class("T")
		fl := b.fieldRef("T", "fl", "J")
		return bc(New, w(int(cls)), Dup, Invokespecial, w(int(b.methodRef("T", "<init>", "()V"))), Astore2,
			Aload2, Lload0, Putfield, w(int(fl)), Aload2, Getfield, w(int(fl)), Lreturn)
	}}.run(t)
	if err != nil || v.Long() != 77 {
		t.Errorf("getfield: %d %v", v.Long(), err)
	}
	// getfield of null.
	_, _, err = method{desc: "()I", code: func(b *classBuilder) []byte {
		return bc(AconstNull, Getfield, w(int(b.fieldRef("T", "fi", "I"))), Ireturn)
	}}.run(t)
	wantException(t, err, "java/lang/NullPointerException")

	// checkcast and instanceof on a String argument.
	str := func(th *Thread) []Value { s := mustString(th, "s"); return []Value{Ref(s)} }
	for _, c := range []struct {
		class string
		want  bool
	}{
		{"java/lang/String", true}, {"java/lang/Object", true}, {"java/lang/CharSequence", true},
		{"java/lang/Comparable", true}, {"java/lang/Integer", false}, {"[Ljava/lang/String;", false},
	} {
		v, _, err := method{desc: "(Ljava/lang/Object;)I", args: str, code: func(b *classBuilder) []byte {
			return bc(Aload0, Instanceof, w(int(b.class(c.class))), Ireturn)
		}}.run(t)
		if err != nil || v.Bool() != c.want {
			t.Errorf("instanceof %s: %v %v", c.class, v.Bool(), err)
		}
		_, _, err = method{desc: "(Ljava/lang/Object;)V", args: str, code: func(b *classBuilder) []byte {
			return bc(Aload0, Checkcast, w(int(b.class(c.class))), Pop, Return)
		}}.run(t)
		if c.want && err != nil {
			t.Errorf("checkcast %s: %v", c.class, err)
		} else if !c.want {
			wantException(t, err, "java/lang/ClassCastException")
		}
	}
	// null passes checkcast and is not an instance of anything.
	v, _, err = method{desc: "()I", code: func(b *classBuilder) []byte {
		c := b.class("java/lang/Integer")
		return bc(AconstNull, Checkcast, w(int(c)), Instanceof, w(int(c)), Ireturn)
	}}.run(t)
	if err != nil || v.Int() != 0 {
		t.Errorf("null instanceof: %d %v", v.Int(), err)
	}
}

func TestInvoke(t *testing.T) {
	str := func(th *Thread) []Value { s := mustString(th, "four"); return []Value{Ref(s)} }
	for _, c := range []struct {
		name string
		m    method
		want int32
	}{
		{"invokestatic", method{desc: "(II)I", args: ints(40, 2), code: func(b *classBuilder) []byte {
			return bc(Iload0, Iload1, Invokestatic, w(int(b.methodRef("T", "add", "(II)I"))), Ireturn)
		}}, 42},
		{"invokevirtual", method{desc: "(Ljava/lang/String;)I", args: str, code: func(b *classBuilder) []byte {
			return bc(Aload0, Invokevirtual, w(int(b.methodRef("java/lang/String", "length", "()I"))), Ireturn)
		}}, 4},
		{"invokeinterface charAt", method{desc: "(Ljava/lang/String;)I", args: str, code: func(b *classBuilder) []byte {
			return bc(Aload0, Iconst1, Invokeinterface, w(int(b.ref(TagInterfaceMethodref, "java/lang/CharSequence", "charAt", "(I)C"))), 2, 0, Ireturn)
		}}, 'o'},
		{"invokespecial private", method{desc: "()I", locals: 1, code: func(b *classBuilder) []byte {
			return bc(New, w(int(b.class("T"))), Dup, Invokespecial, w(int(b.methodRef("T", "<init>", "()V"))),
				Invokespecial, w(int(b.methodRef("T", "priv", "()I"))), Ireturn)
		}}, 5},
		{"invokevirtual Object method on array", method{desc: "()I", code: func(b *classBuilder) []byte {
			return bc(Iconst3, Newarray, 10, Dup, Invokevirtual, w(int(b.methodRef("java/lang/Object", "equals", "(Ljava/lang/Object;)Z"))), Ireturn)
		}}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, _, err := c.m.run(t)
			if err != nil {
				t.Fatal(err)
			}
			if v.Int() != c.want {
				t.Errorf("got %d, want %d", v.Int(), c.want)
			}
		})
	}
	// invokevirtual on null.
	_, _, err := method{desc: "()I", code: func(b *classBuilder) []byte {
		return bc(AconstNull, Invokevirtual, w(int(b.methodRef("java/lang/String", "length", "()I"))), Ireturn)
	}}.run(t)
	wantException(t, err, "java/lang/NullPointerException")
	// A missing method is a NoSuchMethodError when the call is made.
	_, _, err = method{desc: "()I", code: func(b *classBuilder) []byte {
		return bc(Invokestatic, w(int(b.methodRef("T", "missing", "()I"))), Ireturn)
	}}.run(t)
	wantException(t, err, "java/lang/NoSuchMethodError")
	// A missing class is a NoClassDefFoundError.
	_, _, err = method{desc: "()V", code: func(b *classBuilder) []byte {
		return bc(New, w(int(b.class("does/not/Exist"))), Return)
	}}.run(t)
	wantException(t, err, "java/lang/NoClassDefFoundError")
	// new of an interface or abstract class is an InstantiationError.
	_, _, err = method{desc: "()V", code: func(b *classBuilder) []byte {
		return bc(New, w(int(b.class("java/lang/Number"))), Return)
	}}.run(t)
	wantException(t, err, "java/lang/InstantiationError")
}

func TestThrowAndCatch(t *testing.T) {
	newEx := func(b *classBuilder, class string) []byte {
		return bc(New, w(int(b.class(class))), Dup, Invokespecial, w(int(b.methodRef(class, "<init>", "()V"))))
	}
	// Uncaught: the exception reaches the caller.
	_, _, err := method{desc: "()V", code: func(b *classBuilder) []byte {
		return bc(newEx(b, "java/lang/IllegalStateException"), Athrow)
	}}.run(t)
	wantException(t, err, "java/lang/IllegalStateException")
	// athrow of null throws NullPointerException.
	_, _, err = method{desc: "()V", code: code(AconstNull, Athrow)}.run(t)
	wantException(t, err, "java/lang/NullPointerException")

	// Caught by a handler for a superclass; the handler sees the exception
	// alone on the stack.
	m := method{desc: "()I", code: func(b *classBuilder) []byte {
		// 0 iconst_1; 1 iconst_2; 2 new; 5 dup; 6 invokespecial; 9 athrow;
		// 10 the handler: pop; bipush 7; ireturn
		c := bc(Iconst1, Iconst2, newEx(b, "java/lang/IllegalStateException"), Athrow)
		return append(c, bc(Pop, Bipush, 7, Ireturn)...)
	}}
	m.handlers = []handler{{0, 10, 10, "java/lang/RuntimeException"}}
	v, _, err := m.run(t)
	if err != nil || v.Int() != 7 {
		t.Errorf("catch: %d %v", v.Int(), err)
	}
	// A handler for an unrelated class does not catch; a catch-all does.
	m.handlers = []handler{{0, 10, 10, "java/lang/Error"}}
	_, _, err = m.run(t)
	wantException(t, err, "java/lang/IllegalStateException")
	m.handlers = []handler{{0, 10, 10, "java/lang/Error"}, {0, 10, 10, ""}}
	if v, _, err := m.run(t); err != nil || v.Int() != 7 {
		t.Errorf("catch-all: %d %v", v.Int(), err)
	}
	// Exceptions thrown by the VM are caught too: idiv by zero.
	m = method{desc: "(I)I", args: ints(0), code: code(Iconst1, Iload0, Idiv, Ireturn, Pop, Bipush, 9, Ireturn)}
	m.handlers = []handler{{0, 3, 4, "java/lang/ArithmeticException"}}
	if v, _, err := m.run(t); err != nil || v.Int() != 9 {
		t.Errorf("catch idiv: %d %v", v.Int(), err)
	}
}

func TestMonitors(t *testing.T) {
	str := func(th *Thread) []Value { s := mustString(th, "lock"); return []Value{Ref(s)} }
	// Nested enter and exit.
	v, _, err := method{desc: "(Ljava/lang/Object;)I", args: str,
		code: code(Aload0, Monitorenter, Aload0, Monitorenter, Aload0, Monitorexit, Aload0, Monitorexit, Iconst1, Ireturn)}.run(t)
	if err != nil || v.Int() != 1 {
		t.Errorf("monitors: %v", err)
	}
	_, _, err = method{desc: "()V", code: code(AconstNull, Monitorenter, Return)}.run(t)
	wantException(t, err, "java/lang/NullPointerException")
	_, _, err = method{desc: "(Ljava/lang/Object;)V", args: str, code: code(Aload0, Monitorexit, Return)}.run(t)
	wantException(t, err, "java/lang/IllegalMonitorStateException")
	// Returning while holding a monitor entered by monitorenter is an
	// IllegalMonitorStateException (structured locking).
	_, _, err = method{desc: "(Ljava/lang/Object;)V", args: str, code: code(Aload0, Monitorenter, Return)}.run(t)
	wantException(t, err, "java/lang/IllegalMonitorStateException")
}

func TestSubroutines(t *testing.T) {
	for _, c := range []struct {
		name string
		code []byte
	}{
		// 0 jsr 5; 3 iload_0; 4 ireturn; 5 astore_1; 6 iinc 0 10; 9 ret 1
		{"jsr", bc(Jsr, w(5), Iload0, Ireturn, Astore1, Iinc, 0, 10, Ret, 1)},
		// 0 jsr_w 7; 5 iload_0; 6 ireturn; 7 astore_1; 8 iinc 0 10; 11 ret 1
		{"jsr_w", bc(JsrW, dw(7), Iload0, Ireturn, Astore1, Iinc, 0, 10, Ret, 1)},
		// 0 jsr 5; 3 iload_0; 4 ireturn; 5 wide astore 1; 9 iinc 0 10; 12 wide ret 1
		{"wide ret", bc(Jsr, w(5), Iload0, Ireturn, Wide, Astore, w(1), Iinc, 0, 10, Wide, Ret, w(1))},
		// A subroutine called twice: 0 jsr 8; 3 jsr 5; 6 iload_0; 7 ireturn;
		// 8 astore_1; 9 iinc 0 10; 12 ret 1
		{"twice", bc(Jsr, w(8), Jsr, w(5), Iload0, Ireturn, Astore1, Iinc, 0, 5, Ret, 1)},
	} {
		// Version 50 forbids jsr and ret in type checking; as in HotSpot,
		// type inference accepts them instead.
		for _, major := range []uint16{45, 49, 50} {
			v, _, err := method{major: major, desc: "(I)I", args: ints(1), code: code(c.code)}.run(t)
			if err != nil {
				t.Fatalf("%s %d: %v", c.name, major, err)
			}
			if v.Int() != 11 {
				t.Errorf("%s %d: got %d", c.name, major, v.Int())
			}
		}
	}
}

func TestReturns(t *testing.T) {
	_, _, err := method{desc: "()V", code: code(Return)}.run(t)
	if err != nil {
		t.Error(err)
	}
	// A void method leaves nothing; the caller's stack is intact.
	v, _, err := method{desc: "()I", code: func(b *classBuilder) []byte {
		return bc(Bipush, 6, Invokestatic, w(int(b.methodRef("java/lang/Thread", "yield", "()V"))), Ireturn)
	}}.run(t)
	if err != nil || v.Int() != 6 {
		t.Errorf("void call: %d %v", v.Int(), err)
	}
}
