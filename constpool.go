// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"fmt"
	"math"
)

// A ConstantTag identifies the kind of a constant-pool entry (JVMS §4.4).
type ConstantTag uint8

// The constant-pool tags. Tags 15, 16 and 18 were added in class-file
// version 51 and are not accepted in the versions this package reads; they
// are listed so that the parser can say what it found.
const (
	TagUtf8               ConstantTag = 1
	TagInteger            ConstantTag = 3
	TagFloat              ConstantTag = 4
	TagLong               ConstantTag = 5
	TagDouble             ConstantTag = 6
	TagClass              ConstantTag = 7
	TagString             ConstantTag = 8
	TagFieldref           ConstantTag = 9
	TagMethodref          ConstantTag = 10
	TagInterfaceMethodref ConstantTag = 11
	TagNameAndType        ConstantTag = 12
	TagMethodHandle       ConstantTag = 15
	TagMethodType         ConstantTag = 16
	TagInvokeDynamic      ConstantTag = 18
)

var tagNames = map[ConstantTag]string{
	TagUtf8:               "Utf8",
	TagInteger:            "Integer",
	TagFloat:              "Float",
	TagLong:               "Long",
	TagDouble:             "Double",
	TagClass:              "Class",
	TagString:             "String",
	TagFieldref:           "Fieldref",
	TagMethodref:          "Methodref",
	TagInterfaceMethodref: "InterfaceMethodref",
	TagNameAndType:        "NameAndType",
	TagMethodHandle:       "MethodHandle",
	TagMethodType:         "MethodType",
	TagInvokeDynamic:      "InvokeDynamic",
}

func (t ConstantTag) String() string {
	if s, ok := tagNames[t]; ok {
		return s
	}
	return fmt.Sprintf("ConstantTag(%d)", uint8(t))
}

// sinceVersion reports the first class-file major version allowed to use the
// tag, or 0 if the tag is unknown.
func (t ConstantTag) sinceVersion() uint16 {
	switch t {
	case TagUtf8, TagInteger, TagFloat, TagLong, TagDouble, TagClass, TagString,
		TagFieldref, TagMethodref, TagInterfaceMethodref, TagNameAndType:
		return 45
	case TagMethodHandle, TagMethodType, TagInvokeDynamic:
		return 51
	}
	return 0
}

// A Constant is one entry of a constant pool. Which fields are used depends
// on Tag:
//
//   - Utf8: Text.
//   - Integer, Float: Bits holds the 32 bits of the value.
//   - Long, Double: Bits holds the 64 bits of the value.
//   - Class: Index1 is the Utf8 entry of the name.
//   - String: Index1 is the Utf8 entry of the string.
//   - Fieldref, Methodref, InterfaceMethodref: Index1 is the Class entry and
//     Index2 the NameAndType entry.
//   - NameAndType: Index1 is the Utf8 entry of the name and Index2 that of
//     the descriptor.
//
// The entry after a Long or Double, which the class file does not store, has
// Tag 0.
type Constant struct {
	Tag    ConstantTag
	Text   string
	Bits   uint64
	Index1 uint16
	Index2 uint16
}

// Int returns the value of an Integer constant.
func (c Constant) Int() int32 { return int32(c.Bits) }

// Float returns the value of a Float constant.
func (c Constant) Float() float32 { return math.Float32frombits(uint32(c.Bits)) }

// Long returns the value of a Long constant.
func (c Constant) Long() int64 { return int64(c.Bits) }

// Double returns the value of a Double constant.
func (c Constant) Double() float64 { return math.Float64frombits(c.Bits) }

// A ConstantPool is the constant pool of a class file. Entry 0 is unused, as
// is the entry after each Long and Double, so valid indexes run from 1 to
// len-1.
type ConstantPool []Constant

// A ConstantError reports a constant-pool index that is out of range or that
// names an entry of the wrong kind.
type ConstantError struct {
	Index uint16
	Want  ConstantTag
	Got   ConstantTag // 0 if Index is out of range or unusable
}

func (e *ConstantError) Error() string {
	if e.Got == 0 {
		return fmt.Sprintf("constant pool index %d is not a valid %v entry", e.Index, e.Want)
	}
	return fmt.Sprintf("constant pool index %d is %v, not %v", e.Index, e.Got, e.Want)
}

// Entry returns entry i, checking that it has the given tag.
func (cp ConstantPool) Entry(i uint16, tag ConstantTag) (Constant, error) {
	if i == 0 || int(i) >= len(cp) {
		return Constant{}, &ConstantError{Index: i, Want: tag}
	}
	if c := cp[i]; c.Tag != tag {
		return Constant{}, &ConstantError{Index: i, Want: tag, Got: c.Tag}
	}
	return cp[i], nil
}

// Tag returns the tag of entry i, or 0 if i is not a valid index.
func (cp ConstantPool) Tag(i uint16) ConstantTag {
	if i == 0 || int(i) >= len(cp) {
		return 0
	}
	return cp[i].Tag
}

// Utf8 returns the text of the Utf8 entry i.
func (cp ConstantPool) Utf8(i uint16) (string, error) {
	c, err := cp.Entry(i, TagUtf8)
	return c.Text, err
}

// ClassName returns the name held by the Class entry i, which is a binary
// class name in internal form, such as "java/lang/String", or an array
// descriptor, such as "[I".
func (cp ConstantPool) ClassName(i uint16) (string, error) {
	c, err := cp.Entry(i, TagClass)
	if err != nil {
		return "", err
	}
	return cp.Utf8(c.Index1)
}

