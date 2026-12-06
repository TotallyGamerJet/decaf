// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package decaf

import (
	"errors"
	"slices"
	"sync"
	"time"
)

// A monitor is the lock and wait set every Java object has (JVMS §2.19,
// §8.13). It is created the first time the object is locked.
//
// It is not a sync.Mutex because entering it must stop when the thread is
// stopped, and because Object.wait must release a lock held several times
// over and take it back the same number of times.
type monitor struct {
	mu       sync.Mutex
	owner    *Thread
	count    int
	entrants []*Thread // threads blocked entering
	waiters  []*Thread // threads in Object.wait
}

func (o *Object) monitor() *monitor {
	if m := o.mon.Load(); m != nil {
		return m
	}
	o.mon.CompareAndSwap(nil, &monitor{})
	return o.mon.Load()
}

// monitorEnter locks o's monitor for t, blocking while another thread holds
// it. Interruption does not stop it; stopping the thread does.
func (t *Thread) monitorEnter(o *Object) error {
	return t.monitorAcquire(o.monitor(), 1)
}

func (t *Thread) monitorAcquire(m *monitor, count int) error {
	m.mu.Lock()
	switch m.owner {
	case nil:
		m.owner, m.count = t, count
		m.mu.Unlock()
		return nil
	case t:
		m.count += count
		m.mu.Unlock()
		return nil
	}
	m.entrants = append(m.entrants, t)
	m.mu.Unlock()
	defer t.setState(stateBlocked)()
	for {
		err := t.parkUninterruptible()
		m.mu.Lock()
		if m.owner == nil {
			m.owner, m.count = t, count
			m.entrants = slices.DeleteFunc(m.entrants, func(e *Thread) bool { return e == t })
			m.mu.Unlock()
			return nil
		}
		if err != nil {
			m.entrants = slices.DeleteFunc(m.entrants, func(e *Thread) bool { return e == t })
			m.mu.Unlock()
			return err
		}
		m.mu.Unlock()
	}
}

// parkUninterruptible parks like park but ignores the interrupt flag.
func (t *Thread) parkUninterruptible() error {
	timer := time.NewTimer(parkTick)
	defer timer.Stop()
	select {
	case <-t.parkCh:
	case <-t.stopCh:
	case <-timer.C:
	}
	return t.stopped()
}

// monitorExit unlocks o's monitor once.
func (t *Thread) monitorExit(o *Object) error {
	m := o.mon.Load()
	if m == nil {
		return linkErrorf("java/lang/IllegalMonitorStateException", "")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner != t {
		return linkErrorf("java/lang/IllegalMonitorStateException", "")
	}
	m.count--
	if m.count == 0 {
		m.release()
	}
	return nil
}

// release gives up the monitor and wakes a thread waiting to enter it.
// m.mu is held.
func (m *monitor) release() {
	m.owner = nil
	m.count = 0
	if len(m.entrants) > 0 {
		m.entrants[0].unpark()
	}
}

// holdsLock reports whether t holds o's monitor.
func (t *Thread) holdsLock(o *Object) bool {
	m := o.mon.Load()
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.owner == t
}

// wait is Object.wait: release the monitor, wait to be notified, interrupted
// or timed out, and take the monitor back.
func (t *Thread) wait(o *Object, timeout time.Duration) error {
	m := o.mon.Load()
	if m == nil {
		return linkErrorf("java/lang/IllegalMonitorStateException", "current thread is not owner")
	}
	m.mu.Lock()
	if m.owner != t {
		m.mu.Unlock()
		return linkErrorf("java/lang/IllegalMonitorStateException", "current thread is not owner")
	}
	if t.interrupted.Swap(false) {
		m.mu.Unlock()
		return linkErrorf("java/lang/InterruptedException", "")
	}
	m.waiters = append(m.waiters, t)
	count := m.count
	m.release()
	// Drain a stale wakeup so that only a notify, interrupt or timeout
	// ends the wait (a spurious wakeup is allowed, but not needed).
	select {
	case <-t.parkCh:
	default:
	}
	m.mu.Unlock()

	state := int32(stateWaiting)
	if timeout > 0 {
		state = stateTimedWaiting
	}
	running := t.setState(state)
	err := t.park(timeout)
	running()
	if errors.Is(err, errInterrupted) {
		err = nil // decided below
	}

	// A notify takes the thread out of the wait set. One that is still in
	// it woke for an interrupt, a timeout or spuriously. A thread both
	// notified and interrupted returns normally with the interrupt still
	// pending, so that the notification is not lost (JLS §17.2.4).
	m.mu.Lock()
	notified := !slices.Contains(m.waiters, t)
	m.waiters = slices.DeleteFunc(m.waiters, func(w *Thread) bool { return w == t })
	m.mu.Unlock()
	if aerr := t.monitorAcquire(m, count); aerr != nil {
		return aerr
	}
	if err == nil && !notified && t.interrupted.Swap(false) {
		return linkErrorf("java/lang/InterruptedException", "")
	}
	return err
}

// notify wakes one thread waiting on o, or all of them.
func (t *Thread) notify(o *Object, all bool) error {
	m := o.mon.Load()
	if m == nil {
		return linkErrorf("java/lang/IllegalMonitorStateException", "current thread is not owner")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner != t {
		return linkErrorf("java/lang/IllegalMonitorStateException", "current thread is not owner")
	}
	n := 1
	if all {
		n = len(m.waiters)
	}
	for ; n > 0 && len(m.waiters) > 0; n-- {
		w := m.waiters[0]
		m.waiters = m.waiters[1:]
		w.unpark()
	}
	return nil
}
