// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package harmony

import (
	"crypto/rand"
	"strings"
	"sync"

	"codeberg.org/totallygamerjet/media/jvm"
)

// The remaining natives: library loading, the environment, the default
// time zone, random seeds, serialization's accessors, and the process and
// network natives, which fail as the VM starts no processes and opens no
// sockets.

func (l *library) registerMisc(reg func(class, name, desc string, fn jvm.NativeFunc)) {
	nothing := func(*jvm.Thread, []jvm.Value) (jvm.Value, error) { return jvm.Value{}, nil }

	reg("java/lang/Runtime", "builtinLibrary", "(Ljava/lang/String;)Z", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if a[0].IsNull() {
			return jvm.Bool(false), nil
		}
		return jvm.Bool(builtinLibraries[l.vm.GoString(a[0].Ref())]), nil
	})

	// The environment is empty: the VM does not expose the host's.
	const env = "org/apache/harmony/luni/platform/Environment"
	reg(env, "getEnvBytes", "()[B", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		o, err := newBytes(t, nil)
		return jvm.Ref(o), err
	})
	reg(env, "getEnvByName", "([B)[B", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return jvm.Value{}, nil
	})

	// The default time zone, without user.timezone set, is UTC: the VM
	// does not expose the host's.
	reg("java/util/TimeZone", "getCustomTimeZone", "([I[Z)Ljava/lang/String;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if custom := a[1].Ref(); custom != nil && len(custom.Bytes()) > 0 {
			custom.Bytes()[0] = 0
		}
		o, err := t.NewString("GMT")
		return jvm.Ref(o), err
	})

	reg("org/apache/harmony/security/provider/crypto/RandomBitsSupplier", "getUnixSystemRandom", "([BI)Z", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		dst, err := byteRange(t, a[0].Ref(), 0, a[1].Int())
		if err != nil {
			return jvm.Value{}, err
		}
		b := make([]byte, len(dst))
		if _, err := rand.Read(b); err != nil {
			return jvm.Bool(false), nil
		}
		putBytes(dst, b)
		return jvm.Bool(true), nil
	})

	// java.io.ObjectStreamClass.
	const osc = "java/io/ObjectStreamClass"
	reg(osc, "oneTimeInitialization", "()V", nothing)
	signature := func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if a[0].IsNull() {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		var desc string
		switch p := a[0].Ref().Native().(type) {
		case *jvm.Field:
			desc = string(p.Descriptor())
		case *jvm.Method:
			desc = p.Descriptor()
		default:
			return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a member")
		}
		o, err := t.NewString(desc)
		return jvm.Ref(o), err
	}
	reg(osc, "getConstructorSignature", "(Ljava/lang/reflect/Constructor;)Ljava/lang/String;", signature)
	reg(osc, "getFieldSignature", "(Ljava/lang/reflect/Field;)Ljava/lang/String;", signature)
	reg(osc, "getMethodSignature", "(Ljava/lang/reflect/Method;)Ljava/lang/String;", signature)
	reg(osc, "hasClinit", "(Ljava/lang/Class;)Z", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		c := l.vm.ClassOf(a[0].Ref())
		if c == nil {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		return jvm.Bool(c.DeclaredMethod("<clinit>", "()V") != nil), nil
	})

	l.registerObjectAccessor(reg)
	registerUnsupported(reg)
}

// handles maps the field and method IDs and global references of
// ObjectAccessor to what they stand for.
type handles struct {
	mu   sync.Mutex
	next int64
	byID map[int64]any
	ids  map[any]int64
}

// id returns the ID of a field or method, making one the first time.
func (h *handles) id(v any) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id, ok := h.ids[v]; ok {
		return id
	}
	if h.byID == nil {
		h.byID, h.ids = map[int64]any{}, map[any]int64{}
	}
	h.next++
	h.byID[h.next] = v
	h.ids[v] = h.next
	return h.next
}

// ref makes a new handle for v, which is not shared.
func (h *handles) ref(v any) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byID == nil {
		h.byID, h.ids = map[int64]any{}, map[any]int64{}
	}
	h.next++
	h.byID[h.next] = v
	return h.next
}

func (h *handles) get(id int64) any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.byID[id]
}

func (h *handles) release(id int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.byID, id)
}

