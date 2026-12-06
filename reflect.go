// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"fmt"
	"strconv"
)

// Reflection natives. The VM makes java.lang.reflect.Field, Method and
// Constructor objects with their private constructors and attaches the
// *Field or *Method they stand for as the object's native peer. Access
// checks are done in Java before these natives run; they convert values
// and perform the access.

// boxClasses names the wrapper class of each primitive type.
var boxClasses = map[byte]string{
	'Z': "java/lang/Boolean", 'B': "java/lang/Byte", 'C': "java/lang/Character", 'S': "java/lang/Short",
	'I': "java/lang/Integer", 'J': "java/lang/Long", 'F': "java/lang/Float", 'D': "java/lang/Double",
}

// box returns v, a value of the primitive type kind, as a wrapper object.
func (t *Thread) box(kind byte, v Value) (*Object, error) {
	name := boxClasses[kind]
	c, err := t.vm.boot.load(t, name)
	if err != nil {
		return nil, t.vm.missingCore(name, err)
	}
	r, err := t.CallStatic(c, "valueOf", "("+string(kind)+")L"+name+";", v)
	return r.r, err
}

// unbox returns the primitive type and value of a wrapper object, or
// false if o is not one.
func (t *Thread) unbox(o *Object) (byte, Value, bool) {
	if o == nil || o.class.loader != t.vm.boot {
		return 0, Value{}, false
	}
	for kind, name := range boxClasses {
		if o.class.name == name {
			f := o.class.DeclaredField("value", string(kind))
			if f == nil || f.IsStatic() {
				return 0, Value{}, false
			}
			return kind, o.getField(f), true
		}
	}
	return 0, Value{}, false
}

// widen converts v of primitive type from to primitive type to by a
// widening primitive conversion (JLS §5.1.2), or reports false if there is
// none.
func widen(from, to byte, v Value) (Value, bool) {
	if from == to {
		return v, true
	}
	intLike := from == 'B' || from == 'S' || from == 'C' || from == 'I'
	switch to {
	case 'S':
		return v, from == 'B'
	case 'I':
		return v, intLike
	case 'J':
		return Long(int64(v.Int())), intLike
	case 'F':
		switch {
		case intLike:
			return Float(float32(v.Int())), true
		case from == 'J':
			return Float(float32(v.Long())), true
		}
	case 'D':
		switch {
		case intLike:
			return Double(float64(v.Int())), true
		case from == 'J':
			return Double(float64(v.Long())), true
		case from == 'F':
			return Double(float64(v.Float())), true
		}
	}
	return Value{}, false
}

// convertArg converts a reflective argument or new value o to a value of
// type ft, resolved by l, or reports false if it cannot be.
func (t *Thread) convertArg(l *Loader, ft FieldType, o *Object) (Value, bool, error) {
	if ft.IsReference() {
		if o == nil {
			return Null, true, nil
		}
		c, err := l.typeClass(t, ft)
		if err != nil {
			return Value{}, false, err
		}
		return Ref(o), o.class.assignableTo(c), nil
	}
	kind, v, ok := t.unbox(o)
	if !ok {
		return Value{}, false, nil
	}
	v, ok = widen(kind, ft.Kind(), v)
	return v, ok, nil
}

// boxResult returns a value of type ft as an object: primitives boxed,
// void as null.
func (t *Thread) boxResult(ft FieldType, v Value) (Value, error) {
	switch ft.Kind() {
	case 'V':
		return Null, nil
	case 'L', '[':
		return v, nil
	}
	o, err := t.box(ft.Kind(), v)
	return Ref(o), err
}

// reflectClass loads a class of java.lang.reflect.
func (t *Thread) reflectClass(name string) (*Class, error) {
	c, err := t.vm.boot.load(t, "java/lang/reflect/"+name)
	if err != nil {
		return nil, t.vm.missingCore("java/lang/reflect/"+name, err)
	}
	return c, nil
}

