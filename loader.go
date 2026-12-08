// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"
	"weak"
)

// A Loader is a class loader (JVMS §5.3). Every class is defined by one
// loader, and a class's identity is its name together with that loader.
//
// The VM has a bootstrap loader, which reads Options.BootClassPath, and an
// application loader, which reads Options.ClassPath after asking the
// bootstrap loader. NewLoader makes more loaders of the same kind over other
// file systems; Java code makes loaders by subclassing java.lang.ClassLoader,
// and those load classes by calling the Java object's loadClass method.
type Loader struct {
	vm     *VM
	id     int64 // names the loader in the jvm: URLs of its resources
	name   string
	parent *Loader // nil for the bootstrap loader and Java loaders
	path   []fs.FS // where a Go-side loader finds class files
	object *Object // the java.lang.ClassLoader of a Java loader
	mirror *Object // the object Java code sees for a Go loader (vm.loaderMu)
	mu     sync.Mutex
	// classes holds every class this loader has been recorded as an
	// initiating loader of (JVMS §5.3), which includes those it defined.
	classes map[string]*Class
	pending map[string]*loading
}

// loading is a class being loaded or defined by a loader.
type loading struct {
	thread *Thread
	define bool // defineClass, as opposed to loadClass
	done   chan struct{}
}

func newLoader(vm *VM, name string, parent *Loader, path []fs.FS) *Loader {
	l := &Loader{vm: vm, id: vm.nextLoaderID.Add(1), name: name, parent: parent, path: path,
		classes: map[string]*Class{}, pending: map[string]*loading{}}
	if len(path) > 0 {
		vm.loaderMu.Lock()
		vm.loaderIDs[l.id] = weak.Make(l)
		vm.loaderMu.Unlock()
	}
	return l
}

// Name returns a description of the loader for messages.
func (l *Loader) Name() string { return l.name }

// Parent returns the loader this loader asks first, or nil.
func (l *Loader) Parent() *Loader { return l.parent }

// Object returns the java.lang.ClassLoader object of the loader: the
// object of a loader made by Java code, or for a loader made in Go the one
// the VM made when Java code first asked for it (nil before then, and
// always nil for the bootstrap loader).
func (l *Loader) Object() *Object {
	l.vm.loaderMu.Lock()
	defer l.vm.loaderMu.Unlock()
	return l.javaObject()
}

func (l *Loader) javaObject() *Object {
	if l.object != nil {
		return l.object
	}
	return l.mirror
}

// LoadClass loads the class with the given binary name in internal form
// (such as "java/lang/String") or array descriptor (such as "[I") using the
// loader, defining it from a class file if needed. It does not initialize
// the class.
func (l *Loader) LoadClass(ctx context.Context, name string) (*Class, error) {
	var c *Class
	err := l.vm.withThread(ctx, func(t *Thread) error {
		var err error
		c, err = l.load(t, name)
		if err != nil {
			return t.vm.toJava(t, err)
		}
		return nil
	})
	return c, err
}

// A linkError is a failure to load, link or initialize a class, before it is
// turned into a Java exception of the named class. Keeping it as Go data
// lets loading fail before the exception classes themselves are loaded, and
// lets resolution failures be remembered and repeated.
type linkError struct {
	class string // binary name of the Java exception class
	msg   string
	cause *Object // the Java exception that caused this one, if any
}

func (e *linkError) Error() string {
	return strings.ReplaceAll(e.class, "/", ".") + ": " + e.msg
}

func linkErrorf(class, format string, args ...any) *linkError {
	return &linkError{class: class, msg: fmt.Sprintf(format, args...)}
}

// notFound reports a class a loader could not find. It becomes a
// NoClassDefFoundError when resolving and a ClassNotFoundException in
// Class.forName.
func notFound(name string) *linkError {
	return &linkError{class: "java/lang/NoClassDefFoundError", msg: name}
}