// boxed returns the primitive value of a wrapper object as a value of the
// type kind, or false.
func boxed(o *jvm.Object, kind byte) (jvm.Value, bool) {
	if o == nil {
		return jvm.Value{}, false
	}
	names := map[byte]string{'Z': "java/lang/Boolean", 'B': "java/lang/Byte", 'C': "java/lang/Character",
		'S': "java/lang/Short", 'I': "java/lang/Integer", 'J': "java/lang/Long", 'F': "java/lang/Float",
		'D': "java/lang/Double"}
	if o.Class().Name() != names[kind] {
		return jvm.Value{}, false
	}
	f := o.Class().DeclaredField("value", string(kind))
	if f == nil {
		return jvm.Value{}, false
	}
	return o.Get(f), true
}

// callArgs converts the boxed arguments of an ObjectAccessor invocation
// to the parameter types of m.
func callArgs(t *jvm.Thread, m *jvm.Method, arr *jvm.Object) ([]jvm.Value, error) {
	var args []*jvm.Object
	if arr != nil {
		args = arr.Refs()
	}
	params := m.Params()
	if len(args) != len(params) {
		return nil, t.Throw("java/lang/IllegalArgumentException", "wrong number of arguments")
	}
	vals := make([]jvm.Value, len(args))
	for i, p := range params {
		if p.IsReference() {
			if args[i] != nil {
				c, err := t.TypeClass(m.Class(), p)
				if err != nil {
					return nil, err
				}
				if !args[i].Class().IsSubclassOf(c) {
					return nil, t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
				}
			}
			vals[i] = jvm.Ref(args[i])
			continue
		}
		v, ok := boxed(args[i], p.Kind())
		if !ok {
			return nil, t.Throw("java/lang/IllegalArgumentException", "argument type mismatch")
		}
		vals[i] = v
	}
	return vals, nil
}