// newReflectObject makes an object of a java.lang.reflect class with its
// private constructor and attaches peer.
func (t *Thread) newReflectObject(class, ctorDesc string, peer any, args ...Value) (*Object, error) {
	c, err := t.reflectClass(class)
	if err != nil {
		return nil, err
	}
	if err := c.initialize(t); err != nil {
		return nil, err
	}
	init := c.DeclaredMethod("<init>", ctorDesc)
	if init == nil {
		return nil, t.vm.missingCore("java/lang/reflect/"+class+".<init>"+ctorDesc, nil)
	}
	o, err := t.newObject(c)
	if err != nil {
		return nil, err
	}
	if _, err := t.invoke(init, append([]Value{Ref(o)}, args...)); err != nil {
		return nil, err
	}
	o.data = peer
	return o, nil
}

// newField makes the java.lang.reflect.Field of f.
func (t *Thread) newField(f *Field) (*Object, error) {
	decl, err := t.vm.mirror(t, f.class)
	if err != nil {
		return nil, err
	}
	name, err := t.vm.intern(t, f.name)
	if err != nil {
		return nil, err
	}
	tc, err := f.class.loader.typeClass(t, FieldType(f.desc))
	if err != nil {
		return nil, err
	}
	typ, err := t.vm.mirror(t, tc)
	if err != nil {
		return nil, err
	}
	return t.newReflectObject("Field", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/Class;I)V", f,
		Ref(decl), Ref(name), Ref(typ), Int(int32(f.flags)))
}

// newMethod makes the java.lang.reflect.Method of m, or the Constructor if
// m is an instance initializer.
func (t *Thread) newMethod(m *Method) (*Object, error) {
	l := m.class.loader
	decl, err := t.vm.mirror(t, m.class)
	if err != nil {
		return nil, err
	}
	params := make([]*Class, len(m.params))
	for i, p := range m.params {
		if params[i], err = l.typeClass(t, p); err != nil {
			return nil, err
		}
	}
	paramArr, err := t.classArray(params)
	if err != nil {
		return nil, err
	}
	var exceptions []*Class
	if m.info != nil {
		for _, name := range m.info.Exceptions {
			c, err := l.load(t, name)
			if err != nil {
				return nil, err
			}
			exceptions = append(exceptions, c)
		}
	}
	excArr, err := t.classArray(exceptions)
	if err != nil {
		return nil, err
	}
	if m.name == "<init>" {
		return t.newReflectObject("Constructor", "(Ljava/lang/Class;[Ljava/lang/Class;[Ljava/lang/Class;I)V", m,
			Ref(decl), Ref(paramArr), Ref(excArr), Int(int32(m.flags)))
	}
	name, err := t.vm.intern(t, m.name)
	if err != nil {
		return nil, err
	}
	rc, err := l.typeClass(t, m.ret)
	if err != nil {
		return nil, err
	}
	ret, err := t.vm.mirror(t, rc)
	if err != nil {
		return nil, err
	}
	return t.newReflectObject("Method",
		"(Ljava/lang/Class;Ljava/lang/String;[Ljava/lang/Class;Ljava/lang/Class;[Ljava/lang/Class;I)V", m,
		Ref(decl), Ref(name), Ref(paramArr), Ref(ret), Ref(excArr), Int(int32(m.flags)))
}

// memberArray makes an array of class elem holding the reflection objects
// of members, made by mk.
func memberArray[M any](t *Thread, elem string, members []M, mk func(M) (*Object, error)) (Value, error) {
	c, err := t.reflectClass(elem)
	if err != nil {
		return Value{}, err
	}
	arr, err := t.newArray(c.arrayOf(), len(members))
	if err != nil {
		return Value{}, err
	}
	elems := arr.data.([]*Object)
	for i, m := range members {
		if elems[i], err = mk(m); err != nil {
			return Value{}, err
		}
	}
	return Ref(arr), nil
}

