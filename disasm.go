// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Disassemble writes a listing of the class file in the format of the JDK's
// "javap -c -p": the class declaration, every field and method, and the
// bytecode and exception table of each method.
func (cf *ClassFile) Disassemble(w io.Writer) error {
	d := &disassembler{cf: cf, w: bufio.NewWriter(w)}
	d.class()
	if d.err != nil {
		return d.err
	}
	return d.w.Flush()
}

type disassembler struct {
	cf  *ClassFile
	w   *bufio.Writer
	err error
}

func (d *disassembler) printf(format string, args ...any) {
	if _, err := fmt.Fprintf(d.w, format, args...); err != nil && d.err == nil {
		d.err = err
	}
}

func javaName(internal string) string { return strings.ReplaceAll(internal, "/", ".") }

func modifiers(a AccessFlags, list []AccessFlags, names []string) string {
	var sb strings.Builder
	for i, f := range list {
		if a.Has(f) {
			sb.WriteString(names[i])
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}

var (
	classModList  = []AccessFlags{AccPublic, AccFinal, AccAbstract}
	classModNames = []string{"public", "final", "abstract"}
	fieldModList  = []AccessFlags{AccPublic, AccPrivate, AccProtected, AccStatic, AccFinal, AccVolatile, AccTransient}
	fieldModNames = []string{"public", "private", "protected", "static", "final", "volatile", "transient"}
	methodModList = []AccessFlags{AccPublic, AccPrivate, AccProtected, AccStatic, AccFinal,
		AccSynchronized, AccNative, AccAbstract, AccStrict}
	methodModNames = []string{"public", "private", "protected", "static", "final",
		"synchronized", "native", "abstract", "strictfp"}
)

func (d *disassembler) class() {
	cf := d.cf
	if cf.SourceFile != "" {
		d.printf("Compiled from \"%s\"\n", cf.SourceFile)
	}
	flags := cf.AccessFlags
	isInterface := flags.Has(AccInterface)
	if isInterface {
		flags &^= AccAbstract
	}
	d.printf("%s", modifiers(flags, classModList, classModNames))
	if isInterface {
		d.printf("interface ")
	} else {
		d.printf("class ")
	}
	d.printf("%s", javaName(cf.ThisClass))
	sig, err := parseClassSignature(cf.Signature)
	if cf.Signature == "" || err != nil {
		if !isInterface && cf.SuperClass != "" && cf.SuperClass != "java/lang/Object" {
			d.printf(" extends %s", javaName(cf.SuperClass))
		}
		for i, in := range cf.Interfaces {
			switch {
			case i > 0:
				d.printf(",")
			case isInterface:
				d.printf(" extends ")
			default:
				d.printf(" implements ")
			}
			d.printf("%s", javaName(in))
		}
	} else {
		d.printf("%s", sig.typeParams)
		if isInterface {
			if len(sig.interfaces) > 0 {
				d.printf(" extends %s", strings.Join(sig.interfaces, ", "))
			}
		} else {
			if sig.super != "" {
				d.printf(" extends %s", sig.super)
			}
			if len(sig.interfaces) > 0 {
				d.printf(" implements %s", strings.Join(sig.interfaces, ", "))
			}
		}
	}
	d.printf(" {\n")
	first := true
	sep := func() {
		if !first {
			d.printf("\n")
		}
		first = false
	}
	for _, f := range cf.Fields {
		sep()
		d.field(f)
	}
	for _, m := range cf.Methods {
		sep()
		d.method(m)
	}
	d.printf("}\n")
}

func (d *disassembler) field(f *FieldInfo) {
	typ := FieldType(f.Descriptor).JavaName()
	if f.Signature != "" {
		if t, err := parseFieldSignature(f.Signature); err == nil {
			typ = t
		}
	}
	d.printf("  %s%s %s;\n", modifiers(f.AccessFlags, fieldModList, fieldModNames), typ, f.Name)
}

func (d *disassembler) method(m *MethodInfo) {
	md, err := ParseMethodDescriptor(m.Descriptor)
	if err != nil {
		// ParseClassFile checked it, but the ClassFile may have been changed.
		d.printf("  %s%s;\n", m.Name, m.Descriptor)
		return
	}
	var params []string
	for _, p := range md.Params {
		params = append(params, p.JavaName())
	}
	ret := md.Return.JavaName()
	var typeParams string
	throws := make([]string, len(m.Exceptions))
	for i, e := range m.Exceptions {
		throws[i] = javaName(e)
	}
	if m.Signature != "" {
		if ms, err := parseMethodSignature(m.Signature); err == nil {
			typeParams, params, ret = ms.typeParams, ms.params, ms.ret
			if typeParams != "" {
				typeParams += " "
			}
			if len(ms.throws) > 0 && m.Exceptions != nil {
				throws = ms.throws
			}
		}
	}
	list := strings.Join(params, ", ")
	if m.AccessFlags.Has(AccVarargs) {
		if i := strings.LastIndex(list, "[]"); i > 0 {
			list = list[:i] + "..." + list[i+2:]
		}
	}
	d.printf("  %s%s", modifiers(m.AccessFlags, methodModList, methodModNames), typeParams)
	switch m.Name {
	case "<init>":
		d.printf("%s(%s)", javaName(d.cf.ThisClass), list)
	case "<clinit>":
		d.printf("{}")
	default:
		d.printf("%s %s(%s)", ret, m.Name, list)
	}
	if m.Exceptions != nil {
		d.printf(" throws %s", strings.Join(throws, ", "))
	}
	d.printf(";\n")
	if m.Code != nil {
		d.code(m.Code)
	}
}

func (d *disassembler) code(c *Code) {
	d.printf("    Code:\n")
	for ins, err := range Instructions(c.Bytecode, d.cf.Major) {
		if err != nil {
			d.printf("    error: %v\n", err)
			break
		}
		d.printf("    %s\n", d.instruction(ins))
	}
	if len(c.ExceptionTable) > 0 {
		d.printf("    Exception table:\n")
		d.printf("       from    to  target type\n")
		for _, h := range c.ExceptionTable {
			d.printf("       %5d %5d %5d   ", h.StartPC, h.EndPC, h.HandlerPC)
			if h.CatchType == "" {
				d.printf("any\n")
			} else {
				d.printf("Class %s\n", javapName(h.CatchType))
			}
		}
	}
}

// instruction formats one instruction as javap does, without the leading
// indentation.
func (d *disassembler) instruction(ins Instruction) string {
	name := ins.Op.String()
	if ins.Wide {
		name += "_w"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%4d: %-13s ", ins.PC, name)
	switch ins.Op {
	case Ldc, LdcW, Ldc2W, Getstatic, Putstatic, Getfield, Putfield, Invokevirtual, Invokespecial,
		Invokestatic, New, Anewarray, Checkcast, Instanceof:
		fmt.Fprintf(&sb, "#%d", ins.Index)
		d.comment(&sb, ins.Index)
	case Invokeinterface, Multianewarray:
		fmt.Fprintf(&sb, "#%d,  %d", ins.Index, ins.Const)
		d.comment(&sb, ins.Index)
	case Newarray:
		sb.WriteString(" " + arrayTypeName(ins.Const))
	case Bipush, Sipush:
		sb.WriteString(strconv.Itoa(int(ins.Const)))
	case Iinc:
		fmt.Fprintf(&sb, "%d, %d", ins.Index, ins.Const)
	case Tableswitch, Lookupswitch:
		if ins.Op == Tableswitch {
			fmt.Fprintf(&sb, "{ // %d to %d", ins.Keys[0], ins.Keys[len(ins.Keys)-1])
		} else {
			fmt.Fprintf(&sb, "{ // %d", len(ins.Keys))
		}
		const indent = "          "
		for i, k := range ins.Keys {
			fmt.Fprintf(&sb, "\n%s%12d: %d", indent, k, ins.Targets[i])
		}
		fmt.Fprintf(&sb, "\n%s     default: %d\n%s}", indent, ins.Target, indent)
	default:
		switch opcodeFormats[ins.Op] {
		case fmtLocal:
			sb.WriteString(strconv.Itoa(ins.Index))
		case fmtBranch2, fmtBranch4:
			sb.WriteString(strconv.Itoa(ins.Target))
		}
	}
	return strings.TrimRight(sb.String(), " ")
}

// comment appends the constant-pool entry as javap describes it, starting
// at its comment column.
func (d *disassembler) comment(sb *strings.Builder, index int) {
	const column = 40
	pad := column - sb.Len()
	if pad < 1 {
		pad = 1
	}
	sb.WriteString(strings.Repeat(" ", pad))
	sb.WriteString("// ")
	sb.WriteString(d.constant(uint16(index)))
}

func arrayTypeName(t int32) string {
	names := []string{4: "boolean", "char", "float", "double", "byte", "short", "int", "long"}
	if t >= 4 && int(t) < len(names) {
		return names[t]
	}
	return fmt.Sprintf("<unknown type %d>", t)
}

// constant describes a constant-pool entry as javap does in comments.
func (d *disassembler) constant(i uint16) string {
	cp := d.cf.ConstantPool
	if i == 0 || int(i) >= len(cp) {
		return fmt.Sprintf("<invalid index %d>", i)
	}
	c := cp[i]
	switch c.Tag {
	case TagInteger:
		return "int " + strconv.Itoa(int(c.Int()))
	case TagFloat:
		return "float " + javaFloat(c.Float()) + "f"
	case TagLong:
		return "long " + strconv.FormatInt(c.Long(), 10) + "l"
	case TagDouble:
		return "double " + javaDouble(c.Double()) + "d"
	case TagString:
		s, err := cp.Utf8(c.Index1)
		if err != nil {
			return err.Error()
		}
		return "String " + javapEscape(s)
	case TagClass:
		s, err := cp.Utf8(c.Index1)
		if err != nil {
			return err.Error()
		}
		return "class " + javapName(s)
	case TagFieldref, TagMethodref, TagInterfaceMethodref:
		kind := map[ConstantTag]string{TagFieldref: "Field", TagMethodref: "Method", TagInterfaceMethodref: "InterfaceMethod"}[c.Tag]
		r, err := cp.MemberRef(i, c.Tag)
		if err != nil {
			return err.Error()
		}
		ref := javapName(r.Name) + ":" + r.Descriptor
		if c.Index1 != d.cf.thisIndex {
			ref = javapName(r.Class) + "." + ref
		}
		return kind + " " + ref
	}
	return c.Tag.String()
}

// javapEscape escapes a string constant as javap does.
func javapEscape(s string) string {
	return strings.NewReplacer("\t", `\t`, "\n", `\n`, "\r", `\r`, `"`, `\"`).Replace(s)
}

// javapName quotes a name that is not made of Java identifiers separated by
// slashes, as javap does.
func javapName(s string) string {
	if s == "" {
		return `""`
	}
	prev := '/'
	for _, c := range s {
		if prev == '/' && !javaIdentifierStart(c) || c != '/' && !javaIdentifierPart(c) {
			return `"` + javapEscape(s) + `"`
		}
		prev = c
	}
	return s
}

// javaIdentifierStart is Java's Character.isJavaIdentifierStart.
func javaIdentifierStart(c rune) bool {
	return unicode.In(c, unicode.L, unicode.Nl, unicode.Sc, unicode.Pc)
}

// javaIdentifierPart is Java's Character.isJavaIdentifierPart.
func javaIdentifierPart(c rune) bool {
	return javaIdentifierStart(c) || unicode.In(c, unicode.Nd, unicode.Mn, unicode.Mc, unicode.Cf) ||
		c <= 8 || c >= 0xe && c <= 0x1b || c >= 0x7f && c <= 0x9f
}

// javaDouble formats a double as Java's Double.toString does.
func javaDouble(v float64) string { return javaFloatString(v, 64) }

// javaFloat formats a float as Java's Float.toString does.
func javaFloat(v float32) string { return javaFloatString(float64(v), 32) }

// javaFloatString formats v as Java's Float.toString and Double.toString do
// since Java 19, which pick the shortest decimal that rounds to v but always
// with at least two significant digits. Earlier releases give the same
// result except for rare values where they printed more digits than needed.
func javaFloatString(v float64, bits int) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		if math.Signbit(v) {
			return "-0.0"
		}
		return "0.0"
	}
	// Shortest digits, as d.ddde±x.
	s := strconv.FormatFloat(v, 'e', -1, bits)
	mant, exp, _ := strings.Cut(s, "e")
	neg := strings.HasPrefix(mant, "-")
	mant = strings.TrimPrefix(mant, "-")
	digits := strings.Replace(mant, ".", "", 1)
	if len(digits) == 1 {
		// Of the decimals with two digits, use the one closest to v.
		s = strconv.FormatFloat(math.Abs(v), 'e', 1, bits)
		mant, exp, _ = strings.Cut(s, "e")
		digits = strings.TrimRight(strings.Replace(mant, ".", "", 1), "0")
		if digits == "" {
			digits = "0"
		}
	}
	e, err := strconv.Atoi(exp)
	if err != nil {
		return s // cannot happen: FormatFloat wrote the exponent
	}
	var sb strings.Builder
	if neg {
		sb.WriteByte('-')
	}
	abs := math.Abs(v)
	if abs >= 1e-3 && abs < 1e7 {
		// Plain notation: the decimal point goes after digit e+1.
		if e >= 0 {
			if len(digits) <= e+1 {
				sb.WriteString(digits + strings.Repeat("0", e+1-len(digits)) + ".0")
			} else {
				sb.WriteString(digits[:e+1] + "." + digits[e+1:])
			}
		} else {
			sb.WriteString("0." + strings.Repeat("0", -e-1) + digits)
		}
		return sb.String()
	}
	sb.WriteString(digits[:1] + ".")
	if len(digits) > 1 {
		sb.WriteString(digits[1:])
	} else {
		sb.WriteByte('0')
	}
	sb.WriteString("E" + strconv.Itoa(e))
	return sb.String()
}
