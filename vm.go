// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"weak"
)

// Options configure a VM.
type Options struct {
	// BootClassPath is where the bootstrap loader finds classes, in
	// order: the Java class library, including java/lang/Object. Each
	// entry is a file system holding class files at paths such as
	// java/lang/Object.class; a JAR opened with OpenJAR is one.
	BootClassPath []fs.FS

	// ClassPath is where the application loader finds classes, after
	// asking the bootstrap loader.
	ClassPath []fs.FS

	// Stdin, Stdout and Stderr are the standard streams for natives that
	// provide System.in, System.out and System.err, and where the VM
	// reports uncaught exceptions. nil means empty input and discarded
	// output.
	Stdin          io.Reader
	Stdout, Stderr io.Writer

	// Properties are system properties for class libraries that ask the
	// VM for them.
	Properties map[string]string

	// Limits bound the resources Java code may use.
	Limits Limits
}

// Limits bound the resources Java code may use. A zero field means the
// default given.
type Limits struct {
	// MaxStackDepth is the most Java frames a thread may have; more is a
	// StackOverflowError. Default 4096.
	MaxStackDepth int

	// MaxStackValues is the most local-variable and operand-stack slots a
	// thread's frames may take together; more is a StackOverflowError.
	// Default 1<<20 (16 MiB of slots).
	MaxStackValues int

	// MaxInstructions is how many bytecode instructions each thread may
	// run within one call into the VM (Run, Call and the like) and each
	// thread started by Java code may run in all. More stops the thread
	// with ErrInstructionLimit. Default 0: no limit.
	MaxInstructions int64

	// MaxThreads is the most live Java threads, including threads
	// attached for calls from Go; more is an OutOfMemoryError. Default
	// 1024.
	MaxThreads int

	// MaxArrayLength is the longest array Java code may make; longer is
	// an OutOfMemoryError. Default math.MaxInt32.
	MaxArrayLength int

	// MaxAllocation is how many bytes of objects Java code may allocate
	// over the life of the VM, counted from the sizes of the objects
	// made, not from what is still reachable: Go's garbage collector does
	// not report per-VM heap use. More is an OutOfMemoryError. Default 0:
	// no limit.
	MaxAllocation int64

	// MaxClasses is the most classes the VM may define. Default 0: no
	// limit.
	MaxClasses int

	// MaxClassFileSize is the largest class file a loader reads. Default
	// 16 MiB.
	MaxClassFileSize int
}

func (l Limits) withDefaults() Limits {
	if l.MaxStackDepth <= 0 {
		l.MaxStackDepth = 4096
	}
	if l.MaxStackValues <= 0 {
		l.MaxStackValues = 1 << 20
	}
	if l.MaxThreads <= 0 {
		l.MaxThreads = 1024
	}
	if l.MaxArrayLength <= 0 {
		l.MaxArrayLength = math.MaxInt32
	}
	if l.MaxClassFileSize <= 0 {
		l.MaxClassFileSize = 16 << 20
	}
	return l
}

// A VM is a Java virtual machine. VMs are independent: each has its own
// loaders, classes, heap objects, threads and natives.
type VM struct {
	limits Limits
	props  map[string]string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	start  time.Time

	boot *Loader
	app  *Loader

	objectClass     *Class
	arrayInterfaces []*Class
	stringCls       atomic.Pointer[Class]
	classCls        atomic.Pointer[Class]
	primMu          sync.Mutex
	prims           map[byte]*Class
	constraints     loaderConstraints

	nativeMu sync.RWMutex
	natives  map[string]NativeFunc

	internMu sync.Mutex
	interned map[string]*Object

	loaderMu     sync.Mutex
	nextLoaderID atomic.Int64
	loaderIDs    map[int64]weak.Pointer[Loader] // Go loaders with a path (loaderMu)

	hashState    atomic.Uint64
	allocated    atomic.Int64
	classCount   atomic.Int64
	liveThreads  atomic.Int64
	nextThreadID atomic.Int64
	vlocks       volatileLocks

	groupMu sync.Mutex
	groups  map[*threadGroup]bool // the groups with live threads
	closed  atomic.Bool
}

