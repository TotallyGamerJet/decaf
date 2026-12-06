// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"fmt"
)

// attributeSince maps the attributes this package decodes to the first
// class-file major version that defines them. In earlier versions, as with
// any unknown attribute, they are kept undecoded and otherwise ignored
// (JVMS §4.7).
var attributeSince = map[string]uint16{
	"ConstantValue":                        45,
	"Code":                                 45,
	"Exceptions":                           45,
	"SourceFile":                           45,
	"LineNumberTable":                      45,
	"LocalVariableTable":                   45,
	"InnerClasses":                         45,
	"Synthetic":                            45,
	"Deprecated":                           45,
	"EnclosingMethod":                      49,
	"Signature":                            49,
	"SourceDebugExtension":                 49,
	"LocalVariableTypeTable":               49,
	"RuntimeVisibleAnnotations":            49,
	"RuntimeInvisibleAnnotations":          49,
	"RuntimeVisibleParameterAnnotations":   49,
	"RuntimeInvisibleParameterAnnotations": 49,
	"AnnotationDefault":                    49,
	"StackMapTable":                        50,
}

// known reports whether the attribute is decoded in the given version.
func knownAttribute(name string, major uint16) bool {
	v, ok := attributeSince[name]
	return ok && major >= v
}

// parseAttributes reads an attributes_count and that many attributes.
func parseAttributes(r *reader, cp ConstantPool) ([]Attribute, error) {
	n := r.count(6)
	if r.err != nil {
		return nil, r.err
	}
	var attrs []Attribute
	for range n {
		nameIdx := r.u2()
		length := r.u4()
		if r.err != nil {
			return nil, r.err
		}
		name, err := cp.Utf8(nameIdx)
		if err != nil {
			return nil, formatErrorf("attribute name: %v", err)
		}
		if int64(length) > int64(r.remaining()) {
			return nil, errTruncated
		}
		attrs = append(attrs, Attribute{Name: name, Data: r.bytes(int(length))})
	}
	return attrs, r.err
}

// once tracks attributes that may appear at most once in one place.
type once map[string]bool

func (o once) check(name string) error {
	if name == "Deprecated" || name == "Synthetic" {
		return nil // harmless when repeated
	}
	if o[name] {
		return errors.New("appears more than once")
	}
	o[name] = true
	return nil
}

func (cf *ClassFile) decodeClassAttribute(a Attribute, seen once) error {
	if !knownAttribute(a.Name, cf.Major) {
		return nil
	}
	if err := seen.check(a.Name); err != nil {
		return err
	}
	r := &reader{b: a.Data}
	cp := cf.ConstantPool
	var err error
	switch a.Name {
	case "SourceFile":
		cf.SourceFile, err = cp.Utf8(r.u2())
	case "Signature":
		cf.Signature, err = cp.Utf8(r.u2())
	case "Deprecated":
		cf.Deprecated = true
	case "Synthetic":
		cf.Synthetic = true
	case "SourceDebugExtension":
		cf.SourceDebugExtension = r.bytes(r.remaining())
	case "InnerClasses":
		cf.InnerClasses, err = parseInnerClasses(r, cp)
	case "EnclosingMethod":
		em := &EnclosingMethod{}
		if em.Class, err = cp.ClassName(r.u2()); err != nil {
			break
		}
		if idx := r.u2(); idx != 0 {
			em.Name, em.Descriptor, err = cp.NameAndType(idx)
		}
		cf.EnclosingMethod = em
	case "RuntimeVisibleAnnotations":
		cf.VisibleAnnotations, err = parseAnnotations(r, cp)
	case "RuntimeInvisibleAnnotations":
		cf.InvisibleAnnotations, err = parseAnnotations(r, cp)
	default:
		return nil // defined, but not for classes
	}
	if err != nil {
		return err
	}
	return r.finish()
}