// registerObjectAccessor provides org.apache.harmony.misc.accessors's
// ObjectAccessor, through which serialization reads and writes fields and
// makes objects without running their constructors.
func (l *library) registerObjectAccessor(reg func(class, name, desc string, fn jvm.NativeFunc)) {
	const oa = "org/apache/harmony/misc/accessors/ObjectAccessor"
	var ids, refs handles
	classArg := func(t *jvm.Thread, o *jvm.Object) (*jvm.Class, error) {
		c := l.vm.ClassOf(o)
		if c == nil {
			return nil, t.Throw("java/lang/NullPointerException", "")
		}
		return c, nil
	}
	fieldOf := func(t *jvm.Thread, id int64) (*jvm.Field, error) {
		f, _ := ids.get(id).(*jvm.Field)
		if f == nil {
			return nil, t.Throw("java/lang/IllegalArgumentException", "invalid field ID")
		}
		return f, nil
	}
	methodOf := func(t *jvm.Thread, id int64) (*jvm.Method, error) {
		m, _ := ids.get(id).(*jvm.Method)
		if m == nil {
			return nil, t.Throw("java/lang/IllegalArgumentException", "invalid method ID")
		}
		return m, nil
	}
	// lookupField finds a field by name and descriptor in a class or its
	// superclasses, as JNI's GetFieldID does.
	lookupField := func(t *jvm.Thread, a []jvm.Value, static bool) (jvm.Value, error) {
		c, err := classArg(t, a[1].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		if a[2].IsNull() || a[3].IsNull() {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		name, desc := l.vm.GoString(a[2].Ref()), l.vm.GoString(a[3].Ref())
		f := c.LookupField(name, desc)
		if f == nil || f.IsStatic() != static {
			return jvm.Value{}, t.Throw("java/lang/NoSuchFieldError", name)
		}
		return jvm.Long(ids.id(f)), nil
	}
	// The method lookups are static methods, unlike the field lookups.
	lookupMethod := func(t *jvm.Thread, a []jvm.Value, static bool) (jvm.Value, error) {
		c, err := classArg(t, a[0].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		if a[1].IsNull() || a[2].IsNull() {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		name, desc := l.vm.GoString(a[1].Ref()), l.vm.GoString(a[2].Ref())
		var m *jvm.Method
		if name == "<init>" {
			m = c.DeclaredMethod(name, desc)
		} else {
			m = c.LookupMethod(name, desc)
		}
		if m == nil || m.IsStatic() != static {
			return jvm.Value{}, t.Throw("java/lang/NoSuchMethodError", name)
		}
		return jvm.Long(ids.id(m)), nil
	}
	reg(oa, "getFieldID", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/String;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return lookupField(t, a, false)
	})
	reg(oa, "getStaticFieldID", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/String;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return lookupField(t, a, true)
	})
	reg(oa, "getFieldID", "(Ljava/lang/reflect/Field;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if a[1].IsNull() {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		f, _ := a[1].Ref().Native().(*jvm.Field)
		if f == nil {
			return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a field")
		}
		return jvm.Long(ids.id(f)), nil
	})
	reg(oa, "getMethodID0", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/String;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return lookupMethod(t, a, false)
	})
	reg(oa, "getStaticMethodID0", "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/String;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return lookupMethod(t, a, true)
	})
	reg(oa, "getMethodID0", "(Ljava/lang/reflect/Member;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if a[0].IsNull() {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		m, _ := a[0].Ref().Native().(*jvm.Method)
		if m == nil {
			return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a method or constructor")
		}
		return jvm.Long(ids.id(m)), nil
	})

	kinds := []struct {
		name string
		desc string
	}{{"Boolean", "Z"}, {"Byte", "B"}, {"Char", "C"}, {"Short", "S"}, {"Int", "I"}, {"Long", "J"},
		{"Float", "F"}, {"Double", "D"}, {"Object", "Ljava/lang/Object;"}}
	// kindOK reports whether a field of type ft may be accessed with the
	// accessor method for desc.
	kindOK := func(ft jvm.FieldType, desc string) bool {
		if desc[0] == 'L' {
			return ft.IsReference()
		}
		return ft.Kind() == desc[0]
	}
	// valueOK checks a value stored into a reference field.
	valueOK := func(t *jvm.Thread, f *jvm.Field, v jvm.Value) error {
		if !f.Descriptor().IsReference() || v.IsNull() {
			return nil
		}
		c, err := t.TypeClass(f.Class(), f.Descriptor())
		if err != nil {
			return err
		}
		if !v.Ref().Class().IsSubclassOf(c) {
			return t.Throw("java/lang/IllegalArgumentException", "value of the wrong type for "+f.String())
		}
		return nil
	}
	for _, k := range kinds {
		reg(oa, "get"+k.name, "(Ljava/lang/Object;J)"+k.desc, func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			f, err := fieldOf(t, a[2].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			o := a[1].Ref()
			if o == nil {
				return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
			}
			if !o.Class().IsSubclassOf(f.Class()) || f.IsStatic() || !kindOK(f.Descriptor(), k.desc) {
				return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "field of another class or type")
			}
			return o.Get(f), nil
		})
		reg(oa, "set"+k.name, "(Ljava/lang/Object;J"+k.desc+")V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			f, err := fieldOf(t, a[2].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			o := a[1].Ref()
			if o == nil {
				return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
			}
			if !o.Class().IsSubclassOf(f.Class()) || f.IsStatic() || !kindOK(f.Descriptor(), k.desc) {
				return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "field of another class or type")
			}
			if err := valueOK(t, f, a[3]); err != nil {
				return jvm.Value{}, err
			}
			o.Set(f, a[3])
			return jvm.Value{}, nil
		})
		reg(oa, "getStatic"+k.name, "(Ljava/lang/Class;J)"+k.desc, func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			f, err := fieldOf(t, a[2].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			if !f.IsStatic() || !kindOK(f.Descriptor(), k.desc) {
				return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a static field of the type")
			}
			if err := t.Initialize(f.Class()); err != nil {
				return jvm.Value{}, err
			}
			return f.GetStatic(), nil
		})
		reg(oa, "setStatic"+k.name, "(Ljava/lang/Class;J"+k.desc+")V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			f, err := fieldOf(t, a[2].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			if !f.IsStatic() || !kindOK(f.Descriptor(), k.desc) {
				return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a static field of the type")
			}
			if err := valueOK(t, f, a[3]); err != nil {
				return jvm.Value{}, err
			}
			if err := t.Initialize(f.Class()); err != nil {
				return jvm.Value{}, err
			}
			f.SetStatic(a[3])
			return jvm.Value{}, nil
		})
	}

	reg(oa, "hasStaticInitializer", "(Ljava/lang/Class;)Z", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		c, err := classArg(t, a[1].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		return jvm.Bool(c.DeclaredMethod("<clinit>", "()V") != nil), nil
	})
	reg(oa, "allocateObject", "(Ljava/lang/Class;)Ljava/lang/Object;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		c, err := classArg(t, a[1].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		o, err := t.AllocObject(c)
		return jvm.Ref(o), err
	})
	reg(oa, "newInstance", "(Ljava/lang/Class;)Ljava/lang/Object;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		c, err := classArg(t, a[1].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		o, err := t.NewObject(c, "()V")
		return jvm.Ref(o), err
	})
	// newInstance(class, ctor, args) makes an instance of class with a
	// constructor of class or of a superclass, as serialization does for
	// a serializable class with its first non-serializable superclass's.
	reg(oa, "newInstance", "(Ljava/lang/Class;J[Ljava/lang/Object;)Ljava/lang/Object;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		c, err := classArg(t, a[1].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		m, err := methodOf(t, a[2].Long())
		if err != nil {
			return jvm.Value{}, err
		}
		if m.Name() != "<init>" || !c.IsSubclassOf(m.Class()) {
			return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a constructor of the class")
		}
		args, err := callArgs(t, m, a[3].Ref())
		if err != nil {
			return jvm.Value{}, err
		}
		o, err := t.AllocObject(c)
		if err != nil {
			return jvm.Value{}, err
		}
		if _, err := t.Call(m, append([]jvm.Value{jvm.Ref(o)}, args...)...); err != nil {
			return jvm.Value{}, err
		}
		return jvm.Ref(o), nil
	})

	type invokeKind struct {
		suffix, ret string
	}
	for _, k := range []invokeKind{{"Void", "V"}, {"Long", "J"}, {"Object", "Ljava/lang/Object;"}} {
		reg(oa, "invokeStatic"+k.suffix, "(Ljava/lang/Class;J[Ljava/lang/Object;)"+k.ret, func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			m, err := methodOf(t, a[2].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			if !m.IsStatic() {
				return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "not a static method")
			}
			args, err := callArgs(t, m, a[3].Ref())
			if err != nil {
				return jvm.Value{}, err
			}
			return t.Call(m, args...)
		})
		reg(oa, "invokeVirtual"+k.suffix, "(Ljava/lang/Object;J[Ljava/lang/Object;)"+k.ret, func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			m, err := methodOf(t, a[2].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			args, err := callArgs(t, m, a[3].Ref())
			if err != nil {
				return jvm.Value{}, err
			}
			return t.CallVirtual(a[1].Ref(), m.Name(), m.Descriptor(), args...)
		})
		reg(oa, "invokeNonVirtual"+k.suffix, "(Ljava/lang/Class;Ljava/lang/Object;J[Ljava/lang/Object;)"+k.ret, func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			m, err := methodOf(t, a[3].Long())
			if err != nil {
				return jvm.Value{}, err
			}
			if a[2].IsNull() {
				return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
			}
			if m.IsStatic() || !a[2].Ref().Class().IsSubclassOf(m.Class()) {
				return jvm.Value{}, t.Throw("java/lang/IllegalArgumentException", "object is not an instance of declaring class")
			}
			args, err := callArgs(t, m, a[4].Ref())
			if err != nil {
				return jvm.Value{}, err
			}
			return t.Call(m, append([]jvm.Value{a[2]}, args...)...)
		})
	}

	reg(oa, "monitorEnter", "(Ljava/lang/Object;)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return jvm.Value{}, t.MonitorEnter(a[1].Ref())
	})
	reg(oa, "monitorExit", "(Ljava/lang/Object;)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return jvm.Value{}, t.MonitorExit(a[1].Ref())
	})
	reg(oa, "getGlobalReference", "(Ljava/lang/Object;)J", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		return jvm.Long(refs.ref(a[1].Ref())), nil
	})
	reg(oa, "getObjectFromReference", "(J)Ljava/lang/Object;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		o, _ := refs.get(a[1].Long()).(*jvm.Object)
		return jvm.Ref(o), nil
	})
	reg(oa, "releaseGlobalReference", "(J)V", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		refs.release(a[1].Long())
		return jvm.Value{}, nil
	})
}

