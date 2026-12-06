// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package jvm

import (
	"fmt"
	"io/fs"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The natives of the kernel classes: the classes a class library leaves
// to the VM (Object, Class, Thread, ClassLoader, reflection, references),
// in the form the jvm/harmony package's kernel gives them, plus the
// natives of org.apache.harmony.kernel.vm, its interface to the VM. They
// need the VM's internals (the Java stack, class layouts, loaders), which
// is why they are here rather than in the library's package.

// Thread states for Thread.getState0.
const (
	stateEnded        = 0
	stateRunning      = 1
	stateBlocked      = 2
	stateWaiting      = 3
	stateTimedWaiting = 4
)

// setState records what the thread is blocked in and returns a function
// that marks it running again.
func (t *Thread) setState(s int32) func() {
	t.state.Store(s)
	return func() { t.state.Store(stateRunning) }
}

// isReflectCall reports whether m is the native method through which
// reflection calls a method or constructor.
func (vm *VM) isReflectCall(m *Method) bool {
	if m.class.loader != vm.boot {
		return false
	}
	return m.class.name == "java/lang/reflect/Method" && m.name == "invoke0" ||
		m.class.name == "java/lang/reflect/Constructor" && m.name == "newInstance0"
}

// isReflectEntry reports whether m is the public method that calls a
// reflection native: Method.invoke or Constructor.newInstance.
func (vm *VM) isReflectEntry(m *Method) bool {
	if m.class.loader != vm.boot {
		return false
	}
	return m.class.name == "java/lang/reflect/Method" && m.name == "invoke" ||
		m.class.name == "java/lang/reflect/Constructor" && m.name == "newInstance"
}

// isDoPrivileged reports whether m is one of AccessController's
// doPrivileged methods.
func (vm *VM) isDoPrivileged(m *Method) bool {
	return m.class.loader == vm.boot && m.class.name == "java/security/AccessController" && m.name == "doPrivileged"
}

// walkCallers calls fn with the frames of t's stack from the caller of
// the running native method toward the oldest, until fn returns false.
// The frames of reflective calls in progress are left out: a method called
// through Method.invoke sees the caller of invoke as its caller.
func (t *Thread) walkCallers(fn func(f *frame) bool) {
	for i := len(t.frames) - 2; i >= 0; i-- {
		f := t.frames[i]
		if t.vm.isReflectCall(f.m) {
			if i > 0 && t.vm.isReflectEntry(t.frames[i-1].m) {
				i--
			}
			continue
		}
		if !fn(f) {
			return
		}
	}
}

// stackClass returns the class of the method depth frames up from the
// caller of the running native method (0: the caller), or nil.
func (t *Thread) stackClass(depth int) *Class {
	var c *Class
	if depth < 0 {
		return nil
	}
	t.walkCallers(func(f *frame) bool {
		if depth == 0 {
			c = f.m.class
			return false
		}
		depth--
		return true
	})
	return c
}

// mirrorOrNull returns the Class object of c, or null for nil.
func (t *Thread) mirrorOrNull(c *Class) (Value, error) {
	if c == nil {
		return Null, nil
	}
	m, err := t.vm.mirror(t, c)
	return Ref(m), err
}

// classArray makes a Class[] of the Class objects of cs.
func (t *Thread) classArray(cs []*Class) (*Object, error) {
	cc, err := t.classClass()
	if err != nil {
		return nil, err
	}
	arr, err := t.newArray(cc.arrayOf(), len(cs))
	if err != nil {
		return nil, err
	}
	elems := arr.data.([]*Object)
	for i, c := range cs {
		if elems[i], err = t.vm.mirror(t, c); err != nil {
			return nil, err
		}
	}
	return arr, nil
}

// classClass returns java.lang.Class.
func (t *Thread) classClass() (*Class, error) {
	if cc := t.vm.classCls.Load(); cc != nil {
		return cc, nil
	}
	cc, err := t.vm.boot.load(t, "java/lang/Class")
	if err != nil {
		return nil, t.vm.missingCore("java/lang/Class", err)
	}
	return cc, nil
}

// objectArray makes an Object[] holding vals.
func (t *Thread) objectArray(vals ...*Object) (*Object, error) {
	arr, err := t.newArray(t.vm.objectClass.arrayOf(), len(vals))
	if err != nil {
		return nil, err
	}
	copy(arr.data.([]*Object), vals)
	return arr, nil
}

// stringOrNull makes a String, or returns nil for "".
func (t *Thread) stringOrNull(s string) (*Object, error) {
	if s == "" {
		return nil, nil
	}
	return t.NewString(s)
}

// typeClass returns the class of a field type as l resolves it.
func (l *Loader) typeClass(t *Thread, ft FieldType) (*Class, error) {
	switch ft.Kind() {
	case 'L':
		return l.load(t, ft.ClassName())
	case '[':
		return l.arrayClass(t, string(ft))
	}
	return l.vm.primitive(ft.Kind()), nil
}

// definingLoader returns the loader that defined c, the element class's
// for an array class.
func (c *Class) definingLoader() *Loader {
	for c.elem != nil {
		c = c.elem
	}
	return c.loader
}

// mirrorArg returns the class a Class argument stands for, throwing
// NullPointerException for null.
func (t *Thread) mirrorArg(o *Object) (*Class, error) {
	c := t.vm.classOfMirror(o)
	if c == nil {
		return nil, t.Throw("java/lang/NullPointerException", "")
	}
	return c, nil
}

func (vm *VM) registerKernel(reg func(class, name, desc string, fn NativeFunc)) {
	const kvm = "org/apache/harmony/kernel/vm/VM"
	reg(kvm, "getStackClass", "(I)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		return t.mirrorOrNull(t.stackClass(int(a[0].Int())))
	})
	reg(kvm, "loaderOf", "(Ljava/lang/Class;)Ljava/lang/ClassLoader;", func(t *Thread, a []Value) (Value, error) {
		c, err := t.mirrorArg(a[0].r)
		if err != nil {
			return Value{}, err
		}
		o, err := t.vm.loaderObject(t, c.definingLoader())
		return Ref(o), err
	})
	reg(kvm, "intern", "(Ljava/lang/String;)Ljava/lang/String;", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		o, err := t.vm.intern(t, t.vm.GoString(a[0].r))
		return Ref(o), err
	})
	reg(kvm, "dumpString", "(Ljava/lang/String;)V", func(t *Thread, a []Value) (Value, error) {
		s := "null"
		if a[0].r != nil {
			s = t.vm.GoString(a[0].r)
		}
		fmt.Fprint(t.vm.stderr, s) //nolint:errcheck // a debugging aid
		return Value{}, nil
	})
	reg(kvm, "findBootstrapClass", "(Ljava/lang/String;)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		return findClassNamed(t, t.vm.boot, a[0].r, true)
	})
	reg(kvm, "bootResource", "(Ljava/lang/String;)Ljava/net/URL;", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		urls := t.vm.boot.resourceURLs(t.vm.GoString(a[0].r), true)
		if len(urls) == 0 {
			return Null, nil
		}
		o, err := t.newURL(urls[0])
		return Ref(o), err
	})
	reg(kvm, "readResource", "(Ljava/lang/String;Ljava/lang/String;)[B", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil || a[1].r == nil {
			return Null, nil
		}
		data, ok := t.vm.readResource(t.vm.GoString(a[0].r), t.vm.GoString(a[1].r))
		if !ok {
			return Null, nil
		}
		arr, err := t.newArray(t.vm.primitive('B').arrayOf(), len(data))
		if err != nil {
			return Value{}, err
		}
		b := arr.data.([]int8)
		for i, v := range data {
			b[i] = int8(v)
		}
		return Ref(arr), nil
	})
	reg(kvm, "bootPackageNames", "()[Ljava/lang/String;", func(t *Thread, a []Value) (Value, error) {
		seen := map[string]bool{}
		t.vm.boot.mu.Lock()
		for _, c := range t.vm.boot.classes {
			if c.elem == nil && c.prim == 0 && c.loader == t.vm.boot && c.pkg != "" {
				seen[internalToJava(c.pkg)] = true
			}
		}
		t.vm.boot.mu.Unlock()
		names := make([]string, 0, len(seen))
		for n := range seen {
			names = append(names, n)
		}
		slices.Sort(names)
		arr, err := t.stringArray(names)
		return Ref(arr), err
	})
	reg(kvm, "descriptorOf", "(Ljava/lang/reflect/Member;)Ljava/lang/String;", func(t *Thread, a []Value) (Value, error) {
		if a[0].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		var desc string
		switch p := a[0].r.data.(type) {
		case *Field:
			desc = p.desc
		case *Method:
			desc = p.desc
		default:
			return Value{}, t.Throw("java/lang/IllegalArgumentException", "not a member made by the VM")
		}
		o, err := t.NewString(desc)
		return Ref(o), err
	})
	reg(kvm, "canAccess", "(Ljava/lang/Class;Ljava/lang/Class;ILjava/lang/Object;)Z", func(t *Thread, a []Value) (Value, error) {
		caller := t.vm.classOfMirror(a[0].r)
		declaring, err := t.mirrorArg(a[1].r)
		if err != nil {
			return Value{}, err
		}
		return Bool(caller.canUseMember(declaring, AccessFlags(a[2].Int()), a[3].r)), nil
	})

	// java.lang.Class: what the kernel's Class builds its reflection on.
	reg("java/lang/Class", "getStackClasses", "(IZ)[Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		maxDepth, stopAtPrivileged := int(a[0].Int()), a[1].Bool()
		var cs []*Class
		skip := 1 // the caller of getStackClasses
		t.walkCallers(func(f *frame) bool {
			if skip > 0 {
				skip--
				return true
			}
			if stopAtPrivileged && t.vm.isDoPrivileged(f.m) {
				return false
			}
			if maxDepth >= 0 && len(cs) >= maxDepth {
				return false
			}
			cs = append(cs, f.m.class)
			return true
		})
		arr, err := t.classArray(cs)
		return Ref(arr), err
	})
	reg("java/lang/Class", "getInterfaces0", "()[Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		if err := c.link(t); err != nil {
			return Value{}, err
		}
		arr, err := t.classArray(c.interfaces)
		return Ref(arr), err
	})
	reg("java/lang/Class", "getModifiers0", "()I", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		if c.elem != nil || c.prim != 0 {
			return Int(int32(c.modifiers())), nil
		}
		return Int(int32(c.flags &^ AccSuper)), nil
	})
	reg("java/lang/Class", "getGenericSignature0", "()Ljava/lang/String;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		if c.file == nil {
			return Null, nil
		}
		o, err := t.stringOrNull(c.file.Signature)
		return Ref(o), err
	})
	reg("java/lang/Class", "getInnerClassInfo0", "()[Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		ic := c.innerClassEntry()
		if ic == nil {
			return Null, nil
		}
		var outer *Object
		if ic.Outer != "" {
			oc, err := c.loader.load(t, ic.Outer)
			if err != nil {
				return Value{}, err
			}
			if outer, err = t.vm.mirror(t, oc); err != nil {
				return Value{}, err
			}
		}
		name, err := t.stringOrNull(ic.Name)
		if err != nil {
			return Value{}, err
		}
		arr, err := t.objectArray(outer, name)
		return Ref(arr), err
	})
	reg("java/lang/Class", "getEnclosingMethodInfo0", "()[Ljava/lang/Object;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		if c.file == nil || c.file.EnclosingMethod == nil {
			return Null, nil
		}
		em := c.file.EnclosingMethod
		oc, err := c.loader.load(t, em.Class)
		if err != nil {
			return Value{}, err
		}
		outer, err := t.vm.mirror(t, oc)
		if err != nil {
			return Value{}, err
		}
		name, err := t.stringOrNull(em.Name)
		if err != nil {
			return Value{}, err
		}
		desc, err := t.stringOrNull(em.Descriptor)
		if err != nil {
			return Value{}, err
		}
		arr, err := t.objectArray(outer, name, desc)
		return Ref(arr), err
	})
	reg("java/lang/Class", "getDeclaredClasses0", "()[Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		c := t.vm.classOfMirror(a[0].r)
		var cs []*Class
		if c.file != nil {
			for _, ic := range c.file.InnerClasses {
				if ic.Outer != c.name || ic.Inner == c.name {
					continue
				}
				inner, err := c.loader.load(t, ic.Inner)
				if err != nil {
					return Value{}, err
				}
				cs = append(cs, inner)
			}
		}
		arr, err := t.classArray(cs)
		return Ref(arr), err
	})

	// java.lang.System, Runtime, Thread and the atomics.
	reg("java/lang/System", "getPropertyList", "()[Ljava/lang/String;", func(t *Thread, a []Value) (Value, error) {
		arr, err := t.stringArray(t.vm.propertyList())
		return Ref(arr), err
	})
	setStream := func(name, desc string) NativeFunc {
		return func(t *Thread, a []Value) (Value, error) {
			sys, err := t.vm.boot.load(t, "java/lang/System")
			if err != nil {
				return Value{}, err
			}
			f := sys.DeclaredField(name, desc)
			if f == nil || !f.IsStatic() {
				return Value{}, t.vm.missingCore("java/lang/System."+name, nil)
			}
			sys.putStatic(f, a[0])
			return Value{}, nil
		}
	}
	reg("java/lang/System", "setIn0", "(Ljava/io/InputStream;)V", setStream("in", "Ljava/io/InputStream;"))
	reg("java/lang/System", "setOut0", "(Ljava/io/PrintStream;)V", setStream("out", "Ljava/io/PrintStream;"))
	reg("java/lang/System", "setErr0", "(Ljava/io/PrintStream;)V", setStream("err", "Ljava/io/PrintStream;"))
	reg("java/lang/Runtime", "builtinLibrary", "(Ljava/lang/String;)Z", func(t *Thread, a []Value) (Value, error) {
		// No libraries by default; a class library's Go package that
		// provides the natives of some replaces this.
		return Bool(false), nil
	})
	reg("java/lang/Thread", "getState0", "()I", func(t *Thread, a []Value) (Value, error) {
		th, _ := a[0].r.data.(*Thread)
		if th == nil || !th.alive.Load() {
			return Int(stateEnded), nil
		}
		s := th.state.Load()
		if s == 0 {
			s = stateRunning
		}
		return Int(s), nil
	})
	// String.hashCode, without the cache Harmony's String has: writing
	// it from several threads would be a data race.
	reg("java/lang/String", "hashCode", "()I", func(t *Thread, a []Value) (Value, error) {
		var h int32
		for _, c := range t.vm.stringChars(a[0].r) {
			h = 31*h + int32(c)
		}
		return Int(h), nil
	})
	reg("java/util/concurrent/atomic/AtomicLong", "VMSupportsCS8", "()Z", func(t *Thread, a []Value) (Value, error) {
		return Bool(true), nil
	})
	reg("java/lang/Float", "floatToIntBits", "(F)I", func(t *Thread, a []Value) (Value, error) {
		f := a[0].Float()
		if f != f {
			return Int(0x7fc00000), nil
		}
		return Int(int32(math.Float32bits(f))), nil
	})
	reg("java/lang/Double", "doubleToLongBits", "(D)J", func(t *Thread, a []Value) (Value, error) {
		d := a[0].Double()
		if d != d {
			return Long(0x7ff8000000000000), nil
		}
		return Long(int64(math.Float64bits(d))), nil
	})

	// org.apache.harmony.kernel.vm.Threads: LockSupport's park.
	const threads = "org/apache/harmony/kernel/vm/Threads"
	reg(threads, "unpark", "(Ljava/lang/Thread;)V", func(t *Thread, a []Value) (Value, error) {
		if a[1].r == nil {
			return Value{}, nil
		}
		if th, _ := a[1].r.data.(*Thread); th != nil {
			th.unpark()
		}
		return Value{}, nil
	})
	reg(threads, "parkFor", "(J)V", func(t *Thread, a []Value) (Value, error) {
		ns := a[1].n
		if ns < 0 {
			return Value{}, nil
		}
		done := t.setState(stateWaiting)
		if ns > 0 {
			done = t.setState(stateTimedWaiting)
		}
		defer done()
		return Value{}, t.parkLock(time.Duration(ns))
	})
	reg(threads, "parkUntil", "(J)V", func(t *Thread, a []Value) (Value, error) {
		d := time.Until(time.UnixMilli(a[1].n))
		if d <= 0 {
			return Value{}, nil
		}
		defer t.setState(stateTimedWaiting)()
		return Value{}, t.parkLock(d)
	})

	// java.security.AccessController.
	reg("java/security/AccessController", "initializeInternal", "()V", func(*Thread, []Value) (Value, error) {
		return Value{}, nil
	})
	reg("java/security/AccessController", "getProtectionDomains", "(I)[Ljava/lang/Object;", protectionDomains)

	reg("java/lang/reflect/Proxy", "defineClassImpl", "(Ljava/lang/ClassLoader;Ljava/lang/String;[B)Ljava/lang/Class;", func(t *Thread, a []Value) (Value, error) {
		if a[1].r == nil || a[2].r == nil {
			return Value{}, t.Throw("java/lang/NullPointerException", "")
		}
		// Harmony passes the internal form of the name.
		name, ok := binaryName(strings.ReplaceAll(t.vm.GoString(a[1].r), "/", "."))
		if !ok {
			return Value{}, t.Throw("java/lang/IllegalArgumentException", t.vm.GoString(a[1].r))
		}
		l := t.vm.boot
		if a[0].r != nil {
			l = t.vm.loaderFor(a[0].r)
		}
		src := a[2].r.Bytes()
		data := make([]byte, len(src))
		for i, v := range src {
			data[i] = byte(v)
		}
		c, err := l.defineRecorded(t, name, data)
		if err != nil {
			return Value{}, err
		}
		m, err := t.vm.mirror(t, c)
		return Ref(m), err
	})

	vm.registerReflect(reg)
	vm.registerObjects(reg)
	vm.registerReferences(reg)
	vm.registerAnnotations(reg)
}