func (cf *ClassFile) decodeFieldAttribute(f *FieldInfo, a Attribute, seen once) error {
	if !knownAttribute(a.Name, cf.Major) {
		return nil
	}
	if err := seen.check(a.Name); err != nil {
		return err
	}
	r := &reader{b: a.Data}
	cp := cf.ConstantPool
	var err error
	switch a.Name {
	case "ConstantValue":
		f.ConstantValue = r.u2()
		if !f.AccessFlags.Has(AccStatic) {
			// JVMS §4.7.2: ignored on instance fields.
			f.ConstantValue = 0
			break
		}
		want := map[byte]ConstantTag{
			'B': TagInteger, 'C': TagInteger, 'I': TagInteger, 'S': TagInteger, 'Z': TagInteger,
			'F': TagFloat, 'J': TagLong, 'D': TagDouble,
		}[f.Descriptor[0]]
		if f.Descriptor == "Ljava/lang/String;" {
			want = TagString
		}
		if want == 0 {
			return fmt.Errorf("field of type %s cannot have a constant value", f.Descriptor)
		}
		_, err = cp.Entry(f.ConstantValue, want)
	case "Signature":
		f.Signature, err = cp.Utf8(r.u2())
	case "Deprecated":
		f.Deprecated = true
	case "Synthetic":
		f.Synthetic = true
	case "RuntimeVisibleAnnotations":
		f.VisibleAnnotations, err = parseAnnotations(r, cp)
	case "RuntimeInvisibleAnnotations":
		f.InvisibleAnnotations, err = parseAnnotations(r, cp)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return r.finish()
}

func (cf *ClassFile) decodeMethodAttribute(m *MethodInfo, a Attribute, seen once) error {
	if !knownAttribute(a.Name, cf.Major) {
		return nil
	}
	if err := seen.check(a.Name); err != nil {
		return err
	}
	r := &reader{b: a.Data}
	cp := cf.ConstantPool
	var err error
	switch a.Name {
	case "Code":
		m.Code, err = cf.parseCode(r)
	case "Exceptions":
		m.Exceptions = []string{}
		for n := r.count(2); n > 0 && err == nil; n-- {
			var name string
			name, err = cp.ClassName(r.u2())
			m.Exceptions = append(m.Exceptions, name)
		}
	case "Signature":
		m.Signature, err = cp.Utf8(r.u2())
	case "Deprecated":
		m.Deprecated = true
	case "Synthetic":
		m.Synthetic = true
	case "RuntimeVisibleAnnotations":
		m.VisibleAnnotations, err = parseAnnotations(r, cp)
	case "RuntimeInvisibleAnnotations":
		m.InvisibleAnnotations, err = parseAnnotations(r, cp)
	case "RuntimeVisibleParameterAnnotations":
		m.VisibleParameterAnnotations, err = parseParameterAnnotations(r, cp)
	case "RuntimeInvisibleParameterAnnotations":
		m.InvisibleParameterAnnotations, err = parseParameterAnnotations(r, cp)
	case "AnnotationDefault":
		var v ElementValue
		v, err = parseElementValue(r, cp)
		m.AnnotationDefault = &v
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return r.finish()
}

// A Code is the Code attribute of a method (JVMS §4.7.3).
type Code struct {
	MaxStack  uint16
	MaxLocals uint16
	Bytecode  []byte

	ExceptionTable []ExceptionHandler

	LineNumbers        []LineNumber
	LocalVariables     []LocalVariable
	LocalVariableTypes []LocalVariable // Descriptor holds the generic signature

	// StackMap holds the frames of a StackMapTable attribute, and
	// HasStackMap reports whether there was one.
	StackMap    []StackMapFrame
	HasStackMap bool

	Attributes []Attribute
}

// An ExceptionHandler is an entry of a method's exception table.
type ExceptionHandler struct {
	StartPC, EndPC, HandlerPC uint16
	CatchType                 string // binary class name, or "" to catch everything
	CatchTypeIndex            uint16 // the constant-pool Class entry of CatchType, or 0
}

// A LineNumber maps the start of a range of bytecode to a source line.
type LineNumber struct {
	StartPC, Line uint16
}

// A LocalVariable describes a local variable for debuggers.
type LocalVariable struct {
	StartPC, Length uint16
	Name            string
	Descriptor      string
	Index           uint16
}

func (cf *ClassFile) parseCode(r *reader) (*Code, error) {
	cp := cf.ConstantPool
	c := &Code{MaxStack: r.u2(), MaxLocals: r.u2()}
	n := r.u4()
	if r.err != nil {
		return nil, r.err
	}
	if n == 0 || n >= 65536 {
		return nil, fmt.Errorf("code length %d is not between 1 and 65535", n)
	}
	c.Bytecode = r.bytes(int(n))
	for i := r.count(8); i > 0; i-- {
		h := ExceptionHandler{StartPC: r.u2(), EndPC: r.u2(), HandlerPC: r.u2()}
		if t := r.u2(); r.err == nil && t != 0 {
			name, err := cp.ClassName(t)
			if err != nil {
				return nil, fmt.Errorf("exception table: %v", err)
			}
			h.CatchType, h.CatchTypeIndex = name, t
		}
		if r.err == nil && (h.StartPC >= h.EndPC || uint32(h.EndPC) > n || uint32(h.HandlerPC) >= n) {
			return nil, fmt.Errorf("exception table entry [%d, %d) -> %d is out of range", h.StartPC, h.EndPC, h.HandlerPC)
		}
		c.ExceptionTable = append(c.ExceptionTable, h)
	}
	if r.err != nil {
		return nil, r.err
	}
	attrs, err := parseAttributes(r, cp)
	if err != nil {
		return nil, err
	}
	c.Attributes = attrs
	seen := once{}
	for _, a := range attrs {
		if !knownAttribute(a.Name, cf.Major) {
			continue
		}
		ar := &reader{b: a.Data}
		var err error
		switch a.Name {
		case "LineNumberTable":
			for i := ar.count(4); i > 0; i-- {
				ln := LineNumber{StartPC: ar.u2(), Line: ar.u2()}
				if ar.err == nil && uint32(ln.StartPC) >= n {
					err = fmt.Errorf("line number start_pc %d is out of range", ln.StartPC)
					break
				}
				c.LineNumbers = append(c.LineNumbers, ln)
			}
		case "LocalVariableTable", "LocalVariableTypeTable":
			typ := a.Name == "LocalVariableTypeTable"
			for i := ar.count(10); i > 0 && err == nil; i-- {
				var lv LocalVariable
				lv, err = parseLocalVariable(ar, cp, n, c.MaxLocals, typ)
				if typ {
					c.LocalVariableTypes = append(c.LocalVariableTypes, lv)
				} else {
					c.LocalVariables = append(c.LocalVariables, lv)
				}
			}
		case "StackMapTable":
			if err = seen.check(a.Name); err == nil {
				c.HasStackMap = true
				c.StackMap, err = parseStackMapTable(ar, cp)
			}
		default:
			continue
		}
		if err == nil {
			err = ar.finish()
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %v", a.Name, err)
		}
	}
	return c, r.finish()
}

func parseLocalVariable(r *reader, cp ConstantPool, codeLen uint32, maxLocals uint16, generic bool) (LocalVariable, error) {
	lv := LocalVariable{StartPC: r.u2(), Length: r.u2()}
	nameIdx, descIdx := r.u2(), r.u2()
	lv.Index = r.u2()
	if r.err != nil {
		return lv, r.err
	}
	var err error
	if lv.Name, err = cp.Utf8(nameIdx); err != nil {
		return lv, err
	}
	if lv.Descriptor, err = cp.Utf8(descIdx); err != nil {
		return lv, err
	}
	if uint32(lv.StartPC)+uint32(lv.Length) > codeLen {
		return lv, fmt.Errorf("local variable %s covers code past the end", lv.Name)
	}
	if !validUnqualifiedName(lv.Name) {
		return lv, fmt.Errorf("invalid local variable name %q", lv.Name)
	}
	if !generic {
		t, err := ParseFieldType(lv.Descriptor)
		if err != nil {
			return lv, err
		}
		if int(lv.Index)+t.Slots() > int(maxLocals) {
			return lv, fmt.Errorf("local variable %s is outside max_locals", lv.Name)
		}
	}
	return lv, nil
}

// An InnerClass is an entry of the InnerClasses attribute (JVMS §4.7.6).
type InnerClass struct {
	Inner       string // binary name
	Outer       string // binary name, or "" if not a member
	Name        string // simple name, or "" if anonymous
	AccessFlags AccessFlags
}

func parseInnerClasses(r *reader, cp ConstantPool) ([]InnerClass, error) {
	n := r.count(8)
	out := make([]InnerClass, 0, n)
	for range n {
		inner, outer, name := r.u2(), r.u2(), r.u2()
		ic := InnerClass{AccessFlags: AccessFlags(r.u2())}
		if r.err != nil {
			return nil, r.err
		}
		var err error
		if ic.Inner, err = cp.ClassName(inner); err != nil {
			return nil, err
		}
		if outer != 0 {
			if ic.Outer, err = cp.ClassName(outer); err != nil {
				return nil, err
			}
		}
		if name != 0 {
			if ic.Name, err = cp.Utf8(name); err != nil {
				return nil, err
			}
		}
		out = append(out, ic)
	}
	return out, nil
}

// An EnclosingMethod is the EnclosingMethod attribute of a local or anonymous
// class (JVMS §4.7.7).
type EnclosingMethod struct {
	Class      string
	Name       string // "" if the class is not enclosed by a method
	Descriptor string
}

// An Annotation is a Java annotation as stored in the class file (JVMS
// §4.7.16).
type Annotation struct {
	Type     string // field descriptor of the annotation type
	Elements []ElementValuePair
}

// An ElementValuePair is one element of an annotation.
type ElementValuePair struct {
	Name  string
	Value ElementValue
}

// An ElementValue is the value of an annotation element (JVMS §4.7.16.1).
// Tag says which fields are used:
//
//   - 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z', 's': Const is the index of the
//     constant-pool entry holding the value.
//   - 'e': EnumType is the descriptor of the enum and EnumName the constant.
//   - 'c': Class is the return descriptor of the class.
//   - '@': Annotation.
//   - '[': Array.
type ElementValue struct {
	Tag        byte
	Const      uint16
	EnumType   string
	EnumName   string
	Class      string
	Annotation *Annotation
	Array      []ElementValue
}

func parseAnnotations(r *reader, cp ConstantPool) ([]Annotation, error) {
	n := r.count(4)
	out := make([]Annotation, 0, n)
	for range n {
		a, err := parseAnnotation(r, cp)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, r.err
}

func parseParameterAnnotations(r *reader, cp ConstantPool) ([][]Annotation, error) {
	n := int(r.u1())
	out := make([][]Annotation, 0, n)
	for range n {
		a, err := parseAnnotations(r, cp)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, r.err
}

func parseAnnotation(r *reader, cp ConstantPool) (Annotation, error) {
	var a Annotation
	var err error
	if a.Type, err = cp.Utf8(r.u2()); err != nil {
		return a, r.errOr(err)
	}
	if _, err := ParseFieldType(a.Type); err != nil {
		return a, err
	}
	n := r.count(3)
	for range n {
		var p ElementValuePair
		if p.Name, err = cp.Utf8(r.u2()); err != nil {
			return a, r.errOr(err)
		}
		if p.Value, err = parseElementValue(r, cp); err != nil {
			return a, err
		}
		a.Elements = append(a.Elements, p)
	}
	return a, r.err
}

func parseElementValue(r *reader, cp ConstantPool) (ElementValue, error) {
	v := ElementValue{Tag: r.u1()}
	if r.err != nil {
		return v, r.err
	}
	var err error
	switch v.Tag {
	case 'B', 'C', 'I', 'S', 'Z':
		v.Const = r.u2()
		_, err = cp.Entry(v.Const, TagInteger)
	case 'D':
		v.Const = r.u2()
		_, err = cp.Entry(v.Const, TagDouble)
	case 'F':
		v.Const = r.u2()
		_, err = cp.Entry(v.Const, TagFloat)
	case 'J':
		v.Const = r.u2()
		_, err = cp.Entry(v.Const, TagLong)
	case 's':
		v.Const = r.u2()
		_, err = cp.Entry(v.Const, TagUtf8)
	case 'e':
		if v.EnumType, err = cp.Utf8(r.u2()); err == nil {
			v.EnumName, err = cp.Utf8(r.u2())
		}
	case 'c':
		v.Class, err = cp.Utf8(r.u2())
	case '@':
		var a Annotation
		a, err = parseAnnotation(r, cp)
		v.Annotation = &a
	case '[':
		n := r.count(1)
		for range n {
			var e ElementValue
			if e, err = parseElementValue(r, cp); err != nil {
				break
			}
			v.Array = append(v.Array, e)
		}
	default:
		return v, fmt.Errorf("unknown element value tag %q", v.Tag)
	}
	return v, r.errOr(err)
}

// errOr returns the reader's error if it has one, since a read past the end
// makes indexes 0 and the error about them is less useful.
func (r *reader) errOr(err error) error {
	if r.err != nil {
		return r.err
	}
	return err
}

// A VerificationTag is the kind of a verification_type_info (JVMS §4.7.4).
type VerificationTag uint8

// Verification type tags.
const (
	VTTop VerificationTag = iota
	VTInteger
	VTFloat
	VTDouble
	VTLong
	VTNull
	VTUninitializedThis
	VTObject
	VTUninitialized
)

// A VerificationType is a type in a stack map frame. For VTObject, Class
// is the class or array descriptor; for VTUninitialized, Offset is the
// offset of the new instruction that created the object.
type VerificationType struct {
	Tag    VerificationTag
	Class  string
	Offset uint16
}

// A StackMapFrame is one frame of a StackMapTable attribute, as stored.
// Type is the frame_type byte, which says how the frame is built from the
// one before it:
//
//   - 0-63 (same): same locals, empty stack.
//   - 64-127 and 247 (same_locals_1_stack_item): same locals, Stack has
//     one item.
//   - 248-250 (chop): Chop locals removed, empty stack.
//   - 251 (same_frame_extended): same locals, empty stack.
//   - 252-254 (append): Locals are added, empty stack.
//   - 255 (full_frame): Locals and Stack are the whole frame.
type StackMapFrame struct {
	Type        uint8
	OffsetDelta uint16
	Chop        int
	Locals      []VerificationType
	Stack       []VerificationType
}

func parseStackMapTable(r *reader, cp ConstantPool) ([]StackMapFrame, error) {
	n := r.count(1)
	frames := make([]StackMapFrame, 0, n)
	for range n {
		f := StackMapFrame{Type: r.u1()}
		if r.err != nil {
			return nil, r.err
		}
		var err error
		switch t := f.Type; {
		case t < 64:
			f.OffsetDelta = uint16(t)
		case t < 128:
			f.OffsetDelta = uint16(t - 64)
			f.Stack, err = parseVerificationTypes(r, cp, 1)
		case t < 247:
			return nil, fmt.Errorf("reserved frame type %d", t)
		case t == 247:
			f.OffsetDelta = r.u2()
			f.Stack, err = parseVerificationTypes(r, cp, 1)
		case t < 251:
			f.OffsetDelta = r.u2()
			f.Chop = int(251 - t)
		case t == 251:
			f.OffsetDelta = r.u2()
		case t < 255:
			f.OffsetDelta = r.u2()
			f.Locals, err = parseVerificationTypes(r, cp, int(t-251))
		default:
			f.OffsetDelta = r.u2()
			if f.Locals, err = parseVerificationTypes(r, cp, r.count(1)); err == nil {
				f.Stack, err = parseVerificationTypes(r, cp, r.count(1))
			}
		}
		if err != nil {
			return nil, err
		}
		frames = append(frames, f)
	}
	return frames, r.err
}

func parseVerificationTypes(r *reader, cp ConstantPool, n int) ([]VerificationType, error) {
	out := make([]VerificationType, 0, n)
	for range n {
		v := VerificationType{Tag: VerificationTag(r.u1())}
		switch v.Tag {
		case VTTop, VTInteger, VTFloat, VTDouble, VTLong, VTNull, VTUninitializedThis:
		case VTObject:
			name, err := cp.ClassName(r.u2())
			if err != nil {
				return nil, r.errOr(err)
			}
			v.Class = name
		case VTUninitialized:
			v.Offset = r.u2()
		default:
			return nil, r.errOr(fmt.Errorf("unknown verification type tag %d", v.Tag))
		}
		out = append(out, v)
	}
	return out, r.err
}