// registerUnsupported provides the natives of processes and networking,
// which throw: the VM starts no host processes and opens no sockets, and
// host names do not resolve.
func registerUnsupported(reg func(class, name, desc string, fn jvm.NativeFunc)) {
	fail := func(class, msg string) jvm.NativeFunc {
		return func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
			return jvm.Value{}, t.Throw(class, msg)
		}
	}
	nothing := func(*jvm.Thread, []jvm.Value) (jvm.Value, error) { return jvm.Value{}, nil }
	noProcess := fail("java/io/IOException", "the VM does not start processes")
	for _, n := range [][3]string{
		{"SystemProcess", "createImpl", "(Ljava/lang/Process;[[B[[B[B)[J"},
		{"SystemProcess", "waitForCompletionImpl", "()I"},
		{"SystemProcess", "destroyImpl", "()V"},
		{"SystemProcess", "closeImpl", "()V"},
		{"ProcessInputStream", "availableImpl", "()I"},
		{"ProcessInputStream", "closeImpl", "()V"},
		{"ProcessInputStream", "readImpl", "([BIIJ)I"},
		{"ProcessInputStream", "setFDImpl", "(Ljava/io/FileDescriptor;J)V"},
		{"ProcessOutputStream", "closeImpl", "()V"},
		{"ProcessOutputStream", "setFDImpl", "(Ljava/io/FileDescriptor;J)V"},
		{"ProcessOutputStream", "writeImpl", "([BIIJ)V"},
	} {
		reg("org/apache/harmony/luni/internal/process/"+n[0], n[1], n[2], noProcess)
	}
	for _, c := range []string{"SystemProcess", "ProcessInputStream", "ProcessOutputStream"} {
		reg("org/apache/harmony/luni/internal/process/"+c, "oneTimeInitialization", "()V", nothing)
	}

	noNet := fail("java/net/SocketException", "the VM opens no sockets")
	noHost := fail("java/net/UnknownHostException", "the VM does not resolve host names")
	const inet = "java/net/InetAddress"
	reg(inet, "oneTimeInitialization", "(Z)V", nothing)
	reg(inet, "getAliasesByNameImpl", "(Ljava/lang/String;)[Ljava/net/InetAddress;", noHost)
	reg(inet, "getHostByAddrImpl", "([B)Ljava/net/InetAddress;", noHost)
	reg(inet, "getHostByNameImpl", "(Ljava/lang/String;Z)Ljava/net/InetAddress;", noHost)
	reg(inet, "getHostNameImpl", "()Ljava/lang/String;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		o, err := t.NewString("localhost")
		return jvm.Ref(o), err
	})
	reg(inet, "inetAddrImpl", "(Ljava/lang/String;)I", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		if a[0].IsNull() {
			return jvm.Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		var v uint32
		parts := strings.Split(t.VM().GoString(a[0].Ref()), ".")
		if len(parts) != 4 {
			return jvm.Value{}, t.Throw("java/net/UnknownHostException", "")
		}
		for _, p := range parts {
			n := 0
			if p == "" || len(p) > 3 {
				return jvm.Value{}, t.Throw("java/net/UnknownHostException", "")
			}
			for _, c := range p {
				if c < '0' || c > '9' {
					return jvm.Value{}, t.Throw("java/net/UnknownHostException", "")
				}
				n = n*10 + int(c-'0')
			}
			if n > 255 {
				return jvm.Value{}, t.Throw("java/net/UnknownHostException", "")
			}
			v = v<<8 | uint32(n)
		}
		return jvm.Int(int32(v)), nil
	})
	reg(inet, "inetNtoaImpl", "(I)Ljava/lang/String;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		v := uint32(a[0].Int())
		var sb strings.Builder
		for i := 3; i >= 0; i-- {
			sb.WriteString(itoa(int(v >> (8 * i) & 0xff)))
			if i > 0 {
				sb.WriteByte('.')
			}
		}
		o, err := t.NewString(sb.String())
		return jvm.Ref(o), err
	})

	const ni = "java/net/NetworkInterface"
	reg(ni, "getNetworkInterfacesImpl", "()[Ljava/net/NetworkInterface;", func(t *jvm.Thread, a []jvm.Value) (jvm.Value, error) {
		arr, err := newArrayOf(t, "[Ljava/net/NetworkInterface;", nil)
		return jvm.Ref(arr), err
	})
	for _, n := range [][2]string{
		{"getHardwareAddressImpl", "(Ljava/lang/String;I)[B"},
		{"getInterfaceAddressesImpl", "(Ljava/lang/String;I)[Ljava/net/InterfaceAddress;"},
		{"getMTUImpl", "(Ljava/lang/String;I)I"},
		{"isLoopbackImpl", "(Ljava/lang/String;I)Z"},
		{"isPoint2PointImpl", "(Ljava/lang/String;I)Z"},
		{"isUpImpl", "(Ljava/lang/String;I)Z"},
		{"supportMulticastImpl", "(Ljava/lang/String;I)Z"},
	} {
		reg(ni, n[0], n[1], noNet)
	}
	registerNoSockets(reg, noNet)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