// NewVM makes a VM. It loads java.lang.Object and the interfaces every array
// implements from the boot class path, and fails if they are missing.
func NewVM(opts Options) (*VM, error) {
	vm := &VM{
		limits:    opts.Limits.withDefaults(),
		props:     opts.Properties,
		stdin:     opts.Stdin,
		stdout:    opts.Stdout,
		stderr:    opts.Stderr,
		start:     time.Now(),
		prims:     map[byte]*Class{},
		natives:   map[string]NativeFunc{},
		interned:  map[string]*Object{},
		groups:    map[*threadGroup]bool{},
		loaderIDs: map[int64]weak.Pointer[Loader]{},
	}
	if vm.stdin == nil {
		vm.stdin = strings.NewReader("")
	}
	if vm.stdout == nil {
		vm.stdout = io.Discard
	}
	if vm.stderr == nil {
		vm.stderr = io.Discard
	}
	outMu := new(sync.Mutex)
	vm.stdin = &lockedReader{r: vm.stdin}
	vm.stdout = &lockedWriter{mu: outMu, w: vm.stdout}
	vm.stderr = &lockedWriter{mu: outMu, w: vm.stderr}
	vm.hashState.Store(0x9e3779b97f4a7c15)
	vm.boot = newLoader(vm, "bootstrap", nil, opts.BootClassPath)
	vm.app = newLoader(vm, "app", vm.boot, opts.ClassPath)
	vm.registerBuiltins()
	err := vm.withThread(context.Background(), func(t *Thread) error {
		obj, err := vm.boot.load(t, "java/lang/Object")
		if err != nil {
			return vm.missingCore("java/lang/Object", err)
		}
		if obj.super != nil || obj.IsInterface() {
			return &CoreClassError{Name: "java.lang.Object"}
		}
		vm.objectClass = obj
		for _, name := range []string{"java/lang/Cloneable", "java/io/Serializable"} {
			c, err := vm.boot.load(t, name)
			if err != nil {
				return vm.missingCore(name, err)
			}
			vm.arrayInterfaces = append(vm.arrayInterfaces, c)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return vm, nil
}

// Close stops every Java thread of the VM and makes later calls fail with
// ErrClosed. Threads running Java code stop at their next safepoint and
// threads blocked in the VM wake up; a native method blocked in Go code
// stops only if it watches Thread.Done. Close does not wait for threads to
// end.
func (vm *VM) Close() error {
	if vm.closed.Swap(true) {
		return nil
	}
	vm.groupMu.Lock()
	groups := make([]*threadGroup, 0, len(vm.groups))
	for g := range vm.groups {
		groups = append(groups, g)
	}
	vm.groupMu.Unlock()
	for _, g := range groups {
		g.stopAll(ErrClosed)
	}
	return nil
}

// BootLoader returns the bootstrap class loader.
func (vm *VM) BootLoader() *Loader { return vm.boot }

// AppLoader returns the application class loader, which reads
// Options.ClassPath.
func (vm *VM) AppLoader() *Loader { return vm.app }

// NewLoader makes a class loader that asks parent first (the bootstrap
// loader if parent is nil) and then looks for classes in path, in order.
// Classes it defines are distinct from same-named classes of other
// loaders.
func (vm *VM) NewLoader(name string, parent *Loader, path ...fs.FS) *Loader {
	if parent == nil {
		parent = vm.boot
	}
	return newLoader(vm, name, parent, path)
}

// loaderFor returns the Loader of a java.lang.ClassLoader object, making
// one the first time. Its classes are loaded through the object's
// loadClass method.
func (vm *VM) loaderFor(obj *Object) *Loader {
	vm.loaderMu.Lock()
	defer vm.loaderMu.Unlock()
	if l, ok := obj.data.(*Loader); ok {
		return l
	}
	l := newLoader(vm, obj.class.JavaName()+"@"+fmt.Sprintf("%x", obj.identityHash(vm)), nil, nil)
	l.object = obj
	obj.data = l
	return l
}

// Stdin returns the VM's standard input.
func (vm *VM) Stdin() io.Reader { return vm.stdin }

// Stdout returns the VM's standard output.
func (vm *VM) Stdout() io.Writer { return vm.stdout }

// Stderr returns the VM's standard error.
func (vm *VM) Stderr() io.Writer { return vm.stderr }

// Property returns a system property from Options.Properties.
func (vm *VM) Property(name string) (string, bool) {
	v, ok := vm.props[name]
	return v, ok
}

// LoadClass loads a class with the application loader. name is a binary
// name in internal form ("pkg/Main") or with dots ("pkg.Main"), or an array
// descriptor. The class is not initialized.
func (vm *VM) LoadClass(ctx context.Context, name string) (*Class, error) {
	return vm.app.LoadClass(ctx, internalName(name))
}

// Run runs a Java application: it calls the public static void main(String[])
// method of mainClass, loaded by the application loader, then waits for the
// threads the application started, other than daemon threads, to end.
//
// An exception thrown out of main is reported on standard error, as the
// java launcher does, and returned as *Exception. System.exit with a
// non-zero status returns *ExitError. Cancelling ctx stops every thread of
// the application.
func (vm *VM) Run(ctx context.Context, mainClass string, args []string) error {
	if vm.closed.Load() {
		return ErrClosed
	}
	g := vm.newGroup()
	t, err := vm.newThread(g, "main")
	if err != nil {
		vm.dropGroup(g)
		return vm.goError(err)
	}
	stop := context.AfterFunc(ctx, func() { g.stopAll(context.Cause(ctx)) })
	defer stop()

	exited := false
	exit := func() {
		if !exited {
			exited = true
			t.exit()
		}
	}
	defer exit()
	runErr := t.protect(func() error {
		c, err := vm.app.load(t, internalName(mainClass))
		if err != nil {
			return vm.toJava(t, err)
		}
		m := c.DeclaredMethod("main", "([Ljava/lang/String;)V")
		if m == nil || !m.IsStatic() || !m.flags.Has(AccPublic) {
			return fmt.Errorf("decaf: %s has no public static void main(String[])", c.JavaName())
		}
		strs, err := t.stringArray(args)
		if err != nil {
			return vm.toJava(t, err)
		}
		_, err = t.Call(m, Ref(strs))
		var ex *Exception
		if errors.As(err, &ex) {
			t.uncaught(ex)
		}
		if t.obj != nil {
			if err := t.exitJava(t.obj); err != nil {
				return err
			}
		}
		return err
	})
	// The main thread has ended, but stays attached to run the shutdown
	// hooks once the other non-daemon threads have ended too.
	t.alive.Store(false)
	// Wait for the non-daemon threads.
	for {
		g.mu.Lock()
		n, idle, stopped := g.nonDaemon, g.idle, g.stopped
		g.mu.Unlock()
		if n == 0 || stopped != nil {
			break
		}
		select {
		case <-idle:
		case <-ctx.Done():
			g.stopAll(context.Cause(ctx))
		}
	}
	g.mu.Lock()
	stoppedEarly := g.stopped != nil
	g.mu.Unlock()
	if !stoppedEarly {
		// The class library's shutdown sequence, as the JDK's launcher
		// runs it: shutdown hooks. System.exit runs it itself.
		if sc := vm.boot.loaded("java/lang/Shutdown"); sc != nil {
			if m := sc.DeclaredMethod("shutdown", "()V"); m != nil && m.IsStatic() {
				err := t.protect(func() error {
					_, err := t.Call(m)
					var ex *Exception
					if errors.As(err, &ex) {
						t.uncaught(ex)
						return nil
					}
					return err
				})
				if err != nil && runErr == nil {
					runErr = err
				}
			}
		}
	}
	exit()
	g.mu.Lock()
	stopped := g.stopped
	g.mu.Unlock()
	var exitErr *ExitError
	if errors.As(stopped, &exitErr) {
		if exitErr.Code == 0 {
			return nil
		}
		return exitErr
	}
	if errors.As(runErr, &exitErr) && exitErr.Code == 0 {
		return nil
	}
	if runErr == nil && stopped != nil {
		return stopped
	}
	return runErr
}

// goError turns an error for Go callers: linkErrors that never became Java
// exceptions are reported as plain errors.
func (vm *VM) goError(err error) error {
	var le *linkError
	if errors.As(err, &le) {
		return fmt.Errorf("decaf: %s", le.Error())
	}
	return err
}

// stringArray makes a String[] from Go strings.
func (t *Thread) stringArray(strs []string) (*Object, error) {
	sc, err := t.stringClass()
	if err != nil {
		return nil, err
	}
	arr, err := t.newArray(sc.arrayOf(), len(strs))
	if err != nil {
		return nil, err
	}
	elems := arr.data.([]*Object)
	for i, s := range strs {
		if elems[i], err = t.NewString(s); err != nil {
			return nil, err
		}
	}
	return arr, nil
}

// Do runs fn on a Java thread attached to the calling goroutine, so that it
// can use the Thread methods to call Java code, make objects and strings,
// and load classes. Cancelling ctx stops the thread; Java exceptions are
// returned as *Exception.
func (vm *VM) Do(ctx context.Context, fn func(t *Thread) error) error {
	return vm.withThread(ctx, func(t *Thread) error {
		return vm.goError(fn(t))
	})
}

// Call calls m with the given arguments, receiver first for an instance
// method, without virtual dispatch, initializing the class of a static
// method first.
func (vm *VM) Call(ctx context.Context, m *Method, args ...Value) (Value, error) {
	var v Value
	err := vm.Do(ctx, func(t *Thread) error {
		var err error
		v, err = t.Call(m, args...)
		return err
	})
	return v, err
}

// CallStatic calls a static method of class by name and descriptor.
func (vm *VM) CallStatic(ctx context.Context, class *Class, name, desc string, args ...Value) (Value, error) {
	var v Value
	err := vm.Do(ctx, func(t *Thread) error {
		var err error
		v, err = t.CallStatic(class, name, desc, args...)
		return err
	})
	return v, err
}

// CallVirtual calls an instance method on obj by name and descriptor,
// selecting the method by the object's class as invokevirtual does.
func (vm *VM) CallVirtual(ctx context.Context, obj *Object, name, desc string, args ...Value) (Value, error) {
	var v Value
	err := vm.Do(ctx, func(t *Thread) error {
		var err error
		v, err = t.CallVirtual(obj, name, desc, args...)
		return err
	})
	return v, err
}

// NewObject makes an instance of class with the constructor of the given
// descriptor, such as "()V".
func (vm *VM) NewObject(ctx context.Context, class *Class, desc string, args ...Value) (*Object, error) {
	var o *Object
	err := vm.Do(ctx, func(t *Thread) error {
		var err error
		o, err = t.NewObject(class, desc, args...)
		return err
	})
	return o, err
}

// NewString makes a Java string.
func (vm *VM) NewString(ctx context.Context, s string) (*Object, error) {
	var o *Object
	err := vm.Do(ctx, func(t *Thread) error {
		var err error
		o, err = t.NewString(s)
		return err
	})
	return o, err
}

// GetStatic returns the value of a static field, initializing its class.
func (vm *VM) GetStatic(ctx context.Context, f *Field) (Value, error) {
	if !f.IsStatic() {
		return Value{}, fmt.Errorf("decaf: %s is not static", f)
	}
	var v Value
	err := vm.Do(ctx, func(t *Thread) error {
		if err := t.Initialize(f.class); err != nil {
			return err
		}
		v = f.class.getStatic(f)
		return nil
	})
	return v, err
}

// SetStatic sets the value of a static field, initializing its class.
func (vm *VM) SetStatic(ctx context.Context, f *Field, v Value) error {
	if !f.IsStatic() {
		return fmt.Errorf("decaf: %s is not static", f)
	}
	return vm.Do(ctx, func(t *Thread) error {
		if err := t.Initialize(f.class); err != nil {
			return err
		}
		f.class.putStatic(f, v)
		return nil
	})
}