// parkLock is LockSupport.park: park until unparked, interrupted (which
// leaves the flag set), the timeout passes (0: none) or the thread stops.
func (t *Thread) parkLock(d time.Duration) error {
	err := t.park(d)
	if err == errInterrupted {
		return nil
	}
	return err
}

// innerClassEntry returns the entry of the class's own InnerClasses
// attribute that describes it, or nil.
func (c *Class) innerClassEntry() *InnerClass {
	if c.file == nil {
		return nil
	}
	for i := range c.file.InnerClasses {
		if ic := &c.file.InnerClasses[i]; ic.Inner == c.name {
			return ic
		}
	}
	return nil
}

// canUseMember reports whether code in c (nil: Go code, which may use
// anything) may use a member of d with the given modifiers on target, the
// object of an instance member (nil for a static member or constructor),
// as reflection checks it: d must be accessible to c, then the member by
// its access flags, and a protected instance member of a class in another
// package only on an object of c's class or a subclass.
func (c *Class) canUseMember(d *Class, flags AccessFlags, target *Object) bool {
	if c == nil || c == d {
		return true
	}
	if !d.flags.Has(AccPublic) && !c.samePackage(d) {
		return false
	}
	if !c.canAccessMember(d, flags) {
		return false
	}
	if flags.Has(AccProtected) && !flags.Has(AccStatic) && target != nil && !c.samePackage(d) {
		return target.class.assignableTo(c)
	}
	return true
}

