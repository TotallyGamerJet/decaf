// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// A Thread is a Java thread: the execution state of Java code running on
// one goroutine. Threads started by Java code each run on their own
// goroutine; a call into Java from Go runs on the calling goroutine, which
// becomes a Java thread for the duration of the call.
//
// Native methods receive the Thread they run on. A Thread must only be used
// on its own goroutine, while the native method it was passed to runs.
type Thread struct {
	vm *VM
	id int64

	// obj is the java.lang.Thread of the thread. Threads attached for a
	// call from Go get one only if Java code asks for it.
	obj    *Object
	name   string
	daemon bool

	// The Java stack: frames, and the value stack their locals and
	// operand stacks are carved from.
	frames     []*frame
	framePool  []*frame
	slab       []Value
	top        int
	stackUsed  int
	goDepth    int // nested interpreter loops (natives calling Java)
	reserve    int // nesting of VM-made exceptions, which may pass the limits
	budget     int64
	remaining  int64 // instruction budget left, or -1 for none
	sinceYield int

	// stop holds the reason the thread must stop, once something asks it
	// to; stopCh is closed then, waking a parked thread.
	stop     atomic.Pointer[stopReason]
	stopOnce sync.Once
	stopCh   chan struct{}

	parkCh      chan struct{}
	interrupted atomic.Bool
	alive       atomic.Bool
	state       atomic.Int32  // what the thread is blocked in, for Thread.getState0
	done        chan struct{} // closed when a started thread ends
	group       *threadGroup
}

type stopReason struct{ err error }

// threadGroup is a set of threads stopped together: the thread of one call
// into the VM (Run, Do and the calls built on it) and the threads Java code
// started from it. System.exit and cancelling the call stop the group;
// closing the VM stops every group.
type threadGroup struct {
	vm      *VM
	mu      sync.Mutex
	threads map[*Thread]bool
	stopped error
	// nonDaemon counts live non-daemon threads started by Java code, which
	// Run waits for.
	nonDaemon int
	idle      chan struct{} // closed and replaced when nonDaemon drops to 0
}

// newGroup makes a thread group, registered with the VM until its last
// thread ends so that Close can stop it.
func (vm *VM) newGroup() *threadGroup {
	g := &threadGroup{vm: vm, threads: map[*Thread]bool{}, idle: make(chan struct{})}
	vm.groupMu.Lock()
	vm.groups[g] = true
	vm.groupMu.Unlock()
	if vm.closed.Load() {
		g.stopAll(ErrClosed)
	}
	return g
}

func (g *threadGroup) add(t *Thread) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped != nil {
		return g.stopped
	}
	g.threads[t] = true
	t.group = g
	return nil
}

// remove removes an ended thread. The group is done when it has no threads
// left: only its threads can start more.
func (g *threadGroup) remove(t *Thread) {
	g.mu.Lock()
	delete(g.threads, t)
	empty := len(g.threads) == 0
	g.mu.Unlock()
	if empty {
		g.vm.groupMu.Lock()
		delete(g.vm.groups, g)
		g.vm.groupMu.Unlock()
	}
}

// stopAll stops every thread of the group, and any started later.
func (g *threadGroup) stopAll(err error) {
	g.mu.Lock()
	if g.stopped == nil {
		g.stopped = err
	}
	threads := make([]*Thread, 0, len(g.threads))
	for t := range g.threads {
		threads = append(threads, t)
	}
	g.mu.Unlock()
	for _, t := range threads {
		t.stopWith(err)
	}
}

// ErrClosed is returned by calls into a VM that has been closed.
var ErrClosed = errors.New("decaf: VM is closed")

// ErrInstructionLimit is returned when a call runs more instructions than
// Limits.MaxInstructions allows.
var ErrInstructionLimit = errors.New("decaf: instruction limit exceeded")

// errInterrupted reports a park ended by Thread.interrupt.
var errInterrupted = errors.New("interrupted")

