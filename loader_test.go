// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/fstest"
)

// The class loaders' Java side is tested by testdata/src/run/Loaders.java
// against JDK 8. These tests cover the Go API: VM.NewLoader,
// Loader.DefineClass and the objects Java code sees for Go loaders.

// emptyClass returns a class file for a class with no members.
func emptyClass(name, super string) []byte {
	return newClass(name, super).bytes()
}

// loaderOf returns a class file for a class with a static method
// loader()Ljava/lang/ClassLoader; that returns its own class loader.
func loaderOf(name string) []byte {
	b := newClass(name, "java/lang/Object")
	code := bc(Ldc, int(b.class(name)),
		Invokevirtual, w(int(b.methodRef("java/lang/Class", "getClassLoader", "()Ljava/lang/ClassLoader;"))),
		Areturn)
	b.method(AccPublic|AccStatic, "loader", "()Ljava/lang/ClassLoader;", b.code(1, 0, code, nil))
	return b.bytes()
}

func classFS(classes map[string][]byte) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, data := range classes {
		fsys[name+".class"] = &fstest.MapFile{Data: data}
	}
	return fsys
}

func TestNewLoader(t *testing.T) {
	ctx := context.Background()
	vm := newTestVM(t, Options{})
	fsys := classFS(map[string][]byte{"p/X": loaderOf("p/X")})
	l1 := vm.NewLoader("one", vm.AppLoader(), fsys)
	l2 := vm.NewLoader("two", nil, fsys)
	if l1.Parent() != vm.AppLoader() || l2.Parent() != vm.BootLoader() {
		t.Fatalf("parents %v, %v", l1.Parent(), l2.Parent())
	}

	x1, err := l1.LoadClass(ctx, "p/X")
	if err != nil {
		t.Fatal(err)
	}
	x2, err := l2.LoadClass(ctx, "p/X")
	if err != nil {
		t.Fatal(err)
	}
	if x1 == x2 || x1.Loader() != l1 || x2.Loader() != l2 {
		t.Fatalf("p/X of two loaders: %p (%s), %p (%s)", x1, x1.Loader().Name(), x2, x2.Loader().Name())
	}
	if again, err := l1.LoadClass(ctx, "p/X"); err != nil || again != x1 {
		t.Fatalf("loading again: %v, %v", again, err)
	}
	if _, err := vm.LoadClass(ctx, "p.X"); err == nil {
		t.Fatal("the application loader found a class of its child")
	} else {
		wantException(t, err, "java/lang/NoClassDefFoundError")
	}
	s1, err := l1.LoadClass(ctx, "java/lang/String")
	if err != nil {
		t.Fatal(err)
	}
	if s1.Loader() != vm.BootLoader() {
		t.Fatalf("String defined by %s", s1.Loader().Name())
	}

	// Java code sees the Go loaders as ClassLoader objects.
	if l1.Object() != nil {
		t.Fatal("object made before Java asked for it")
	}
	v, err := vm.CallStatic(ctx, x1, "loader", "()Ljava/lang/ClassLoader;")
	if err != nil {
		t.Fatal(err)
	}
	obj := v.Ref()
	if obj == nil || obj != l1.Object() || obj.Class().Name() != goLoaderName {
		t.Fatalf("loader object %v, Object() %v", obj, l1.Object())
	}
	if v, err := vm.CallStatic(ctx, x1, "loader", "()Ljava/lang/ClassLoader;"); err != nil || v.Ref() != obj {
		t.Fatalf("second call: %v, %v", v.Ref(), err)
	}
	parent, err := vm.CallVirtual(ctx, obj, "getParent", "()Ljava/lang/ClassLoader;")
	if err != nil {
		t.Fatal(err)
	}
	if parent.Ref() == nil || parent.Ref() != vm.AppLoader().Object() {
		t.Fatalf("getParent = %v, want the application loader's object %v", parent.Ref(), vm.AppLoader().Object())
	}
	if p, err := vm.CallVirtual(ctx, parent.Ref(), "getParent", "()Ljava/lang/ClassLoader;"); err != nil || p.Ref() != nil {
		t.Fatalf("the application loader's parent: %v, %v", p.Ref(), err)
	}

	// ClassLoader.loadClass on that object loads with the Go loader.
	load := func(name string) (*Class, error) {
		s, err := vm.NewString(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		v, err := vm.CallVirtual(ctx, obj, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;", Ref(s))
		return vm.ClassOf(v.Ref()), err
	}
	if c, err := load("p.X"); err != nil || c != x1 {
		t.Fatalf("loadClass(p.X) = %v, %v", c, err)
	}
	if c, err := load("java.lang.String"); err != nil || c != s1 {
		t.Fatalf("loadClass(java.lang.String) = %v, %v", c, err)
	}
	for _, name := range []string{"p.Missing", "p/X", "", "[Lp.X"} {
		_, err := load(name)
		wantException(t, err, "java/lang/ClassNotFoundException")
	}
	if c, err := load("[Lp.X;"); err != nil || c.Elem() != x1 {
		t.Fatalf("loadClass([Lp.X;) = %v, %v", c, err)
	}

	// A boot class's loader is null.
	str, err := vm.NewString(ctx, "s")
	if err != nil {
		t.Fatal(err)
	}
	cls, err := vm.CallVirtual(ctx, str, "getClass", "()Ljava/lang/Class;")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := vm.CallVirtual(ctx, cls.Ref(), "getClassLoader", "()Ljava/lang/ClassLoader;"); err != nil || v.Ref() != nil {
		t.Fatalf("String's loader: %v, %v", v.Ref(), err)
	}
}

func TestDefineClass(t *testing.T) {
	ctx := context.Background()
	vm := newTestVM(t, Options{})
	l := vm.NewLoader("defs", nil)

	c, err := l.DefineClass(ctx, "", emptyClass("p/A", "java/lang/Object"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Name() != "p/A" || c.Loader() != l {
		t.Fatalf("defined %s by %s", c.Name(), c.Loader().Name())
	}
	if got, err := l.LoadClass(ctx, "p/A"); err != nil || got != c {
		t.Fatalf("LoadClass after DefineClass: %v, %v", got, err)
	}

	cases := []struct {
		name, class string
		data        []byte
		want        string
	}{
		{"duplicate", "p/A", emptyClass("p/A", "java/lang/Object"), "java/lang/LinkageError"},
		{"wrong name", "p/B", emptyClass("p/C", "java/lang/Object"), "java/lang/NoClassDefFoundError"},
		{"java package", "", emptyClass("java/lang/Evil", "java/lang/Object"), "java/lang/SecurityException"},
		{"not a class file", "p/D", []byte{1, 2, 3}, "java/lang/ClassFormatError"},
		{"missing superclass", "p/E", emptyClass("p/E", "p/Missing"), "java/lang/NoClassDefFoundError"},
		{"interface as superclass", "p/F", emptyClass("p/F", "java/lang/Runnable"), "java/lang/IncompatibleClassChangeError"},
		{"final superclass", "p/G", emptyClass("p/G", "java/lang/String"), "java/lang/VerifyError"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := l.DefineClass(ctx, tc.class, tc.data)
			wantException(t, err, tc.want)
		})
	}

	newer := emptyClass("p/H", "java/lang/Object")
	newer[7] = 51
	_, err = l.DefineClass(ctx, "p/H", newer)
	wantException(t, err, "java/lang/UnsupportedClassVersionError")

	// A failed definition leaves the name free.
	if _, err := l.DefineClass(ctx, "p/B", emptyClass("p/B", "java/lang/Object")); err != nil {
		t.Fatalf("defining p/B after a failure: %v", err)
	}
}

func TestClassCircularity(t *testing.T) {
	ctx := context.Background()
	vm := newTestVM(t, Options{})
	l := vm.NewLoader("circular", nil, classFS(map[string][]byte{
		"p/A": emptyClass("p/A", "p/B"),
		"p/B": emptyClass("p/B", "p/A"),
		"p/C": emptyClass("p/C", "p/C"),
		"p/I": func() []byte {
			b := newClass("p/I", "java/lang/Object")
			b.flags = AccPublic | AccInterface | AccAbstract
			b.interfaces = append(b.interfaces, b.class("p/I"))
			return b.bytes()
		}(),
	}))
	for _, name := range []string{"p/A", "p/B", "p/C", "p/I"} {
		_, err := l.LoadClass(ctx, name)
		wantException(t, err, "java/lang/ClassCircularityError")
	}
	// The failures are not remembered as definitions.
	for _, name := range []string{"p/A", "p/B"} {
		_, err := l.LoadClass(ctx, name)
		wantException(t, err, "java/lang/ClassCircularityError")
	}
}

// TestConcurrentLoading loads the same classes from many goroutines: each
// name must give one class.
func TestConcurrentLoading(t *testing.T) {
	ctx := context.Background()
	vm := newTestVM(t, Options{})
	classes := map[string][]byte{}
	names := []string{"p/A", "p/B", "p/C", "p/D"}
	for _, n := range names {
		classes[n] = loaderOf(n)
		classes[n+"Sub"] = emptyClass(n+"Sub", n)
	}
	l := vm.NewLoader("shared", vm.AppLoader(), classFS(classes))
	const workers = 16
	got := make([][]*Class, workers)
	objs := make([]*Object, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			for _, n := range names {
				c, err := l.LoadClass(ctx, n+"Sub")
				if err != nil {
					errs[i] = err
					return
				}
				got[i] = append(got[i], c, c.Super())
			}
			v, err := vm.CallStatic(ctx, got[i][1], "loader", "()Ljava/lang/ClassLoader;")
			objs[i], errs[i] = v.Ref(), err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < workers; i++ {
		for j := range got[0] {
			if got[i][j] != got[0][j] {
				t.Fatalf("worker %d got a different %s", i, got[0][j].Name())
			}
		}
		if objs[i] != objs[0] {
			t.Fatalf("worker %d got a different loader object", i)
		}
	}
}

// TestCatchTypeAccess throws through handlers whose catch type the code
// cannot access: resolving it fails when an exception reaches the handler,
// and that IllegalAccessError replaces the exception.
func TestCatchTypeAccess(t *testing.T) {
	ctx := context.Background()
	vm := newTestVM(t, Options{})
	hidden := newClass("p/Hidden", "java/lang/RuntimeException")
	hidden.flags = AccSuper // package-private
	user := newClass("q/User", "java/lang/Object")
	user.major = 49 // no StackMapTable needed
	add := func(name string, handlers []handler) {
		// 0: aconst_null; 1: athrow; 2: pop; 3: return. The handler at 2
		// pops the exception.
		user.method(AccPublic|AccStatic, name, "()V", user.code(1, 0, bc(AconstNull, Athrow, Pop, Return), handlers))
	}
	add("outside", []handler{{0, 2, 2, "p/Hidden"}})
	// The handler covers its own start: after the catch type fails there,
	// looking again from the handler finds the same handler.
	add("covering", []handler{{0, 4, 2, "p/Hidden"}})
	add("thenAny", []handler{{0, 2, 2, "p/Hidden"}, {0, 2, 2, ""}})
	l := vm.NewLoader("access", nil, classFS(map[string][]byte{
		"p/Hidden": hidden.bytes(),
		"q/User":   user.bytes(),
	}))
	c, err := l.LoadClass(ctx, "q/User")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"outside", "covering"} {
		_, err := vm.CallStatic(ctx, c, name, "()V")
		wantException(t, err, "java/lang/IllegalAccessError")
	}
	// The IllegalAccessError is thrown at the first handler, outside the
	// range of the second, so it propagates.
	_, err = vm.CallStatic(ctx, c, "thenAny", "()V")
	wantException(t, err, "java/lang/IllegalAccessError")
}