// wrapTarget wraps an exception thrown by a method called reflectively in
// an InvocationTargetException. Other errors are returned as they are.
func (t *Thread) wrapTarget(err error) error {
	var ex *Exception
	if !errors.As(err, &ex) {
		return err
	}
	return t.newThrowableCause("java/lang/reflect/InvocationTargetException", ex.Object)
}

// reflectArgs converts the arguments of a reflective call to m.
func (t *Thread) reflectArgs(m *Method, arr *Object) ([]Value, error) {
	var args []*Object
	if arr != nil {
		args = arr.Refs()
	}
	if len(args) != len(m.params) {
		return nil, t.Throw("java/lang/IllegalArgumentException", "wrong number of arguments")
	}
	vals := make([]Value, len(args))
	for i, p := range m.params {
		v, ok, err := t.convertArg(m.class.loader, p, args[i])
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
		}
		vals[i] = v
	}
	return vals, nil
}

// fieldTarget checks the object a reflective field access applies to.
func (t *Thread) fieldTarget(f *Field, obj *Object, verb string) error {
	if f.IsStatic() {
		return f.class.initialize(t)
	}
	if obj == nil {
		return t.Throw("java/lang/NullPointerException", "")
	}
	if !obj.class.assignableTo(f.class) {
		return t.Throw("java/lang/IllegalArgumentException", fmt.Sprintf("Can not %s %s field %s.%s to %s",
			verb, FieldType(f.desc).JavaName(), f.class.JavaName(), f.name, obj.class.JavaName()))
	}
	return nil
}