func (vm *VM) newThread(g *threadGroup, name string) (*Thread, error) {
	if n := vm.liveThreads.Add(1); vm.limits.MaxThreads > 0 && n > int64(vm.limits.MaxThreads) {
		vm.liveThreads.Add(-1)
		return nil, linkErrorf("java/lang/OutOfMemoryError", "unable to create new native thread: more than %d threads", vm.limits.MaxThreads)
	}
	t := &Thread{
		vm:        vm,
		id:        vm.nextThreadID.Add(1),
		name:      name,
		stopCh:    make(chan struct{}),
		parkCh:    make(chan struct{}, 1),
		remaining: -1,
	}
	if vm.limits.MaxInstructions > 0 {
		t.remaining = vm.limits.MaxInstructions
	}
	if err := g.add(t); err != nil {
		vm.liveThreads.Add(-1)
		return nil, err
	}
	t.alive.Store(true)
	return t, nil
}

func (t *Thread) exit() {
	t.alive.Store(false)
	t.group.remove(t)
	t.vm.liveThreads.Add(-1)
}

// withThread runs fn on a Java thread attached to the calling goroutine for
// the duration of the call. Cancelling ctx stops the thread.
func (vm *VM) withThread(ctx context.Context, fn func(t *Thread) error) error {
	if vm.closed.Load() {
		return ErrClosed
	}
	g := vm.newGroup()
	t, err := vm.newThread(g, "main")
	if err != nil {
		vm.dropGroup(g)
		var le *linkError
		if errors.As(err, &le) {
			return fmt.Errorf("decaf: %s", le.msg)
		}
		return err
	}
	defer t.exit()
	stop := context.AfterFunc(ctx, func() { t.stopWith(context.Cause(ctx)) })
	defer stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.protect(func() error { return fn(t) })
}

// dropGroup unregisters a group that never got a thread.
func (vm *VM) dropGroup(g *threadGroup) {
	vm.groupMu.Lock()
	delete(vm.groups, g)
	vm.groupMu.Unlock()
}

// An InternalError reports a failure inside the VM itself: a bug, or code
// that the verifier should have rejected. The VM recovers from it rather
// than crashing the program.
type InternalError struct {
	Value any
	Stack []byte
}

func (e *InternalError) Error() string { return fmt.Sprintf("decaf: internal error: %v", e.Value) }

// protect runs fn, turning a Go panic into an InternalError so that a bug
// in the VM cannot crash the program embedding it.
func (t *Thread) protect(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 8192)
			buf = buf[:runtime.Stack(buf, false)]
			err = &InternalError{Value: r, Stack: buf}
		}
	}()
	return fn()
}

// VM returns the VM the thread belongs to.
func (t *Thread) VM() *VM { return t.vm }

// ID returns the thread's identifier, unique within its VM.
func (t *Thread) ID() int64 { return t.id }

// stopWith asks the thread to stop with err at its next safepoint, waking
// it if it is parked.
func (t *Thread) stopWith(err error) {
	if err == nil {
		err = context.Canceled
	}
	t.stop.CompareAndSwap(nil, &stopReason{err})
	t.stopOnce.Do(func() { close(t.stopCh) })
}

// stopped returns the reason the thread must stop, or nil.
func (t *Thread) stopped() error {
	if r := t.stop.Load(); r != nil {
		return r.err
	}
	return nil
}

// parkTick bounds each wait, so that a Java program whose threads all
// block forever leaves a timer pending, and Go's deadlock detector does
// not end the whole program.
const parkTick = time.Second

// park blocks until unpark is called, the thread is interrupted (when
// errInterrupted is returned), the timeout passes (if it is positive), or
// the thread is stopped (when the reason is returned).
func (t *Thread) park(timeout time.Duration) error {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	for {
		if err := t.stopped(); err != nil {
			return err
		}
		if t.interrupted.Load() {
			return errInterrupted
		}
		wait := parkTick
		if timeout > 0 {
			left := time.Until(deadline)
			if left <= 0 {
				return nil
			}
			wait = min(wait, left)
		}
		timer := time.NewTimer(wait)
		select {
		case <-t.parkCh:
			timer.Stop()
			return nil
		case <-t.stopCh:
			timer.Stop()
		case <-timer.C:
			if timeout > 0 && !time.Now().Before(deadline) {
				return nil
			}
		}
	}
}

// unpark wakes the thread if it is parked, or makes its next park return
// at once.
func (t *Thread) unpark() {
	select {
	case t.parkCh <- struct{}{}:
	default:
	}
}

