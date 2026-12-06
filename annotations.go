// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"strings"
)

// The natives of org.apache.harmony.kernel.vm.Annotations: the VM decodes
// runtime-visible annotations into their types and member values, and the
// kernel's Java code turns them into proxy instances.

const annotationsClass = "org/apache/harmony/kernel/vm/Annotations"

// annotationContext is what decoding the annotations of one element needs:
// the class whose class file holds them, which resolves the types they
// name and whose constant pool holds their constants.
type annotationContext struct {
	t     *Thread
	class *Class
}

// kernelCall calls a static method of the kernel's Annotations class.
func (t *Thread) kernelCall(name, desc string, args ...Value) (*Object, error) {
	c, err := t.vm.boot.load(t, annotationsClass)
	if err != nil {
		return nil, t.vm.missingCore(annotationsClass, err)
	}
	m := c.DeclaredMethod(name, desc)
	if m == nil || !m.IsStatic() {
		return nil, t.vm.missingCore(annotationsClass+"."+name+desc, nil)
	}
	v, err := t.Call(m, args...)
	return v.r, err
}

// raw returns the annotations as {type, names, values} triples in one
// Object[], or null if there are none. Annotations whose type cannot be
// loaded or is not an annotation type are left out, as the JDK does.
func (ac annotationContext) raw(as []Annotation) (*Object, error) {
	var out []*Object
	for i := range as {
		triple, err := ac.annotation(&as[i])
		if err != nil {
			return nil, err
		}
		if triple != nil {
			out = append(out, triple...)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return ac.t.objectArray(out...)
}

// annotation decodes one annotation into its type and the names and
// values of its members, or returns nil to leave it out.
func (ac annotationContext) annotation(a *Annotation) ([]*Object, error) {
	t := ac.t
	ft := FieldType(a.Type)
	if ft.Kind() != 'L' {
		return nil, nil
	}
	typ, err := ac.class.loader.load(t, ft.ClassName())
	if err != nil {
		if isJavaError(err) {
			return nil, nil
		}
		return nil, err
	}
	if !typ.flags.Has(AccAnnotation) || !typ.IsInterface() {
		return nil, nil
	}
	var names []string
	var values []*Object
	for _, ev := range a.Elements {
		var m *Method
		for _, cand := range typ.methods {
			if cand.name == ev.Name && strings.HasPrefix(cand.desc, "()") {
				m = cand
			}
		}
		if m == nil {
			continue // a member removed from the type since compilation
		}
		v, err := ac.value(m, m.ret, &ev.Value)
		if err != nil {
			return nil, err
		}
		names = append(names, ev.Name)
		values = append(values, v)
	}
	tm, err := t.vm.mirror(t, typ)
	if err != nil {
		return nil, err
	}
	na, err := t.stringArray(names)
	if err != nil {
		return nil, err
	}
	va, err := t.objectArray(values...)
	if err != nil {
		return nil, err
	}
	return []*Object{tm, na, va}, nil
}

// isJavaError reports whether err is a Java exception or a linkage error
// that becomes one, as opposed to the thread being stopped.
func isJavaError(err error) bool {
	var ex *Exception
	var le *linkError
	return errors.As(err, &ex) || errors.As(err, &le)
}

// value decodes a member value for member m, whose type (or array
// component type) is ft, as the annotation method returns it: primitives
// boxed, arrays as arrays of ft's class. A value that cannot be decoded
// becomes one of the kernel's Thrower objects, which throws the
// exception the JDK would when the member is read.
func (ac annotationContext) value(m *Method, ft FieldType, ev *ElementValue) (*Object, error) {
	t := ac.t
	cp := ac.class.file.ConstantPool
	mismatch := func(found string) (*Object, error) {
		mo, err := t.newMethod(m)
		if err != nil {
			return nil, err
		}
		s, err := t.NewString(found)
		if err != nil {
			return nil, err
		}
		return t.kernelCall("mismatch", "(Ljava/lang/reflect/Method;Ljava/lang/String;)Ljava/lang/Object;", Ref(mo), Ref(s))
	}
	switch ev.Tag {
	case 'B', 'C', 'I', 'S', 'Z', 'D', 'F', 'J':
		if ft.Kind() != ev.Tag {
			return mismatch(FieldType(string(ev.Tag)).JavaName())
		}
		var v Value
		var err error
		var c Constant
		switch ev.Tag {
		case 'D':
			c, err = cp.Entry(ev.Const, TagDouble)
			v = Double(c.Double())
		case 'F':
			c, err = cp.Entry(ev.Const, TagFloat)
			v = Float(c.Float())
		case 'J':
			c, err = cp.Entry(ev.Const, TagLong)
			v = Long(c.Long())
		default:
			c, err = cp.Entry(ev.Const, TagInteger)
			v = Int(c.Int())
		}
		if err != nil {
			return nil, linkErrorf("java/lang/annotation/AnnotationFormatError", "%v", err)
		}
		return t.box(ev.Tag, v)
	case 's':
		if ft != "Ljava/lang/String;" {
			return mismatch("java.lang.String")
		}
		s, err := cp.Utf8(ev.Const)
		if err != nil {
			return nil, linkErrorf("java/lang/annotation/AnnotationFormatError", "%v", err)
		}
		return t.NewString(s)
	case 'c':
		if ft != "Ljava/lang/Class;" {
			return mismatch("java.lang.Class")
		}
		rt := FieldType(ev.Class)
		var c *Class
		var err error
		if rt == "V" {
			c = t.vm.primitive('V')
		} else {
			c, err = ac.class.loader.typeClass(t, rt)
		}
		if err != nil {
			if !isJavaError(err) {
				return nil, err
			}
			return ac.missingType(rt.JavaName(), err)
		}
		return t.vm.mirror(t, c)
	case 'e':
		et := FieldType(ev.EnumType)
		if ft.Kind() != 'L' || et.Kind() != 'L' {
			return mismatch(et.JavaName() + "." + ev.EnumName)
		}
		ec, err := ac.class.loader.load(t, et.ClassName())
		if err != nil {
			if !isJavaError(err) {
				return nil, err
			}
			return ac.missingType(et.JavaName(), err)
		}
		if ec.name != ft.ClassName() {
			return mismatch(et.JavaName() + "." + ev.EnumName)
		}
		if err := ec.initialize(t); err != nil {
			return nil, err
		}
		f := ec.DeclaredField(ev.EnumName, string(et))
		if f == nil || !f.IsStatic() || !f.flags.Has(AccEnum) {
			em, err := t.vm.mirror(t, ec)
			if err != nil {
				return nil, err
			}
			name, err := t.NewString(ev.EnumName)
			if err != nil {
				return nil, err
			}
			return t.kernelCall("missingEnum", "(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/Object;", Ref(em), Ref(name))
		}
		return f.class.getStatic(f).r, nil
	case '@':
		if ev.Annotation == nil {
			return nil, linkErrorf("java/lang/annotation/AnnotationFormatError", "missing nested annotation")
		}
		if ft != FieldType(ev.Annotation.Type) {
			return mismatch("@" + FieldType(ev.Annotation.Type).JavaName())
		}
		triple, err := ac.annotation(ev.Annotation)
		if err != nil {
			return nil, err
		}
		if triple == nil {
			return ac.missingType(FieldType(ev.Annotation.Type).JavaName(), nil)
		}
		return t.kernelCall("create", "(Ljava/lang/Class;[Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/annotation/Annotation;",
			Ref(triple[0]), Ref(triple[1]), Ref(triple[2]))
	case '[':
		if ft.Kind() != '[' {
			return mismatch("Array with component tag: " + arrayTag(ev))
		}
		elem := ft.Elem()
		ac2, err := ac.class.loader.typeClass(t, ft)
		if err != nil {
			return nil, err
		}
		arr, err := t.newArray(ac2, len(ev.Array))
		if err != nil {
			return nil, err
		}
		for i := range ev.Array {
			v, err := ac.value(m, elem, &ev.Array[i])
			if err != nil {
				return nil, err
			}
			if !elem.IsReference() {
				kind, pv, ok := t.unbox(v)
				if !ok || kind != elem.Kind() {
					return v, nil // a Thrower: the whole value is in error
				}
				arrayStore(arr, i, pv)
				continue
			}
			if v != nil && !v.class.assignableTo(ac2.elem) {
				return v, nil // a Thrower
			}
			arrayStore(arr, i, Ref(v))
		}
		return arr, nil
	}
	return nil, linkErrorf("java/lang/annotation/AnnotationFormatError", "invalid member value tag %q", ev.Tag)
}

// arrayTag describes the element tag of an array member value.
func arrayTag(ev *ElementValue) string {
	if len(ev.Array) == 0 {
		return "none"
	}
	return string(ev.Array[0].Tag)
}

// missingType returns a Thrower for a member value naming a missing type.
func (ac annotationContext) missingType(name string, cause error) (*Object, error) {
	t := ac.t
	var causeObj *Object
	var ex *Exception
	if cause != nil {
		jerr := t.vm.toJava(t, cause)
		if errors.As(jerr, &ex) {
			causeObj = ex.Object
		} else if jerr != nil {
			return nil, jerr
		}
	}
	s, err := t.NewString(name)
	if err != nil {
		return nil, err
	}
	return t.kernelCall("missingType", "(Ljava/lang/String;Ljava/lang/Throwable;)Ljava/lang/Object;", Ref(s), Ref(causeObj))
}

// annotatedElement returns the annotations of a Class, Field, Method or
// Constructor object and the class whose class file holds them.
func (t *Thread) annotatedElement(o *Object) (*Class, []Annotation, error) {
	if o == nil {
		return nil, nil, t.Throw("java/lang/NullPointerException", "")
	}
	if c := t.vm.classOfMirror(o); c != nil {
		if c.file == nil {
			return c, nil, nil
		}
		return c, c.file.VisibleAnnotations, nil
	}
	switch p := o.data.(type) {
	case *Field:
		if p.info == nil {
			return p.class, nil, nil
		}
		return p.class, p.info.VisibleAnnotations, nil
	case *Method:
		if p.info == nil {
			return p.class, nil, nil
		}
		return p.class, p.info.VisibleAnnotations, nil
	}
	return nil, nil, t.Throw("java/lang/IllegalArgumentException", "not an annotated element")
}

func (vm *VM) registerAnnotations(reg func(class, name, desc string, fn NativeFunc)) {
	reg(annotationsClass, "raw", "(Ljava/lang/Object;)[Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		c, as, err := t.annotatedElement(a[0].r)
		if err != nil || len(as) == 0 {
			return Null, err
		}
		o, err := annotationContext{t, c}.raw(as)
		return Ref(o), err
	})
	reg(annotationsClass, "rawParameters", "(Ljava/lang/Object;)[[Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		m, _ := a[0].r.data.(*Method)
		if m == nil {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "not a method or constructor")
		}
		if m.info == nil || m.info.VisibleParameterAnnotations == nil {
			return Null, nil
		}
		params := m.info.VisibleParameterAnnotations
		arr, err := t.newArray(t.vm.objectClass.arrayOf().arrayOf(), len(params))
		if err != nil {
			return Value{}, err
		}
		elems := arr.data.([]*Object)
		ac := annotationContext{t, m.class}
		for i, as := range params {
			if elems[i], err = ac.raw(as); err != nil {
				return Value{}, err
			}
		}
		return Ref(arr), nil
	})
	reg(annotationsClass, "rawDefault", "(Ljava/lang/reflect/Method;)[Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		m, _ := a[0].r.data.(*Method)
		if m == nil || m.info == nil || m.info.AnnotationDefault == nil {
			return Null, nil
		}
		v, err := annotationContext{t, m.class}.value(m, m.ret, m.info.AnnotationDefault)
		if err != nil {
			return Value{}, err
		}
		arr, err := t.objectArray(v)
		return Ref(arr), err
	})
}