func (vm *VM) registerReflect(reg func(class, name, desc string, fn NativeFunc)) {
	declared := func(fields bool, kind string) NativeFunc {
		return func(t *Thread, a []Value) (Value, error) {
			c := t.vm.classOfMirror(a[0].r)
			publicOnly := a[1].Bool()
			if fields {
				var fs []*Field
				for _, f := range c.fields {
					if !publicOnly || f.flags.Has(AccPublic) {
						fs = append(fs, f)
					}
				}
				return memberArray(t, "Field", fs, t.newField)
			}
			var ms []*Method
			for _, m := range c.methods {
				if (m.name == "<init>") != (kind == "Constructor") || m.name == "<clinit>" {
					continue
				}
				if !publicOnly || m.flags.Has(AccPublic) {
					ms = append(ms, m)
				}
			}
			return memberArray(t, kind, ms, t.newMethod)
		}
	}
	reg("java/lang/Class", "getDeclaredFields0", "(Z)[Ljava/lang/reflect/Field;", declared(true, "Field"))
	reg("java/lang/Class", "getDeclaredMethods0", "(Z)[Ljava/lang/reflect/Method;", declared(false, "Method"))
	reg("java/lang/Class", "getDeclaredConstructors0", "(Z)[Ljava/lang/reflect/Constructor;", declared(false, "Constructor"))

	signature := func(t *Thread, a []Value) (Value, error) {
		var sig string
		switch p := a[0].r.data.(type) {
		case *Field:
			if p.info != nil {
				sig = p.info.Signature
			}
		case *Method:
			if p.info != nil {
				sig = p.info.Signature
			}
		}
		o, err := t.stringOrNull(sig)
		return Ref(o), err
	}
	reg("java/lang/reflect/Field", "getSignature0", "()Ljava/lang/String;", signature)
	reg("java/lang/reflect/Method", "getSignature0", "()Ljava/lang/String;", signature)
	reg("java/lang/reflect/Constructor", "getSignature0", "()Ljava/lang/String;", signature)

	reg("java/lang/reflect/Field", "get0", "(Ljava/lang/Object;)Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		f, _ := a[0].r.data.(*Field)
		if f == nil {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "field not made by the VM")
		}
		obj := a[1].r
		if err := t.fieldTarget(f, obj, "get"); err != nil {
			return Value{}, err
		}
		var v Value
		if f.IsStatic() {
			v = f.class.getStatic(f)
		} else {
			v = obj.getField(f)
		}
		return t.boxResult(FieldType(f.desc), v)
	})
	reg("java/lang/reflect/Field", "set0", "(Ljava/lang/Object;Ljava/lang/Object;)V", func(t *Thread, a []Value) (Value, error) {
		f, _ := a[0].r.data.(*Field)
		if f == nil {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "field not made by the VM")
		}
		obj, value := a[1].r, a[2].r
		if err := t.fieldTarget(f, obj, "set"); err != nil {
			return Value{}, err
		}
		v, ok, err := t.convertArg(f.class.loader, FieldType(f.desc), value)
		if err != nil {
			return Value{}, err
		}
		if !ok {
			what := "null value"
			if value != nil {
				what = value.class.JavaName()
			}
			return Value{}, t.Throw("java/lang/IllegalArgumentException", fmt.Sprintf("Can not set %s field %s.%s to %s",
				FieldType(f.desc).JavaName(), f.class.JavaName(), f.name, what))
		}
		if f.IsStatic() {
			f.class.putStatic(f, v)
		} else {
			obj.putField(f, v)
		}
		return Value{}, nil
	})

	reg("java/lang/reflect/Method", "invoke0", "(Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		m, _ := a[0].r.data.(*Method)
		if m == nil {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "method not made by the VM")
		}
		recv := a[1].r
		target := m
		if !m.IsStatic() {
			if recv == nil {
				return Value{}, t.Throw("java/lang/NullPointerException", "")
			}
			if !recv.class.assignableTo(m.class) {
				return Value{}, t.Throw("java/lang/IllegalArgumentException", "object is not an instance of declaring class")
			}
		}
		vals, err := t.reflectArgs(m, a[2].r)
		if err != nil {
			return Value{}, err
		}
		if !m.IsStatic() {
			if !m.flags.Has(AccPrivate) {
				if m.class.IsInterface() {
					target = recv.class.selectInterface(m)
				} else {
					target = recv.class.selectVirtual(m)
				}
				if target == nil || target.flags.Has(AccAbstract) {
					return Value{}, t.Throw("java/lang/AbstractMethodError", m.class.JavaName()+"."+m.name+m.desc)
				}
			}
			vals = append([]Value{Ref(recv)}, vals...)
		}
		v, err := t.Call(target, vals...)
		if err != nil {
			return Value{}, t.wrapTarget(err)
		}
		return t.boxResult(m.ret, v)
	})
	reg("java/lang/reflect/Constructor", "newInstance0", "([Ljava/lang/Object;)Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		m, _ := a[0].r.data.(*Method)
		if m == nil {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "constructor not made by the VM")
		}
		vals, err := t.reflectArgs(m, a[1].r)
		if err != nil {
			return Value{}, err
		}
		if err := m.class.initialize(t); err != nil {
			return Value{}, err
		}
		obj, err := t.newObject(m.class)
		if err != nil {
			return Value{}, err
		}
		if _, err := t.Call(m, append([]Value{Ref(obj)}, vals...)...); err != nil {
			return Value{}, t.wrapTarget(err)
		}
		return Ref(obj), nil
	})

	// java.lang.reflect.Array.
	reg("java/lang/reflect/Array", "newArray", "(Ljava/lang/Class;I)Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		c, err := t.mirrorArg(a[0].r)
		if err != nil {
			return Value{}, err
		}
		if c.prim == 'V' || c.desc.Dims() >= 255 {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "")
		}
		arr, err := t.newArray(c.arrayOf(), int(a[1].Int()))
		return Ref(arr), err
	})
	reg("java/lang/reflect/Array", "multiNewArray", "(Ljava/lang/Class;[I)Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		c, err := t.mirrorArg(a[0].r)
		if err != nil {
			return Value{}, err
		}
		if a[1].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		ints := a[1].r.Ints()
		if c.prim == 'V' || len(ints) == 0 || c.desc.Dims()+len(ints) > 255 {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "")
		}
		dims := make([]int, len(ints))
		for i, n := range ints {
			dims[i] = int(n)
			c = c.arrayOf()
		}
		arr, err := t.newMultiArray(c, dims)
		return Ref(arr), err
	})
	reg("java/lang/reflect/Array", "getLength", "(Ljava/lang/Object;)I", func(t *Thread, a []Value) (Value, error) {
		if err := t.arrayArg(a[0].r); err != nil {
			return Value{}, err
		}
		return Int(int32(a[0].r.Len())), nil
	})
	reg("java/lang/reflect/Array", "get", "(Ljava/lang/Object;I)Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		arr, i := a[0].r, int(a[1].Int())
		if err := t.arrayIndex(arr, i); err != nil {
			return Value{}, err
		}
		return t.boxResult(arr.class.elem.desc, arrayLoad(arr, i))
	})
	reg("java/lang/reflect/Array", "set", "(Ljava/lang/Object;ILjava/lang/Object;)V", func(t *Thread, a []Value) (Value, error) {
		arr, i := a[0].r, int(a[1].Int())
		if err := t.arrayArg(arr); err != nil {
			return Value{}, err
		}
		elem := arr.class.elem
		var v Value
		if elem.prim != 0 {
			kind, pv, ok := t.unbox(a[2].r)
			if ok {
				pv, ok = widen(kind, elem.prim, pv)
			}
			if !ok {
				return Value{}, t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
			}
			v = pv
		} else {
			if o := a[2].r; o != nil && !o.class.assignableTo(elem) {
				return Value{}, t.Throw("java/lang/IllegalArgumentException", "array element type mismatch")
			}
			v = a[2]
		}
		if err := t.arrayIndex(arr, i); err != nil {
			return Value{}, err
		}
		arrayStore(arr, i, v)
		return Value{}, nil
	})
}