// waitChan blocks until ch is closed or the thread is stopped.
func (t *Thread) waitChan(ch <-chan struct{}) error {
	for {
		timer := time.NewTimer(parkTick)
		select {
		case <-ch:
			timer.Stop()
			return nil
		case <-t.stopCh:
			timer.Stop()
			return t.stopped()
		case <-timer.C:
		}
	}
}

// interrupt sets the thread's interrupt flag and wakes it if it is
// sleeping or waiting.
func (t *Thread) interrupt() {
	t.interrupted.Store(true)
	t.unpark()
}

// safepoint is reached every few thousand instructions. It checks whether
// the thread must stop, accounts for the instruction budget, and yields to
// other goroutines, which matters on js/wasm where Java threads share one
// operating-system thread.
func (t *Thread) safepoint() error {
	if err := t.stopped(); err != nil {
		return err
	}
	const chunk = 4096
	if t.remaining >= 0 {
		if t.remaining == 0 {
			return ErrInstructionLimit
		}
		n := min(int64(chunk), t.remaining)
		t.remaining -= n
		t.budget = n
	} else {
		t.budget = chunk
	}
	t.sinceYield++
	if t.sinceYield >= 16 {
		t.sinceYield = 0
		runtime.Gosched()
	}
	return nil
}

// A frame is the activation of one method (JVMS §2.6).
type frame struct {
	m      *Method
	class  *Class
	code   []byte
	pc     int
	locals []Value
	stack  []Value
	sp     int

	slab    []Value // the slab the frame's values came from
	top     int     // the slab position before them
	lockObj *Object // monitor of a synchronized method
	locks   []*Object
	native  bool
}

// errStackOverflow is returned by pushFrame when the Java stack is full.
var errStackOverflow = linkErrorf("java/lang/StackOverflowError", "")

// pushFrame makes a frame for m with room for its locals and operand stack.
func (t *Thread) pushFrame(m *Method) (*frame, error) {
	depth, values := t.vm.limits.MaxStackDepth, t.vm.limits.MaxStackValues
	if t.reserve > 0 {
		depth += 256
		values += 1 << 16
	}
	if len(t.frames) >= depth {
		return nil, errStackOverflow
	}
	var nl, ns int
	if m.code != nil {
		nl, ns = int(m.code.MaxLocals), int(m.code.MaxStack)
	} else {
		nl = m.argSlots
	}
	n := nl + ns
	if t.stackUsed+n > values {
		return nil, errStackOverflow
	}
	var f *frame
	if d := len(t.frames); d < len(t.framePool) {
		f = t.framePool[d]
	} else {
		f = &frame{}
		t.framePool = append(t.framePool, f)
	}
	if t.top+n > len(t.slab) {
		t.slab = make([]Value, max(4096, 2*n, len(t.slab)))
		t.top = 0
	}
	f.slab, f.top = t.slab, t.top
	vals := t.slab[t.top : t.top+n : t.top+n]
	t.top += n
	t.stackUsed += n
	f.m = m
	f.class = m.class
	f.pc = 0
	f.sp = 0
	f.locals = vals[:nl:nl]
	f.stack = vals[nl:]
	f.native = m.code == nil
	if m.code != nil {
		f.code = m.code.Bytecode
	} else {
		f.code = nil
	}
	f.lockObj = nil
	f.locks = f.locks[:0]
	t.frames = append(t.frames, f)
	return f, nil
}

// popFrame removes the top frame, clearing its values so that they do not
// keep objects alive.
func (t *Thread) popFrame() {
	f := t.frames[len(t.frames)-1]
	t.frames = t.frames[:len(t.frames)-1]
	clear(f.locals)
	clear(f.stack)
	t.stackUsed -= len(f.locals) + len(f.stack)
	t.slab, t.top = f.slab, f.top
	f.m = nil
	f.lockObj = nil
	f.slab = nil
}

// callerClass returns the class of the Java method that is running, or
// has called the running native method; nil when called from Go.
func (t *Thread) callerClass() *Class {
	for i := len(t.frames) - 1; i >= 0; i-- {
		if f := t.frames[i]; !f.native {
			return f.class
		}
	}
	return nil
}
