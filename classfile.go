// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Class-file versions this package reads (JVMS §4.1). Version 45.3 is the
// first that Java 1.0 and 1.1 wrote; 50.0 is Java 6.
const (
	MinMajorVersion = 45
	MaxMajorVersion = 50
)

// A FormatError reports a class file that does not follow the class-file
// format (JVMS §4.8). The JVM reports it to Java code as a ClassFormatError.
type FormatError struct {
	Msg string
}

func (e *FormatError) Error() string { return "class format error: " + e.Msg }

func formatErrorf(format string, args ...any) error {
	return &FormatError{Msg: fmt.Sprintf(format, args...)}
}

// A VersionError reports a class file whose version this package does not
// support. The JVM reports it to Java code as an UnsupportedClassVersionError.
type VersionError struct {
	Major, Minor uint16
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("unsupported class file version %d.%d", e.Major, e.Minor)
}

// AccessFlags are the access_flags of a class, field, method or inner class.
// The same bit means different things in different places (JVMS §4.1, §4.5,
// §4.6, §4.7.6).
type AccessFlags uint16

// Access flags.
const (
	AccPublic       AccessFlags = 0x0001
	AccPrivate      AccessFlags = 0x0002
	AccProtected    AccessFlags = 0x0004
	AccStatic       AccessFlags = 0x0008
	AccFinal        AccessFlags = 0x0010
	AccSuper        AccessFlags = 0x0020 // classes
	AccSynchronized AccessFlags = 0x0020 // methods
	AccVolatile     AccessFlags = 0x0040 // fields
	AccBridge       AccessFlags = 0x0040 // methods
	AccTransient    AccessFlags = 0x0080 // fields
	AccVarargs      AccessFlags = 0x0080 // methods
	AccNative       AccessFlags = 0x0100
	AccInterface    AccessFlags = 0x0200
	AccAbstract     AccessFlags = 0x0400
	AccStrict       AccessFlags = 0x0800
	AccSynthetic    AccessFlags = 0x1000
	AccAnnotation   AccessFlags = 0x2000
	AccEnum         AccessFlags = 0x4000
)

// Has reports whether all of the flags in f are set.
func (a AccessFlags) Has(f AccessFlags) bool { return a&f == f }

// A ClassFile is a parsed and format-checked class file (JVMS §4.1).
//
// Attributes the JVM defines are decoded into the fields named after them.
// Every attribute, including those decoded and those this package does not
// know, is also kept undecoded in Attributes, in class-file order.
type ClassFile struct {
	Minor, Major uint16
	ConstantPool ConstantPool
	AccessFlags  AccessFlags
	ThisClass    string   // binary name in internal form
	SuperClass   string   // "" only for java/lang/Object
	Interfaces   []string // binary names in internal form
	Fields       []*FieldInfo
	Methods      []*MethodInfo

	SourceFile           string
	Signature            string
	Deprecated           bool
	Synthetic            bool
	SourceDebugExtension []byte
	InnerClasses         []InnerClass
	EnclosingMethod      *EnclosingMethod
	VisibleAnnotations   []Annotation
	InvisibleAnnotations []Annotation
	Attributes           []Attribute

	thisIndex uint16 // constant-pool index of this_class
}

// A FieldInfo is a field of a class file (JVMS §4.5).
type FieldInfo struct {
	AccessFlags AccessFlags
	Name        string
	Descriptor  string

	// ConstantValue is the index of the constant-pool entry holding the
	// initial value of a static field, or 0.
	ConstantValue        uint16
	Signature            string
	Deprecated           bool
	Synthetic            bool
	VisibleAnnotations   []Annotation
	InvisibleAnnotations []Annotation
	Attributes           []Attribute
}

// A MethodInfo is a method of a class file (JVMS §4.6).
type MethodInfo struct {
	AccessFlags AccessFlags
	Name        string
	Descriptor  string

	Code                          *Code    // nil for abstract and native methods
	Exceptions                    []string // checked exceptions the method declares
	Signature                     string
	Deprecated                    bool
	Synthetic                     bool
	VisibleAnnotations            []Annotation
	InvisibleAnnotations          []Annotation
	VisibleParameterAnnotations   [][]Annotation
	InvisibleParameterAnnotations [][]Annotation
	AnnotationDefault             *ElementValue
	Attributes                    []Attribute
}

