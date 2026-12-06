// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"fmt"
	"strings"
)

// A FieldType is a field descriptor (JVMS §4.3.2), such as "I",
// "Ljava/lang/String;" or "[[D". The return type of a method may also be
// "V" for void.
type FieldType string

// Kind returns the first character of the descriptor: one of B, C, D, F, I,
// J, S, Z, L, [ or V.
func (t FieldType) Kind() byte {
	if t == "" {
		return 0
	}
	return t[0]
}

// IsReference reports whether the type is a class, interface or array type.
func (t FieldType) IsReference() bool { k := t.Kind(); return k == 'L' || k == '[' }

// Slots returns how many local-variable or operand-stack slots a value of
// the type takes: 2 for long and double, 0 for void, 1 otherwise.
func (t FieldType) Slots() int {
	switch t.Kind() {
	case 'J', 'D':
		return 2
	case 'V', 0:
		return 0
	}
	return 1
}

// ClassName returns the internal binary name of a class type, or the
// descriptor itself for an array type, which is how the constant pool names
// array classes. It returns "" for primitive types.
func (t FieldType) ClassName() string {
	switch t.Kind() {
	case 'L':
		return string(t[1 : len(t)-1])
	case '[':
		return string(t)
	}
	return ""
}

// Elem returns the component type of an array type.
func (t FieldType) Elem() FieldType {
	if t.Kind() != '[' {
		return ""
	}
	return t[1:]
}

// Dims returns the number of array dimensions of the type.
func (t FieldType) Dims() int {
	return len(t) - len(strings.TrimLeft(string(t), "["))
}

// JavaName returns the type as written in Java source, such as "int",
// "java.lang.String" or "double[][]".
func (t FieldType) JavaName() string {
	dims := t.Dims()
	base := t[dims:]
	var s string
	switch base.Kind() {
	case 'B':
		s = "byte"
	case 'C':
		s = "char"
	case 'D':
		s = "double"
	case 'F':
		s = "float"
	case 'I':
		s = "int"
	case 'J':
		s = "long"
	case 'S':
		s = "short"
	case 'Z':
		s = "boolean"
	case 'V':
		s = "void"
	case 'L':
		s = strings.ReplaceAll(base.ClassName(), "/", ".")
	}
	return s + strings.Repeat("[]", dims)
}

// ClassType returns the descriptor of a class or array named as the
// constant pool names it: "java/lang/String" gives "Ljava/lang/String;" and
// "[I" stays "[I".
func ClassType(name string) FieldType {
	if strings.HasPrefix(name, "[") {
		return FieldType(name)
	}
	return FieldType("L" + name + ";")
}

// ParseFieldType checks that s is a single field descriptor.
func ParseFieldType(s string) (FieldType, error) {
	n, err := scanFieldType(s, 0)
	if err != nil {
		return "", err
	}
	if n != len(s) {
		return "", fmt.Errorf("invalid field descriptor %q", s)
	}
	return FieldType(s), nil
}

// scanFieldType returns the end of the field descriptor that starts at i.
func scanFieldType(s string, i int) (int, error) {
	start := i
	for i < len(s) && s[i] == '[' {
		i++
	}
	if i-start > 255 {
		return 0, fmt.Errorf("descriptor %q has more than 255 dimensions", s)
	}
	if i >= len(s) {
		return 0, fmt.Errorf("invalid descriptor %q", s)
	}
	switch s[i] {
	case 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z':
		return i + 1, nil
	case 'L':
		end := strings.IndexByte(s[i:], ';')
		if end < 0 || !validBinaryName(s[i+1:i+end]) {
			return 0, fmt.Errorf("invalid descriptor %q", s)
		}
		return i + end + 1, nil
	}
	return 0, fmt.Errorf("invalid descriptor %q", s)
}

// A MethodDescriptor is a parsed method descriptor (JVMS §4.3.3).
type MethodDescriptor struct {
	Params []FieldType
	Return FieldType // "V" for void
}

// ParseMethodDescriptor parses a method descriptor such as
// "(ILjava/lang/String;)V".
func ParseMethodDescriptor(s string) (MethodDescriptor, error) {
	var md MethodDescriptor
	if !strings.HasPrefix(s, "(") {
		return md, fmt.Errorf("invalid method descriptor %q", s)
	}
	i := 1
	for i < len(s) && s[i] != ')' {
		end, err := scanFieldType(s, i)
		if err != nil {
			return md, fmt.Errorf("invalid method descriptor %q", s)
		}
		md.Params = append(md.Params, FieldType(s[i:end]))
		i = end
	}
	if i >= len(s) {
		return md, fmt.Errorf("invalid method descriptor %q", s)
	}
	i++
	if s[i:] == "V" {
		md.Return = "V"
		return md, nil
	}
	end, err := scanFieldType(s, i)
	if err != nil || end != len(s) {
		return md, fmt.Errorf("invalid method descriptor %q", s)
	}
	md.Return = FieldType(s[i:])
	return md, nil
}

// ArgSlots returns how many local-variable slots the parameters take,
// not counting the receiver of an instance method.
func (md MethodDescriptor) ArgSlots() int {
	n := 0
	for _, p := range md.Params {
		n += p.Slots()
	}
	return n
}

// validUnqualifiedName reports whether s may name a field or local variable
// (JVMS §4.2.2).
func validUnqualifiedName(s string) bool {
	return s != "" && !strings.ContainsAny(s, ".;[/")
}

// validMethodName reports whether s may name a method other than <init> and
// <clinit>.
func validMethodName(s string) bool {
	return validUnqualifiedName(s) && !strings.ContainsAny(s, "<>")
}

// validBinaryName reports whether s is a binary class name in internal form,
// such as "java/lang/Object".
func validBinaryName(s string) bool {
	if s == "" {
		return false
	}
	for part := range strings.SplitSeq(s, "/") {
		if !validUnqualifiedName(part) {
			return false
		}
	}
	return true
}

// validClassRefName reports whether s may be the name in a CONSTANT_Class
// entry: a binary class name or an array descriptor.
func validClassRefName(s string) bool {
	if strings.HasPrefix(s, "[") {
		_, err := ParseFieldType(s)
		return err == nil
	}
	return validBinaryName(s)
}