// protectionDomains is AccessController.getProtectionDomains(depth): the
// AccessControlContext in force followed by the protection domains of the
// classes on the stack from depth frames up (0: the caller) to the caller
// of the first doPrivileged, null-terminated. Bootstrap classes and those
// of Go loaders, which have no protection domain, have every permission
// and are left out.
func protectionDomains(t *Thread, a []Value) (Value, error) {
	depth := int(a[0].Int())
	var classes []*Class
	var context *Object
	privileged := false
	t.walkCallers(func(f *frame) bool {
		if depth > 0 {
			depth--
			return true
		}
		if privileged {
			classes = append(classes, f.m.class) // the caller of doPrivileged
			return false
		}
		if t.vm.isDoPrivileged(f.m) {
			privileged = true
			if strings.Contains(f.m.desc, "Ljava/security/AccessControlContext;") && len(f.locals) > 1 {
				context = f.locals[1].r
			}
			return true
		}
		classes = append(classes, f.m.class)
		return true
	})
	if !privileged && t.obj != nil {
		if f := t.obj.class.lookupField("inheritedAccessControlContext", "Ljava/security/AccessControlContext;"); f != nil && !f.IsStatic() {
			context = t.obj.getField(f).r
		}
	}
	out := []*Object{context}
	for _, c := range classes {
		c = c.elementClass()
		if c.loader == t.vm.boot {
			continue
		}
		pd, err := t.protectionDomain(c)
		if err != nil {
			return Value{}, err
		}
		if pd != nil && !slices.Contains(out[1:], pd) {
			out = append(out, pd)
		}
	}
	arr, err := t.objectArray(append(out, nil)...)
	return Ref(arr), err
}