// arrayArg checks that o is an array for java.lang.reflect.Array.
func (t *Thread) arrayArg(o *Object) error {
	if o == nil {
		return t.Throw("java/lang/NullPointerException", "")
	}
	if o.class.elem == nil {
		return t.Throw("java/lang/IllegalArgumentException", "Argument is not an array")
	}
	return nil
}

// arrayIndex checks that o is an array and i an index of it.
func (t *Thread) arrayIndex(o *Object, i int) error {
	if err := t.arrayArg(o); err != nil {
		return err
	}
	if i < 0 || i >= o.Len() {
		return t.Throw("java/lang/ArrayIndexOutOfBoundsException", strconv.Itoa(i))
	}
	return nil
}

// arrayLoad returns element i of an array.
func arrayLoad(o *Object, i int) Value {
	switch a := o.data.(type) {
	case []int8:
		return Int(int32(a[i]))
	case []uint16:
		return Int(int32(a[i]))
	case []int16:
		return Int(int32(a[i]))
	case []int32:
		return Int(a[i])
	case []int64:
		return Long(a[i])
	case []float32:
		return Float(a[i])
	case []float64:
		return Double(a[i])
	case []*Object:
		return Ref(a[i])
	}
	return Value{}
}

// arrayStore sets element i of an array to v, a value of its element type.
func arrayStore(o *Object, i int, v Value) {
	switch a := o.data.(type) {
	case []int8:
		a[i] = int8(v.Int())
	case []uint16:
		a[i] = uint16(v.Int())
	case []int16:
		a[i] = int16(v.Int())
	case []int32:
		a[i] = v.Int()
	case []int64:
		a[i] = v.Long()
	case []float32:
		a[i] = v.Float()
	case []float64:
		a[i] = v.Double()
	case []*Object:
		a[i] = v.r
	}
}