// An Attribute is an attribute as stored in the class file.
type Attribute struct {
	Name string
	Data []byte
}

// ParseClassFile parses and format-checks a class file.
//
// The returned ClassFile shares no memory with data.
func ParseClassFile(data []byte) (*ClassFile, error) {
	r := &reader{b: data}
	if magic := r.u4(); r.err == nil && magic != 0xcafebabe {
		return nil, formatErrorf("bad magic number %#x", magic)
	}
	cf := &ClassFile{}
	cf.Minor = r.u2()
	cf.Major = r.u2()
	if r.err != nil {
		return nil, r.err
	}
	if cf.Major < MinMajorVersion || cf.Major > MaxMajorVersion {
		return nil, &VersionError{cf.Major, cf.Minor}
	}
	cp, err := parseConstantPool(r, cf.Major)
	if err != nil {
		return nil, err
	}
	if err := cp.check(); err != nil {
		return nil, err
	}
	cf.ConstantPool = cp
	cf.AccessFlags = AccessFlags(r.u2()) & recognizedClassFlags(cf.Major)
	this, super := r.u2(), r.u2()
	if r.err != nil {
		return nil, r.err
	}
	cf.thisIndex = this
	if cf.ThisClass, err = cp.ClassName(this); err != nil {
		return nil, formatErrorf("this_class: %v", err)
	}
	if strings.HasPrefix(cf.ThisClass, "[") {
		return nil, formatErrorf("this_class %q is an array", cf.ThisClass)
	}
	if super != 0 {
		if cf.SuperClass, err = cp.ClassName(super); err != nil {
			return nil, formatErrorf("super_class: %v", err)
		}
		if strings.HasPrefix(cf.SuperClass, "[") {
			return nil, formatErrorf("super_class %q is an array", cf.SuperClass)
		}
	} else if cf.ThisClass != "java/lang/Object" {
		return nil, formatErrorf("%s has no superclass", cf.ThisClass)
	}
	n := r.count(2)
	for range n {
		name, err := cp.ClassName(r.u2())
		if err != nil {
			return nil, formatErrorf("interfaces: %v", err)
		}
		if strings.HasPrefix(name, "[") {
			return nil, formatErrorf("interface %q is an array", name)
		}
		cf.Interfaces = append(cf.Interfaces, name)
	}
	if err := cf.checkClassFlags(); err != nil {
		return nil, err
	}

	n = r.count(8)
	seen := make(map[string]bool)
	for range n {
		f, err := cf.parseField(r)
		if err != nil {
			return nil, err
		}
		key := f.Name + ":" + f.Descriptor
		if seen[key] {
			return nil, formatErrorf("duplicate field %s %s", f.Name, f.Descriptor)
		}
		seen[key] = true
		cf.Fields = append(cf.Fields, f)
	}
	n = r.count(8)
	clear(seen)
	for range n {
		m, err := cf.parseMethod(r)
		if err != nil {
			return nil, err
		}
		key := m.Name + m.Descriptor
		if seen[key] {
			return nil, formatErrorf("duplicate method %s%s", m.Name, m.Descriptor)
		}
		seen[key] = true
		cf.Methods = append(cf.Methods, m)
	}
	attrs, err := parseAttributes(r, cp)
	if err != nil {
		return nil, err
	}
	cf.Attributes = attrs
	seenAttrs := once{}
	for _, a := range attrs {
		if err := cf.decodeClassAttribute(a, seenAttrs); err != nil {
			return nil, formatErrorf("%s attribute of %s: %v", a.Name, cf.ThisClass, err)
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.remaining() != 0 {
		return nil, formatErrorf("%d extra bytes at the end of the class file", r.remaining())
	}
	return cf, nil
}

// recognizedClassFlags returns the class flags defined for a class-file
// version. Other bits are reserved and ignored (JVMS §4.1).
func recognizedClassFlags(major uint16) AccessFlags {
	f := AccPublic | AccFinal | AccSuper | AccInterface | AccAbstract
	if major >= 49 {
		f |= AccSynthetic | AccAnnotation | AccEnum
	}
	return f
}

func (cf *ClassFile) checkClassFlags() error {
	f := cf.AccessFlags
	if f.Has(AccInterface) {
		if !f.Has(AccAbstract) && cf.Major < 49 {
			// Compilers before Java 5 sometimes left ACC_ABSTRACT off
			// interfaces; HotSpot and the reference implementations
			// accept and repair such files.
			f |= AccAbstract
			cf.AccessFlags = f
		}
		if !f.Has(AccAbstract) || f&(AccFinal|AccEnum) != 0 {
			return formatErrorf("illegal interface flags %#04x", uint16(f))
		}
		if cf.SuperClass != "java/lang/Object" {
			return formatErrorf("interface %s has superclass %s", cf.ThisClass, cf.SuperClass)
		}
	} else {
		if f.Has(AccAnnotation) || f.Has(AccFinal|AccAbstract) {
			return formatErrorf("illegal class flags %#04x", uint16(f))
		}
	}
	return nil
}

func (cf *ClassFile) parseField(r *reader) (*FieldInfo, error) {
	cp := cf.ConstantPool
	f := &FieldInfo{AccessFlags: AccessFlags(r.u2())}
	nameIdx, descIdx := r.u2(), r.u2()
	if r.err != nil {
		return nil, r.err
	}
	var err error
	if f.Name, err = cp.Utf8(nameIdx); err != nil {
		return nil, formatErrorf("field name: %v", err)
	}
	if f.Descriptor, err = cp.Utf8(descIdx); err != nil {
		return nil, formatErrorf("field descriptor: %v", err)
	}
	if !validUnqualifiedName(f.Name) {
		return nil, formatErrorf("invalid field name %q", f.Name)
	}
	if _, err := ParseFieldType(f.Descriptor); err != nil {
		return nil, formatErrorf("field %s: %v", f.Name, err)
	}
	if err := cf.checkFieldFlags(f); err != nil {
		return nil, err
	}
	if f.Attributes, err = parseAttributes(r, cp); err != nil {
		return nil, err
	}
	seenAttrs := once{}
	for _, a := range f.Attributes {
		if err := cf.decodeFieldAttribute(f, a, seenAttrs); err != nil {
			return nil, formatErrorf("%s attribute of field %s: %v", a.Name, f.Name, err)
		}
	}
	return f, nil
}

func (cf *ClassFile) checkFieldFlags(f *FieldInfo) error {
	a := f.AccessFlags
	if cf.AccessFlags.Has(AccInterface) {
		if !a.Has(AccPublic|AccStatic|AccFinal) || a&^(AccPublic|AccStatic|AccFinal|AccSynthetic) != 0 {
			return formatErrorf("illegal flags %#04x on interface field %s", uint16(a), f.Name)
		}
		return nil
	}
	if !atMostOneAccess(a) || a.Has(AccFinal|AccVolatile) {
		return formatErrorf("illegal flags %#04x on field %s", uint16(a), f.Name)
	}
	return nil
}

func atMostOneAccess(a AccessFlags) bool {
	n := 0
	for _, f := range []AccessFlags{AccPublic, AccPrivate, AccProtected} {
		if a.Has(f) {
			n++
		}
	}
	return n <= 1
}

func (cf *ClassFile) parseMethod(r *reader) (*MethodInfo, error) {
	cp := cf.ConstantPool
	m := &MethodInfo{AccessFlags: AccessFlags(r.u2())}
	nameIdx, descIdx := r.u2(), r.u2()
	if r.err != nil {
		return nil, r.err
	}
	var err error
	if m.Name, err = cp.Utf8(nameIdx); err != nil {
		return nil, formatErrorf("method name: %v", err)
	}
	if m.Descriptor, err = cp.Utf8(descIdx); err != nil {
		return nil, formatErrorf("method descriptor: %v", err)
	}
	if m.Name != "<init>" && m.Name != "<clinit>" && !validMethodName(m.Name) {
		return nil, formatErrorf("invalid method name %q", m.Name)
	}
	md, err := ParseMethodDescriptor(m.Descriptor)
	if err != nil {
		return nil, formatErrorf("method %s: %v", m.Name, err)
	}
	if (m.Name == "<init>" || m.Name == "<clinit>") && md.Return != "V" {
		return nil, formatErrorf("method %s%s does not return void", m.Name, m.Descriptor)
	}
	if m.Name == "<clinit>" && len(md.Params) != 0 {
		// A method named <clinit> that takes arguments is an ordinary,
		// if unusual, method in old class files and illegal in new ones;
		// either way it is not the class initializer.
		return nil, formatErrorf("<clinit> takes arguments")
	}
	if m.Name == "<clinit>" {
		// JVMS §4.6: other flags of the class initializer are ignored.
		m.AccessFlags = m.AccessFlags&AccStrict | AccStatic
	} else if err := cf.checkMethodFlags(m); err != nil {
		return nil, err
	}
	if slots := md.ArgSlots(); !m.AccessFlags.Has(AccStatic) && slots+1 > 255 || slots > 255 {
		return nil, formatErrorf("method %s%s has more than 255 argument slots", m.Name, m.Descriptor)
	}
	if m.Attributes, err = parseAttributes(r, cp); err != nil {
		return nil, err
	}
	seenAttrs := once{}
	for _, a := range m.Attributes {
		if err := cf.decodeMethodAttribute(m, a, seenAttrs); err != nil {
			return nil, formatErrorf("%s attribute of method %s%s: %v", a.Name, m.Name, m.Descriptor, err)
		}
	}
	hasCode := m.Code != nil
	if wantCode := m.AccessFlags&(AccNative|AccAbstract) == 0; hasCode != wantCode {
		if hasCode {
			return nil, formatErrorf("native or abstract method %s%s has code", m.Name, m.Descriptor)
		}
		return nil, formatErrorf("method %s%s has no code", m.Name, m.Descriptor)
	}
	if hasCode {
		need := md.ArgSlots()
		if !m.AccessFlags.Has(AccStatic) {
			need++
		}
		if int(m.Code.MaxLocals) < need {
			return nil, formatErrorf("method %s%s has %d locals, too few for its arguments", m.Name, m.Descriptor, m.Code.MaxLocals)
		}
	}
	return m, nil
}

func (cf *ClassFile) checkMethodFlags(m *MethodInfo) error {
	a := m.AccessFlags
	bad := func() error {
		return formatErrorf("illegal flags %#04x on method %s%s", uint16(a), m.Name, m.Descriptor)
	}
	if cf.AccessFlags.Has(AccInterface) {
		const allowed = AccPublic | AccAbstract | AccVarargs | AccBridge | AccSynthetic
		if !a.Has(AccPublic|AccAbstract) || a&^allowed != 0 {
			return bad()
		}
		if m.Name == "<init>" {
			return formatErrorf("interface %s has a constructor", cf.ThisClass)
		}
		return nil
	}
	if !atMostOneAccess(a) {
		return bad()
	}
	if m.Name == "<init>" {
		const allowed = AccPublic | AccPrivate | AccProtected | AccVarargs | AccStrict | AccSynthetic
		if a&^allowed != 0 {
			return bad()
		}
		return nil
	}
	if a.Has(AccAbstract) && a&(AccFinal|AccNative|AccPrivate|AccStatic|AccStrict|AccSynchronized) != 0 {
		return bad()
	}
	return nil
}

// errTruncated reports a class file or attribute that ends early.
var errTruncated = &FormatError{Msg: "truncated"}

// A reader reads big-endian values from a byte slice. Its first failure
// sticks: later reads return zero and leave err unchanged.
type reader struct {
	b   []byte
	off int
	err error
}

func (r *reader) remaining() int { return len(r.b) - r.off }

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > r.remaining() {
		r.err = errTruncated
		r.off = len(r.b)
		return nil
	}
	b := r.b[r.off : r.off+n]
	r.off += n
	return b
}

func (r *reader) u1() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u2() uint16 {
	if b := r.take(2); b != nil {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u4() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

// bytes returns a copy of the next n bytes.
func (r *reader) bytes(n int) []byte {
	b := r.take(n)
	if b == nil {
		return nil
	}
	return append([]byte(nil), b...)
}

// count reads a u2 count of items that each take at least size bytes. A count
// that cannot fit in what is left is an error, which keeps a bad count from
// making a large allocation.
func (r *reader) count(size int) int {
	n := int(r.u2())
	if r.err == nil && n*size > r.remaining() {
		r.err = errTruncated
		r.off = len(r.b)
		return 0
	}
	return n
}

// finish reports an error if the reader failed or has bytes left over: an
// attribute must be exactly as long as its length says.
func (r *reader) finish() error {
	if r.err != nil {
		return r.err
	}
	if r.remaining() != 0 {
		return errors.New("attribute is longer than its contents")
	}
	return nil
}