// elementClass returns the innermost element class of an array class, or
// c itself.
func (c *Class) elementClass() *Class {
	for c.elem != nil {
		c = c.elem
	}
	return c
}

// protectionDomain returns the ProtectionDomain the class library recorded
// for c when its loader defined it, or nil.
func (t *Thread) protectionDomain(c *Class) (*Object, error) {
	m, err := t.vm.mirror(t, c)
	if err != nil {
		return nil, err
	}
	f := m.class.lookupField("protectionDomain", "Ljava/security/ProtectionDomain;")
	if f == nil || f.IsStatic() {
		return nil, nil
	}
	return m.getField(f).r, nil
}

// propertyList returns the system properties the VM sets, as name, value
// pairs: those describing the VM and the platform, then
// Options.Properties, which override them.
func (vm *VM) propertyList() []string {
	osName := map[string]string{"darwin": "Mac OS X", "linux": "Linux", "windows": "Windows", "freebsd": "FreeBSD",
		"netbsd": "NetBSD", "openbsd": "OpenBSD", "js": "JavaScript", "wasip1": "WASI"}[runtime.GOOS]
	if osName == "" {
		osName = runtime.GOOS
	}
	arch := map[string]string{"amd64": "amd64", "386": "x86", "arm64": "aarch64", "arm": "arm"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	props := map[string]string{
		"java.vm.name":    "media jvm",
		"java.vm.vendor":  "The Media Authors",
		"java.vm.version": "1.0",
		"java.vm.info":    "interpreted mode",
		"os.name":         osName,
		"os.arch":         arch,
		"os.version":      "",
	}
	for k, v := range vm.props {
		props[k] = v
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, 2*len(keys))
	for _, k := range keys {
		out = append(out, k, props[k])
	}
	return out
}

// Resources of Go loaders are named by jvm: URLs, which the class
// library's handler for the protocol reads through VM.readResource:
// jvm://boot-<i>/<name> for the bootstrap loader and
// jvm://loader<id>-<i>/<name> for other Go loaders, where i is the index
// of the file system in the loader's path.

// resourceHost returns the host of the jvm: URLs of l's resources in its
// i'th file system.
func (l *Loader) resourceHost(i int) string {
	if l == l.vm.boot {
		return "boot-" + strconv.Itoa(i)
	}
	return "loader" + strconv.FormatInt(l.id, 10) + "-" + strconv.Itoa(i)
}

// resourceURLs returns the jvm: URLs of the resource name in l's path, in
// path order; only the first if first is set.
func (l *Loader) resourceURLs(name string, first bool) []string {
	name = strings.TrimPrefix(name, "/")
	if !fs.ValidPath(name) || name == "." {
		return nil
	}
	var urls []string
	for i, fsys := range l.path {
		if fi, err := fs.Stat(fsys, name); err != nil || fi.IsDir() {
			continue
		}
		urls = append(urls, "jvm://"+l.resourceHost(i)+"/"+name)
		if first {
			break
		}
	}
	return urls
}

// readResource reads the resource a jvm: URL's host and path name.
func (vm *VM) readResource(host, path string) ([]byte, bool) {
	var l *Loader
	var idx string
	if rest, ok := strings.CutPrefix(host, "boot-"); ok {
		l, idx = vm.boot, rest
	} else if rest, ok := strings.CutPrefix(host, "loader"); ok {
		id, i, ok := strings.Cut(rest, "-")
		if !ok {
			return nil, false
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return nil, false
		}
		if l = vm.loaderByID(n); l == nil {
			return nil, false
		}
		idx = i
	} else {
		return nil, false
	}
	i, err := strconv.Atoi(idx)
	if err != nil || i < 0 || i >= len(l.path) {
		return nil, false
	}
	name := strings.TrimPrefix(path, "/")
	if !fs.ValidPath(name) {
		return nil, false
	}
	data, err := fs.ReadFile(l.path[i], name)
	if err != nil {
		return nil, false
	}
	return data, true
}

// newURL makes a java.net.URL from a string.
func (t *Thread) newURL(s string) (*Object, error) {
	c, err := t.vm.boot.load(t, "java/net/URL")
	if err != nil {
		return nil, err
	}
	str, err := t.NewString(s)
	if err != nil {
		return nil, err
	}
	return t.NewObject(c, "(Ljava/lang/String;)V", Ref(str))
}