// String returns the text of the String entry i.
func (cp ConstantPool) String(i uint16) (string, error) {
	c, err := cp.Entry(i, TagString)
	if err != nil {
		return "", err
	}
	return cp.Utf8(c.Index1)
}

// NameAndType returns the name and descriptor of the NameAndType entry i.
func (cp ConstantPool) NameAndType(i uint16) (name, desc string, err error) {
	c, err := cp.Entry(i, TagNameAndType)
	if err != nil {
		return "", "", err
	}
	if name, err = cp.Utf8(c.Index1); err != nil {
		return "", "", err
	}
	desc, err = cp.Utf8(c.Index2)
	return name, desc, err
}

// A MemberRef is a symbolic reference to a field or method, taken from a
// Fieldref, Methodref or InterfaceMethodref entry.
type MemberRef struct {
	Class      string // binary name of the class or interface, or an array descriptor
	Name       string
	Descriptor string
}

func (r MemberRef) String() string { return r.Class + "." + r.Name + ":" + r.Descriptor }

// MemberRef returns the reference held by entry i, which must have the given
// tag: TagFieldref, TagMethodref or TagInterfaceMethodref.
func (cp ConstantPool) MemberRef(i uint16, tag ConstantTag) (MemberRef, error) {
	c, err := cp.Entry(i, tag)
	if err != nil {
		return MemberRef{}, err
	}
	class, err := cp.ClassName(c.Index1)
	if err != nil {
		return MemberRef{}, err
	}
	name, desc, err := cp.NameAndType(c.Index2)
	if err != nil {
		return MemberRef{}, err
	}
	return MemberRef{class, name, desc}, nil
}

// parseConstantPool reads the constant pool, which starts with its count.
func parseConstantPool(r *reader, major uint16) (ConstantPool, error) {
	n := r.u2()
	if r.err != nil {
		return nil, r.err
	}
	if n == 0 {
		return nil, formatErrorf("constant pool count is 0")
	}
	// Every entry takes at least three bytes, so a count larger than the
	// rest of the file is wrong; checking it keeps a bad count from making
	// a large allocation.
	if int(n-1)*3 > r.remaining() {
		return nil, formatErrorf("constant pool count %d is larger than the class file", n)
	}
	cp := make(ConstantPool, n)
	for i := 1; i < int(n); i++ {
		tag := ConstantTag(r.u1())
		if r.err != nil {
			return nil, r.err
		}
		since := tag.sinceVersion()
		if since == 0 || major < since {
			return nil, formatErrorf("constant pool entry %d has tag %d, which version %d does not allow", i, tag, major)
		}
		c := Constant{Tag: tag}
		switch tag {
		case TagUtf8:
			b := r.bytes(int(r.u2()))
			if r.err != nil {
				return nil, r.err
			}
			s, err := decodeMUTF8(b)
			if err != nil {
				return nil, formatErrorf("constant pool entry %d: %v", i, err)
			}
			c.Text = s
		case TagInteger, TagFloat:
			c.Bits = uint64(r.u4())
		case TagLong, TagDouble:
			c.Bits = uint64(r.u4())<<32 | uint64(r.u4())
		case TagClass, TagString, TagMethodType:
			c.Index1 = r.u2()
		case TagFieldref, TagMethodref, TagInterfaceMethodref, TagNameAndType, TagInvokeDynamic:
			c.Index1 = r.u2()
			c.Index2 = r.u2()
		case TagMethodHandle:
			c.Index1 = uint16(r.u1())
			c.Index2 = r.u2()
		}
		cp[i] = c
		if tag == TagLong || tag == TagDouble {
			// The next index is unusable (JVMS §4.4.5).
			i++
			if i >= int(n) {
				return nil, formatErrorf("constant pool entry %d is a %v in the last slot", i-1, tag)
			}
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	return cp, nil
}

// check performs the constant-pool checks of JVMS §4.8: every index refers
// to an entry of the right kind, and names and descriptors are well formed.
func (cp ConstantPool) check() error {
	for i := 1; i < len(cp); i++ {
		c := cp[i]
		idx := uint16(i)
		var err error
		switch c.Tag {
		case TagClass:
			var name string
			if name, err = cp.Utf8(c.Index1); err == nil && !validClassRefName(name) {
				err = fmt.Errorf("invalid class name %q", name)
			}
		case TagString:
			_, err = cp.Utf8(c.Index1)
		case TagFieldref, TagMethodref, TagInterfaceMethodref:
			var r MemberRef
			if r, err = cp.MemberRef(idx, c.Tag); err != nil {
				break
			}
			switch c.Tag {
			case TagFieldref:
				if !validUnqualifiedName(r.Name) {
					err = fmt.Errorf("invalid field name %q", r.Name)
				} else if _, e := ParseFieldType(r.Descriptor); e != nil {
					err = e
				}
			default:
				if r.Name == "<clinit>" || (r.Name != "<init>" && !validMethodName(r.Name)) {
					err = fmt.Errorf("invalid method name %q", r.Name)
				} else if md, e := ParseMethodDescriptor(r.Descriptor); e != nil {
					err = e
				} else if r.Name == "<init>" && md.Return != "V" {
					err = fmt.Errorf("%s does not return void", r.Name)
				}
			}
		case TagNameAndType:
			_, _, err = cp.NameAndType(idx)
		}
		if err != nil {
			return formatErrorf("constant pool entry %d: %v", i, err)
		}
	}
	return nil
}