// loaderNotFound returns the ClassNotFoundException a Java loader threw
// for a class it could not find, or nil. Class.forName and
// ClassLoader.loadClass rethrow it, where resolution reports a
// NoClassDefFoundError caused by it.
func loaderNotFound(err error) *Object {
	var le *linkError
	if errors.As(err, &le) && le.class == "java/lang/NoClassDefFoundError" && le.cause != nil &&
		le.cause.class.isSubclassOfName("java/lang/ClassNotFoundException") {
		return le.cause
	}
	return nil
}

func isNotFound(err error) bool {
	var le *linkError
	return errors.As(err, &le) && le.class == "java/lang/NoClassDefFoundError" && le.cause == nil && !strings.Contains(le.msg, " ")
}

// load loads a class with l as the initiating loader.
func (l *Loader) load(t *Thread, name string) (*Class, error) {
	if strings.HasPrefix(name, "[") {
		return l.arrayClass(t, name)
	}
	for {
		l.mu.Lock()
		if c := l.classes[name]; c != nil {
			l.mu.Unlock()
			return c, nil
		}
		if p := l.pending[name]; p != nil {
			l.mu.Unlock()
			if p.thread == t {
				return nil, linkErrorf("java/lang/ClassCircularityError", "%s", strings.ReplaceAll(name, "/", "."))
			}
			// Another thread is loading it: wait, then look again.
			if err := t.waitChan(p.done); err != nil {
				return nil, err
			}
			continue
		}
		p := &loading{thread: t, done: make(chan struct{})}
		l.pending[name] = p
		l.mu.Unlock()

		c, err := l.find(t, name)

		if err == nil {
			err = l.vm.constraints.record(l, c)
		}
		l.mu.Lock()
		delete(l.pending, name)
		if err == nil {
			if old := l.classes[name]; old != nil && old != c {
				err = linkErrorf("java/lang/LinkageError", "loader %s attempted duplicate class definition for %s", l.name, name)
			} else {
				l.classes[name] = c
			}
		}
		close(p.done)
		l.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return c, nil
	}
}

// find delegates to the parent loader, then looks for the class itself.
func (l *Loader) find(t *Thread, name string) (*Class, error) {
	if l.object != nil {
		return l.loadJava(t, name)
	}
	if l.parent != nil {
		c, err := l.parent.load(t, name)
		if err == nil || !isNotFound(err) {
			return c, err
		}
	}
	data, err := l.readClass(name)
	if err != nil {
		return nil, err
	}
	return l.define(t, name, data)
}

// readClass reads name.class from the first path entry that has it.
func (l *Loader) readClass(name string) ([]byte, error) {
	file := name + ".class"
	if !fs.ValidPath(file) {
		return nil, notFound(name)
	}
	limit := l.vm.limits.MaxClassFileSize
	for _, fsys := range l.path {
		f, err := fsys.Open(file)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
		cerr := f.Close()
		if err == nil {
			err = cerr
		}
		if err != nil {
			return nil, linkErrorf("java/lang/NoClassDefFoundError", "%s: %v", name, err)
		}
		if len(data) > limit {
			return nil, linkErrorf("java/lang/ClassFormatError", "%s is larger than %d bytes", name, limit)
		}
		return data, nil
	}
	return nil, notFound(name)
}

