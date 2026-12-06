// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fixtureClasses returns the paths of every compiled class in testdata.
func fixtureClasses(t testing.TB) []string {
	t.Helper()
	var out []string
	for _, dir := range []string{"testdata/classes", "testdata/classes-old"} {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".class") {
				out = append(out, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(out)
	return out
}

func readClass(t testing.TB, path string) *ClassFile {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cf, err := ParseClassFile(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cf
}

func TestParseFixtures(t *testing.T) {
	for _, path := range fixtureClasses(t) {
		readClass(t, path)
	}
}

func TestParseKitchen(t *testing.T) {
	cf := readClass(t, "testdata/classes/disasm/Kitchen.class")
	if cf.Major != 50 || cf.ThisClass != "disasm/Kitchen" || cf.SuperClass != "java/lang/Object" {
		t.Errorf("header: %d %s %s", cf.Major, cf.ThisClass, cf.SuperClass)
	}
	if !slices.Equal(cf.Interfaces, []string{"java/io/Serializable", "java/lang/Runnable"}) {
		t.Errorf("interfaces %v", cf.Interfaces)
	}
	if cf.SourceFile != "Kitchen.java" || cf.Signature != "<T::Ljava/lang/Comparable<TT;>;>Ljava/lang/Object;Ljava/io/Serializable;Ljava/lang/Runnable;" {
		t.Errorf("source %q signature %q", cf.SourceFile, cf.Signature)
	}
	if len(cf.VisibleAnnotations) != 1 || cf.VisibleAnnotations[0].Type != "Ldisasm/Kitchen$Tag;" {
		t.Fatalf("annotations %+v", cf.VisibleAnnotations)
	}
	elems := map[string]ElementValue{}
	for _, e := range cf.VisibleAnnotations[0].Elements {
		elems[e.Name] = e.Value
	}
	if s, err := cf.ConstantPool.Utf8(elems["name"].Const); err != nil || s != "kitchen" {
		t.Errorf("name element %q %v", s, err)
	}
	if v := elems["values"]; v.Tag != '[' || len(v.Array) != 2 || cf.ConstantPool[v.Array[1].Const].Int() != 2 {
		t.Errorf("values element %+v", v)
	}
	if v := elems["kind"]; v.Tag != 'e' || v.EnumType != "Ldisasm/Kitchen$Kind;" || v.EnumName != "B" {
		t.Errorf("kind element %+v", v)
	}
	if v := elems["type"]; v.Tag != 'c' || v.Class != "Ljava/lang/String;" {
		t.Errorf("type element %+v", v)
	}

	consts := map[string]Constant{}
	for _, f := range cf.Fields {
		if f.ConstantValue != 0 {
			consts[f.Name] = cf.ConstantPool[f.ConstantValue]
		}
	}
	if consts["I"].Int() != 123456 || consts["L"].Long() != 1234567890123 || consts["F"].Float() != 1.5 || consts["D"].Double() != 2.25 {
		t.Errorf("constants %+v", consts)
	}
	if s, err := cf.ConstantPool.Utf8(consts["S"].Index1); err != nil || s != "café \x00 \U0001F600" {
		t.Errorf("string constant %q %v", s, err)
	}

	methods := map[string]*MethodInfo{}
	for _, m := range cf.Methods {
		methods[m.Name] = m
	}
	sw := methods["switches"].Code
	if !sw.HasStackMap || len(sw.StackMap) == 0 || len(sw.LineNumbers) == 0 || len(sw.LocalVariables) == 0 {
		t.Errorf("switches code attributes: stack map %v (%d), lines %d, locals %d",
			sw.HasStackMap, len(sw.StackMap), len(sw.LineNumbers), len(sw.LocalVariables))
	}
	if m := methods["objects"]; !slices.Equal(m.Exceptions, []string{"java/lang/Exception"}) || len(m.Code.ExceptionTable) != 7 {
		t.Errorf("objects: exceptions %v, handlers %d", m.Exceptions, len(m.Code.ExceptionTable))
	}
	if m := methods["nativeMethod"]; m.Code != nil || !m.Deprecated || len(m.VisibleAnnotations) != 1 {
		t.Errorf("nativeMethod: %+v", m)
	}
	if len(cf.InnerClasses) == 0 {
		t.Error("no InnerClasses")
	}

	anon := readClass(t, "testdata/classes/disasm/Kitchen$1.class")
	if em := anon.EnclosingMethod; em == nil || em.Class != "disasm/Kitchen" || em.Name != "anonymous" || em.Descriptor != "()Ljava/lang/Runnable;" {
		t.Errorf("EnclosingMethod %+v", anon.EnclosingMethod)
	}
	tag := readClass(t, "testdata/classes/disasm/Kitchen$Tag.class")
	for _, m := range tag.Methods {
		if m.Name == "nested" && (m.AnnotationDefault == nil || m.AnnotationDefault.Tag != '@') {
			t.Errorf("nested default %+v", m.AnnotationDefault)
		}
	}
}

func TestParseOldVersions(t *testing.T) {
	for v, major := range map[string]uint16{"1.1": 45, "1.2": 46, "1.3": 47, "1.4": 48, "1.5": 49} {
		cf := readClass(t, "testdata/classes-old/"+v+"/disasm/Jsr.class")
		if cf.Major != major {
			t.Errorf("%s: major %d, want %d", v, cf.Major, major)
		}
		var hasJsr bool
		for _, m := range cf.Methods {
			if m.Code == nil {
				continue
			}
			if m.Code.HasStackMap {
				t.Errorf("%s: %s has a stack map", v, m.Name)
			}
			for ins, err := range Instructions(m.Code.Bytecode, cf.Major) {
				if err != nil {
					t.Fatal(err)
				}
				hasJsr = hasJsr || ins.Op == Jsr || ins.Op == Ret
			}
		}
		if !hasJsr {
			t.Errorf("%s: no jsr/ret", v)
		}
	}
}

// TestParseTruncated parses every prefix of every fixture. Each must fail
// with a FormatError, and none may panic.
func TestParseTruncated(t *testing.T) {
	for _, path := range fixtureClasses(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for n := range len(data) {
			_, err := ParseClassFile(data[:n])
			var fe *FormatError
			if !errors.As(err, &fe) {
				t.Fatalf("%s truncated to %d: %v", path, n, err)
			}
		}
	}
}

// TestParseCorrupt changes each byte of a fixture in turn. Most changes
// must be rejected, and none may panic.
func TestParseCorrupt(t *testing.T) {
	data, err := os.ReadFile("testdata/classes/disasm/Kitchen.class")
	if err != nil {
		t.Fatal(err)
	}
	for i := range data {
		for _, x := range []byte{0x01, 0x80, 0xff} {
			b := bytes.Clone(data)
			b[i] ^= x
			ParseClassFile(b) //nolint:errcheck // only checking for panics
		}
	}
}

func TestParseFormatErrors(t *testing.T) {
	code := func(b *classBuilder) []byte { return b.code(1, 1, []byte{byte(Return)}, nil) }
	tests := []struct {
		name  string
		build func(b *classBuilder)
		raw   func([]byte) []byte
		want  string
	}{
		{name: "bad magic", raw: func(d []byte) []byte { d[0] = 0; return d }, want: "magic"},
		{name: "extra bytes", raw: func(d []byte) []byte { return append(d, 0) }, want: "extra bytes"},
		{name: "duplicate field", build: func(b *classBuilder) {
			b.field(0, "x", "I")
			b.field(AccStatic, "x", "I")
		}, want: "duplicate field"},
		{name: "same name, other type", build: func(b *classBuilder) {
			b.field(0, "x", "I")
			b.field(0, "x", "J")
		}},
		{name: "duplicate method", build: func(b *classBuilder) {
			b.method(AccStatic, "m", "()V", code(b))
			b.method(AccStatic, "m", "()V", code(b))
		}, want: "duplicate method"},
		{name: "bad field descriptor", build: func(b *classBuilder) { b.field(0, "x", "Q") }, want: "descriptor"},
		{name: "bad field name", build: func(b *classBuilder) { b.field(0, "a.b", "I") }, want: "field name"},
		{name: "bad method name", build: func(b *classBuilder) { b.method(AccStatic, "a<b", "()V", code(b)) }, want: "method name"},
		{name: "init returns", build: func(b *classBuilder) { b.method(0, "<init>", "()I", code(b)) }, want: "void"},
		{name: "two access flags", build: func(b *classBuilder) { b.field(AccPublic|AccPrivate, "x", "I") }, want: "illegal flags"},
		{name: "final volatile", build: func(b *classBuilder) { b.field(AccFinal|AccVolatile, "x", "I") }, want: "illegal flags"},
		{name: "abstract with code", build: func(b *classBuilder) {
			b.flags |= AccAbstract
			b.method(AccAbstract|AccPublic, "m", "()V", code(b))
		}, want: "has code"},
		{name: "missing code", build: func(b *classBuilder) { b.method(AccStatic, "m", "()V") }, want: "no code"},
		{name: "abstract static", build: func(b *classBuilder) {
			b.flags |= AccAbstract
			b.method(AccAbstract|AccStatic, "m", "()V")
		}, want: "illegal flags"},
		{name: "two Code attributes", build: func(b *classBuilder) { b.method(AccStatic, "m", "()V", code(b), code(b)) }, want: "more than once"},
		{name: "too few locals", build: func(b *classBuilder) {
			b.method(AccStatic, "m", "(JI)V", b.code(0, 2, []byte{byte(Return)}, nil))
		}, want: "too few"},
		{name: "empty code", build: func(b *classBuilder) {
			b.method(AccStatic, "m", "()V", b.code(0, 0, nil, nil))
		}, want: "code length"},
		{name: "handler out of range", build: func(b *classBuilder) {
			b.method(AccStatic, "m", "()V", b.code(0, 0, []byte{byte(Return)}, []handler{{0, 2, 0, ""}}))
		}, want: "exception table"},
		{name: "constant type mismatch", build: func(b *classBuilder) {
			b.field(AccStatic, "x", "I", b.attr("ConstantValue", u2(b.long(1))))
		}, want: "ConstantValue"},
		{name: "constant on instance field ignored", build: func(b *classBuilder) {
			b.field(0, "x", "I", b.attr("ConstantValue", u2(b.long(1))))
		}},
		{name: "attribute too long", build: func(b *classBuilder) {
			b.attrs = append(b.attrs, b.attr("SourceFile", []byte{0, byte(b.utf8("A.java")), 0}))
		}, want: "longer"},
		{name: "unknown attribute", build: func(b *classBuilder) {
			b.attrs = append(b.attrs, b.attr("Whatever", []byte{1, 2, 3}))
		}},
		{name: "StackMapTable ignored before 50", build: func(b *classBuilder) {
			b.major = 49
			b.method(AccStatic, "m", "()V", b.code(0, 0, []byte{byte(Return)}, nil, b.attr("StackMapTable", []byte{9})))
		}},
		{name: "bad StackMapTable", build: func(b *classBuilder) {
			b.method(AccStatic, "m", "()V", b.code(0, 0, []byte{byte(Return)}, nil, b.attr("StackMapTable", []byte{0, 1, 200})))
		}, want: "frame type"},
		{name: "interface not abstract", build: func(b *classBuilder) { b.flags = AccInterface }, want: "interface flags"},
		{name: "old interface repaired", build: func(b *classBuilder) {
			b.major = 45
			b.flags = AccInterface
		}},
		{name: "interface field", build: func(b *classBuilder) {
			b.flags = AccInterface | AccAbstract
			b.field(AccPublic|AccStatic, "x", "I")
		}, want: "interface field"},
		{name: "class constant names array", build: func(b *classBuilder) { b.class("[[Q") }, want: "class name"},
		{name: "methodref to clinit", build: func(b *classBuilder) { b.methodRef("A", "<clinit>", "()V") }, want: "method name"},
		{name: "version too new", build: func(b *classBuilder) { b.major = 51 }, want: "unsupported class file version"},
		{name: "version too old", build: func(b *classBuilder) { b.major = 44 }, want: "unsupported class file version"},
		{name: "final abstract class", build: func(b *classBuilder) { b.flags |= AccFinal | AccAbstract }, want: "class flags"},
		{name: "no superclass", raw: func(d []byte) []byte {
			b := newClass("A", "")
			return b.bytes()
		}, want: "no superclass"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newClass("A", "java/lang/Object")
			if tt.build != nil {
				tt.build(b)
			}
			data := b.bytes()
			if tt.raw != nil {
				data = tt.raw(data)
			}
			_, err := ParseClassFile(data)
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("error %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestLongInLastSlot(t *testing.T) {
	b := newClass("A", "java/lang/Object")
	// Add a Long as the last pool entry without counting its second slot.
	pool := append(bytes.Clone(b.pool), byte(TagLong), 0, 0, 0, 0, 0, 0, 0, 1)
	b.pool = pool
	b.poolCount++
	if _, err := ParseClassFile(b.bytes()); err == nil || !strings.Contains(err.Error(), "last slot") {
		t.Fatalf("got %v", err)
	}
}

func TestConstantPoolAccessors(t *testing.T) {
	b := newClass("A", "java/lang/Object")
	fr := b.fieldRef("A", "f", "J")
	mr := b.methodRef("B", "m", "(I)V")
	s := b.str("hi")
	l := b.long(-7)
	d := b.double(0.5)
	i := b.integer(-3)
	f := b.float(0.25)
	cf, err := ParseClassFile(b.bytes())
	if err != nil {
		t.Fatal(err)
	}
	cp := cf.ConstantPool
	if r, err := cp.MemberRef(fr, TagFieldref); err != nil || r != (MemberRef{"A", "f", "J"}) {
		t.Errorf("field ref %v %v", r, err)
	}
	if r, err := cp.MemberRef(mr, TagMethodref); err != nil || r.String() != "B.m:(I)V" {
		t.Errorf("method ref %v %v", r, err)
	}
	if _, err := cp.MemberRef(mr, TagInterfaceMethodref); err == nil {
		t.Error("method ref read as interface method ref")
	}
	if v, err := cp.String(s); err != nil || v != "hi" {
		t.Errorf("string %q %v", v, err)
	}
	if cp[i].Int() != -3 || cp[f].Float() != 0.25 {
		t.Errorf("int %d float %v", cp[i].Int(), cp[f].Float())
	}
	if cp[l].Long() != -7 || cp[d].Double() != 0.5 || cp.Tag(l+1) != 0 {
		t.Errorf("long %d double %v next %v", cp[l].Long(), cp[d].Double(), cp.Tag(l+1))
	}
	for _, i := range []uint16{0, l + 1, uint16(len(cp)), 0xffff} {
		if _, err := cp.Utf8(i); err == nil {
			t.Errorf("Utf8(%d) did not fail", i)
		}
	}
}

func TestModifiedUTF8(t *testing.T) {
	tests := []struct {
		in   []byte
		want string
		bad  bool
	}{
		{in: []byte("abc"), want: "abc"},
		{in: []byte{0xc0, 0x80}, want: "\x00"},
		{in: []byte{0xc3, 0xa9}, want: "é"},
		{in: []byte{0xe2, 0x82, 0xac}, want: "€"},
		// U+1F600 as a surrogate pair.
		{in: []byte{0xed, 0xa0, 0xbd, 0xed, 0xb8, 0x80}, want: "\U0001F600"},
		// A lone high surrogate, then a lone low one, are kept as WTF-8.
		{in: []byte{0xed, 0xa0, 0xbd, 'x'}, want: "\xed\xa0\xbdx"},
		{in: []byte{0xed, 0xb8, 0x80}, want: "\xed\xb8\x80"},
		{in: []byte{0}, bad: true},
		{in: []byte{0xf0, 0x9f, 0x98, 0x80}, bad: true},
		{in: []byte{0x80}, bad: true},
		{in: []byte{0xc3}, bad: true},
		{in: []byte{0xe2, 0x82}, bad: true},
		{in: []byte{0xe2, 0x02, 0x80}, bad: true},
	}
	for _, tt := range tests {
		got, err := decodeMUTF8(tt.in)
		if tt.bad {
			if err == nil {
				t.Errorf("% x: decoded to %q, want error", tt.in, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("% x: got %q %v, want %q", tt.in, got, err, tt.want)
			continue
		}
		if enc := encodeMUTF8(got); !bytes.Equal(enc, tt.in) {
			t.Errorf("%q: encoded to % x, want % x", got, enc, tt.in)
		}
		if back := utf16ToString(stringToUTF16(got)); back != got {
			t.Errorf("%q: UTF-16 round trip gave %q", got, back)
		}
	}
	if u := stringToUTF16("a\U0001F600\xed\xa0\xbd"); !slices.Equal(u, []uint16{'a', 0xd83d, 0xde00, 0xd83d}) {
		t.Errorf("stringToUTF16: %x", u)
	}
}

func TestDescriptors(t *testing.T) {
	for _, s := range []string{"I", "J", "Z", "[I", "[[Ljava/lang/String;", "La;", "La/b/c$d;", strings.Repeat("[", 255) + "I"} {
		if _, err := ParseFieldType(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"", "V", "L;", "La", "Ljava/lang/String", "[", "II", "La//b;", "La.b;", "L/a;", "La/;",
		"La[b;", strings.Repeat("[", 256) + "I", "Q"} {
		if _, err := ParseFieldType(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
	md, err := ParseMethodDescriptor("(IJ[DLjava/lang/Object;)Ljava/lang/String;")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(md.Params, []FieldType{"I", "J", "[D", "Ljava/lang/Object;"}) || md.Return != "Ljava/lang/String;" || md.ArgSlots() != 5 {
		t.Errorf("%+v slots %d", md, md.ArgSlots())
	}
	for _, s := range []string{"()V", "(I)I", "([[J)[Z"} {
		if _, err := ParseMethodDescriptor(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"", "()", "(V)V", "(I", "I)V", "()VV", "()II", "(L;)V"} {
		if _, err := ParseMethodDescriptor(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
	for typ, want := range map[FieldType]string{"I": "int", "[[Ljava/lang/String;": "java.lang.String[][]", "V": "void", "[Z": "boolean[]"} {
		if got := typ.JavaName(); got != want {
			t.Errorf("%s: %q, want %q", typ, got, want)
		}
	}
	if ClassType("java/lang/String") != "Ljava/lang/String;" || ClassType("[I") != "[I" ||
		FieldType("Ljava/lang/String;").ClassName() != "java/lang/String" || FieldType("[[I").Elem() != "[I" {
		t.Error("ClassType/ClassName/Elem")
	}
}

func TestSignatures(t *testing.T) {
	cs, err := parseClassSignature("<K:Ljava/lang/Object;V::Ljava/lang/Runnable;:Ljava/lang/Cloneable;>Ljava/util/AbstractMap<TK;TV;>;Ljava/util/Map<TK;TV;>;")
	if err != nil {
		t.Fatal(err)
	}
	if cs.typeParams != "<K, V extends java.lang.Runnable & java.lang.Cloneable>" || cs.super != "java.util.AbstractMap<K, V>" ||
		!slices.Equal(cs.interfaces, []string{"java.util.Map<K, V>"}) {
		t.Errorf("%+v", cs)
	}
	ms, err := parseMethodSignature("<T:Ljava/lang/Object;>(Ljava/util/List<*>;[TT;Lp/Outer<TT;>.Inner<-Ljava/lang/Integer;>;)V^TT;^Ljava/io/IOException;")
	if err != nil {
		t.Fatal(err)
	}
	if ms.typeParams != "<T>" || !slices.Equal(ms.params, []string{"java.util.List<?>", "T[]", "p.Outer<T>.Inner<? super java.lang.Integer>"}) ||
		ms.ret != "void" || !slices.Equal(ms.throws, []string{"T", "java.io.IOException"}) {
		t.Errorf("%+v", ms)
	}
	for _, s := range []string{"", "<>Ljava/lang/Object;", "Ljava/lang/Object", "<T>Ljava/lang/Object;", "Lx<>;"} {
		if _, err := parseClassSignature(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func TestJavaFloatString(t *testing.T) {
	tests := []struct {
		v    float64
		f32  bool
		want string
	}{
		{1.5, false, "1.5"}, {100, false, "100.0"}, {0.001, false, "0.001"}, {1e-4, false, "1.0E-4"},
		{1e7, false, "1.0E7"}, {9999999, false, "9999999.0"}, {1e300, false, "1.0E300"}, {-2.5e-5, false, "-2.5E-5"},
		{4.9e-324, false, "4.9E-324"}, {1.7976931348623157e308, false, "1.7976931348623157E308"},
		{0.1, false, "0.1"}, {123.456, false, "123.456"}, {1.0 / 3, false, "0.3333333333333333"},
		{float64(float32(1.4e-45)), true, "1.4E-45"}, {float64(float32(3.4028235e38)), true, "3.4028235E38"},
		{float64(float32(0.1)), true, "0.1"}, {float64(float32(123.456)), true, "123.456"},
		{2e22, false, "2.0E22"}, {math.Copysign(0, -1), false, "-0.0"}, {-1e-3, false, "-0.001"},
	}
	for _, tt := range tests {
		var got string
		if tt.f32 {
			got = javaFloat(float32(tt.v))
		} else {
			got = javaDouble(tt.v)
		}
		if got != tt.want {
			t.Errorf("%v: %q, want %q", tt.v, got, tt.want)
		}
	}
}