// loadJava loads a class through the loadClass method of a Java loader.
func (l *Loader) loadJava(t *Thread, name string) (*Class, error) {
	jname, err := t.NewString(strings.ReplaceAll(name, "/", "."))
	if err != nil {
		return nil, err
	}
	v, err := t.CallVirtual(l.object, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;", Ref(jname))
	if err != nil {
		var ex *Exception
		if errors.As(err, &ex) && ex.Object.class.isSubclassOfName("java/lang/ClassNotFoundException") {
			return nil, &linkError{class: "java/lang/NoClassDefFoundError", msg: name, cause: ex.Object}
		}
		return nil, err
	}
	c := t.vm.classOfMirror(v.Ref())
	if c == nil {
		return nil, notFound(name)
	}
	if c.name != name {
		return nil, linkErrorf("java/lang/NoClassDefFoundError", "%s (loadClass returned %s)", name, c.name)
	}
	return c, nil
}

// DefineClass defines a class from class-file bytes with l as its defining
// loader, as java.lang.ClassLoader.defineClass does. name may be "" to take
// the name from the class file.
func (l *Loader) DefineClass(ctx context.Context, name string, data []byte) (*Class, error) {
	var c *Class
	err := l.vm.withThread(ctx, func(t *Thread) error {
		var err error
		c, err = l.defineRecorded(t, name, data)
		if err != nil {
			return t.vm.toJava(t, err)
		}
		return nil
	})
	return c, err
}

// defineRecorded defines a class and records l as its initiating loader.
func (l *Loader) defineRecorded(t *Thread, name string, data []byte) (*Class, error) {
	if name == "" {
		cf, err := ParseClassFile(data)
		if err != nil {
			return nil, classFileError(err)
		}
		name = cf.ThisClass
	}
	duplicate := func() error {
		return linkErrorf("java/lang/LinkageError", "loader %s attempted duplicate class definition for %s", l.name, name)
	}
	// A Java loader defines a class inside its loadClass, which runs while
	// the VM has the class marked as being loaded by this thread: that
	// definition is the one the load is waiting for.
	var p *loading
	for {
		l.mu.Lock()
		if l.classes[name] != nil {
			l.mu.Unlock()
			return nil, duplicate()
		}
		q := l.pending[name]
		if q == nil {
			p = &loading{thread: t, define: true, done: make(chan struct{})}
			l.pending[name] = p
			l.mu.Unlock()
			break
		}
		l.mu.Unlock()
		if q.thread == t {
			if q.define {
				return nil, duplicate()
			}
			break // nested in this thread's load of the class
		}
		if err := t.waitChan(q.done); err != nil {
			return nil, err
		}
	}
	c, err := l.define(t, name, data)
	if err == nil {
		err = l.vm.constraints.record(l, c)
	}
	l.mu.Lock()
	if err == nil {
		l.classes[name] = c
	}
	if p != nil {
		delete(l.pending, name)
		close(p.done)
	}
	l.mu.Unlock()
	return c, err
}

func classFileError(err error) error {
	var ve *VersionError
	if errors.As(err, &ve) {
		return linkErrorf("java/lang/UnsupportedClassVersionError", "%v", err)
	}
	return linkErrorf("java/lang/ClassFormatError", "%v", err)
}

// define creates a class from a class file (JVMS §5.3.5): parsing, loading
// the superclass and interfaces, and laying out fields.
func (l *Loader) define(t *Thread, name string, data []byte) (*Class, error) {
	vm := l.vm
	if len(data) > vm.limits.MaxClassFileSize {
		return nil, linkErrorf("java/lang/ClassFormatError", "%s is larger than %d bytes", name, vm.limits.MaxClassFileSize)
	}
	cf, err := ParseClassFile(data)
	if err != nil {
		return nil, linkErrorf(classFileError(err).(*linkError).class, "%s: %v", name, err)
	}
	if cf.ThisClass != name {
		return nil, linkErrorf("java/lang/NoClassDefFoundError", "%s (wrong name: %s)", name, cf.ThisClass)
	}
	if l != vm.boot && strings.HasPrefix(name, "java/") {
		return nil, linkErrorf("java/lang/SecurityException", "Prohibited package name: %s", strings.ReplaceAll(packageOf(name), "/", "."))
	}
	if n := vm.classCount.Add(1); vm.limits.MaxClasses > 0 && n > int64(vm.limits.MaxClasses) {
		vm.classCount.Add(-1)
		return nil, linkErrorf("java/lang/OutOfMemoryError", "more than %d classes loaded", vm.limits.MaxClasses)
	}
	c := &Class{
		vm:         vm,
		name:       name,
		loader:     l,
		file:       cf,
		flags:      cf.AccessFlags,
		pkg:        packageOf(name),
		desc:       ClassType(name),
		sourceFile: cf.SourceFile,
	}
	if cf.SuperClass != "" {
		super, err := l.load(t, cf.SuperClass)
		if err != nil {
			return nil, err
		}
		switch {
		case super.IsInterface():
			return nil, linkErrorf("java/lang/IncompatibleClassChangeError", "class %s has interface %s as super class", c.JavaName(), super.JavaName())
		case super.flags.Has(AccFinal):
			return nil, linkErrorf("java/lang/VerifyError", "Cannot inherit from final class")
		case !c.canAccessClass(super):
			return nil, linkErrorf("java/lang/IllegalAccessError", "class %s cannot access its superclass %s", c.JavaName(), super.JavaName())
		}
		c.super = super
		c.depth = super.depth + 1
	}
	for _, in := range cf.Interfaces {
		i, err := l.load(t, in)
		if err != nil {
			return nil, err
		}
		if !i.IsInterface() {
			return nil, linkErrorf("java/lang/IncompatibleClassChangeError", "class %s can not implement %s, because it is not an interface", c.JavaName(), i.JavaName())
		}
		if !c.canAccessClass(i) {
			return nil, linkErrorf("java/lang/IllegalAccessError", "class %s cannot access its superinterface %s", c.JavaName(), i.JavaName())
		}
		c.interfaces = append(c.interfaces, i)
	}
	c.computeInterfaceSet()
	c.layoutFields()
	if err := c.makeMethods(); err != nil {
		return nil, err
	}
	c.rcp = make([]rcpEntry, len(cf.ConstantPool))
	if name == "java/lang/String" && l == vm.boot {
		c.findStringSlots()
	}
	return c, nil
}

// layoutFields gives each field its slot: instance fields after those of
// the superclass, static fields in the class's own table.
func (c *Class) layoutFields() {
	n := 0
	if c.super != nil {
		n = c.super.numFields
		c.refFields = append(c.refFields, c.super.refFields...)
	}
	statics := 0
	for _, fi := range c.file.Fields {
		f := &Field{class: c, name: fi.Name, desc: fi.Descriptor, flags: fi.AccessFlags, info: fi, slots: FieldType(fi.Descriptor).Slots()}
		if f.IsStatic() {
			f.slot = statics
			statics++
			c.staticVols = append(c.staticVols, f.flags.Has(AccVolatile))
		} else {
			f.slot = n
			n++
			c.refFields = append(c.refFields, FieldType(f.desc).IsReference())
		}
		c.fields = append(c.fields, f)
	}
	c.numFields = n
	c.statics = make([]Value, statics)
}

func (c *Class) makeMethods() error {
	for _, mi := range c.file.Methods {
		md, err := ParseMethodDescriptor(mi.Descriptor)
		if err != nil {
			return linkErrorf("java/lang/ClassFormatError", "%v", err)
		}
		m := &Method{class: c, name: mi.Name, desc: mi.Descriptor, flags: mi.AccessFlags, info: mi,
			code: mi.Code, params: md.Params, ret: md.Return, retSlots: md.Return.Slots(),
			argSlots: md.ArgSlots(), argCount: len(md.Params)}
		m.empty = m.code != nil && string(m.code.Bytecode) == string([]byte{byte(Return)}) && !m.flags.Has(AccSynchronized)
		if !m.IsStatic() {
			m.argSlots++
			m.argCount++
		}
		c.methods = append(c.methods, m)
	}
	// A final method may not be overridden (JVMS §4.10, pass 3 in the
	// second edition, checked when the class is created by HotSpot).
	for _, m := range c.methods {
		if m.IsStatic() || m.name == "<init>" || m.name == "<clinit>" {
			continue
		}
		for s := c.super; s != nil; s = s.super {
			sm := s.DeclaredMethod(m.name, m.desc)
			if sm == nil || sm.IsStatic() || sm.flags.Has(AccPrivate) {
				continue
			}
			if sm.flags.Has(AccFinal) && (sm.flags&(AccPublic|AccProtected) != 0 || s.samePackage(c)) {
				return linkErrorf("java/lang/VerifyError", "class %s overrides final method %s.%s%s", c.JavaName(), s.JavaName(), m.name, m.desc)
			}
		}
	}
	return nil
}

// findStringSlots finds the fields of java.lang.String the VM uses to make
// and read strings: a char[] value and, in Java 6 era libraries, an offset
// and count into it.
func (c *Class) findStringSlots() {
	c.stringSlot.value, c.stringSlot.offset, c.stringSlot.count, c.stringSlot.hash = -1, -1, -1, -1
	for _, f := range c.fields {
		if f.IsStatic() {
			continue
		}
		switch {
		case f.name == "value" && f.desc == "[C":
			c.stringSlot.value = f.slot
		case f.name == "offset" && f.desc == "I":
			c.stringSlot.offset = f.slot
		case f.name == "count" && f.desc == "I":
			c.stringSlot.count = f.slot
		}
	}
}

// arrayClass returns the array class with the given descriptor, loading its
// element type with l (JVMS §5.3.3).
func (l *Loader) arrayClass(t *Thread, desc string) (*Class, error) {
	if _, err := ParseFieldType(desc); err != nil {
		return nil, notFound(desc)
	}
	l.mu.Lock()
	c := l.classes[desc]
	l.mu.Unlock()
	if c != nil {
		return c, nil
	}
	elemDesc := FieldType(desc).Elem()
	var elem *Class
	var err error
	switch elemDesc.Kind() {
	case 'L':
		elem, err = l.load(t, elemDesc.ClassName())
	case '[':
		elem, err = l.arrayClass(t, string(elemDesc))
	default:
		elem = l.vm.primitive(elemDesc.Kind())
	}
	if err != nil {
		return nil, err
	}
	c = elem.arrayOf()
	l.mu.Lock()
	if old := l.classes[desc]; old != nil {
		c = old
	} else {
		l.classes[desc] = c
	}
	l.mu.Unlock()
	return c, nil
}

// arrayOf returns the class of arrays of c, making it if needed. The array
// class is defined by c's loader (by the bootstrap loader for primitives).
func (c *Class) arrayOf() *Class {
	vm := c.vm
	desc := "[" + string(c.desc)
	def := c.loader
	def.mu.Lock()
	defer def.mu.Unlock()
	if a := def.classes[desc]; a != nil {
		return a
	}
	flags := c.flags&(AccPublic|AccPrivate|AccProtected) | AccFinal | AccAbstract
	if c.prim != 0 {
		flags = AccPublic | AccFinal | AccAbstract
	}
	a := &Class{
		vm:     vm,
		name:   desc,
		loader: def,
		flags:  flags,
		pkg:    c.pkg,
		elem:   c,
		desc:   FieldType(desc),
		super:  vm.objectClass,
		depth:  1,
	}
	a.interfaces = vm.arrayInterfaces
	a.computeInterfaceSet()
	a.state.Store(stateInitialized)
	def.classes[desc] = a
	return a
}

// primitive returns the class of a primitive type, given its descriptor
// character, or void for 'V'.
func (vm *VM) primitive(kind byte) *Class {
	vm.primMu.Lock()
	defer vm.primMu.Unlock()
	if c := vm.prims[kind]; c != nil {
		return c
	}
	c := &Class{
		vm:     vm,
		name:   FieldType(string(kind)).JavaName(),
		loader: vm.boot,
		flags:  AccPublic | AccFinal | AccAbstract,
		prim:   kind,
		desc:   FieldType(string(kind)),
	}
	c.state.Store(stateInitialized)
	vm.prims[kind] = c
	return c
}

// canAccessClass reports whether c may refer to class d (JVMS §5.4.4).
func (c *Class) canAccessClass(d *Class) bool {
	for d.elem != nil {
		d = d.elem
	}
	return d.prim != 0 || d.flags.Has(AccPublic) || c.samePackage(d)
}

// constraintSet is a set of loaders that must agree on the class a name
// denotes (JVMS §5.3.4).
type constraintSet struct {
	loaders map[*Loader]bool
	class   *Class // the class they agree on, once one has loaded it
}

// loaderConstraints holds the VM's loader constraints by class name.
type loaderConstraints struct {
	mu   sync.Mutex
	sets map[string][]*constraintSet
}

// add records that l1 and l2 must load the same class for name.
func (lc *loaderConstraints) add(name string, l1, l2 *Loader) error {
	if l1 == l2 {
		return nil
	}
	for strings.HasPrefix(name, "[") {
		name = name[1:]
	}
	if !strings.HasPrefix(name, "L") {
		return nil // primitive types are the same everywhere
	}
	name = name[1 : len(name)-1]
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.sets == nil {
		lc.sets = map[string][]*constraintSet{}
	}
	loaded := func(l *Loader) *Class {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.classes[name]
	}
	var s1, s2 *constraintSet
	for _, s := range lc.sets[name] {
		if s.loaders[l1] {
			s1 = s
		}
		if s.loaders[l2] {
			s2 = s
		}
	}
	c1, c2 := loaded(l1), loaded(l2)
	if s1 != nil && s1.class != nil {
		c1 = s1.class
	}
	if s2 != nil && s2.class != nil {
		c2 = s2.class
	}
	if c1 != nil && c2 != nil && c1 != c2 {
		return linkErrorf("java/lang/LinkageError", "loader constraint violation: loaders %s and %s have different Class objects for the type %s",
			l1.name, l2.name, strings.ReplaceAll(name, "/", "."))
	}
	class := c1
	if class == nil {
		class = c2
	}
	switch {
	case s1 == nil && s2 == nil:
		lc.sets[name] = append(lc.sets[name], &constraintSet{loaders: map[*Loader]bool{l1: true, l2: true}, class: class})
	case s1 == nil:
		s2.loaders[l1] = true
		s2.class = class
	case s2 == nil:
		s1.loaders[l2] = true
		s1.class = class
	case s1 != s2:
		for l := range s2.loaders {
			s1.loaders[l] = true
		}
		s1.class = class
		sets := lc.sets[name]
		for i, s := range sets {
			if s == s2 {
				lc.sets[name] = append(sets[:i], sets[i+1:]...)
				break
			}
		}
	}
	return nil
}

// record checks a class newly loaded by l against the constraints on its
// name.
func (lc *loaderConstraints) record(l *Loader, c *Class) error {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	for _, s := range lc.sets[c.name] {
		if !s.loaders[l] {
			continue
		}
		if s.class != nil && s.class != c {
			return linkErrorf("java/lang/LinkageError", "loader constraint violation: loader %s loaded a different class for %s", l.name, c.JavaName())
		}
		s.class = c
	}
	return nil
}

// loaderByID returns the Go loader with the given id, or nil if there is
// none or it has been collected.
func (vm *VM) loaderByID(id int64) *Loader {
	vm.loaderMu.Lock()
	defer vm.loaderMu.Unlock()
	wp, ok := vm.loaderIDs[id]
	if !ok {
		return nil
	}
	l := wp.Value()
	if l == nil {
		delete(vm.loaderIDs, id)
	}
	return l
}

// loaded returns the class name if l has defined it, without loading it.
func (l *Loader) loaded(name string) *Class {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c := l.classes[name]; c != nil && c.loader == l {
		return c
	}
	return nil
}
