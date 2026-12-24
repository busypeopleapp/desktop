package idle_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/busypeopleapp/desktop/internal/idle"
)

// system is a system whose state the test sets.
type system struct {
	mu     sync.Mutex
	sample idle.Sample
	ok     bool
}

func (s *system) set(sample idle.Sample, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sample, s.ok = sample, ok
}

func (s *system) probe() (idle.Sample, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sample, s.ok
}

// changes records what the watcher told.
type changes struct {
	mu   sync.Mutex
	list []bool
}

func (c *changes) add(idle bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append(c.list, idle)
}

func (c *changes) wait(t *testing.T, want ...bool) {
	t.Helper()
	assert.EventuallyWithT(t, func(ct *assert.CollectT) {
		c.mu.Lock()
		defer c.mu.Unlock()
		assert.Equal(ct, want, c.list)
	}, time.Second, 5*time.Millisecond)
}

func start(t *testing.T, sys *system, got *changes) {
	t.Helper()
	w := idle.New(idle.Options{Threshold: time.Minute, Poll: 2 * time.Millisecond, Probe: sys.probe, Changed: got.add})
	w.Start(context.Background())
	t.Cleanup(w.Stop)
}

func TestWatcher(t *testing.T) {
	t.Run("idle past the threshold, back at the first input", func(t *testing.T) {
		sys, got := &system{}, &changes{}
		sys.set(idle.Sample{Idle: 30 * time.Second}, true)
		start(t, sys, got)
		time.Sleep(20 * time.Millisecond)
		got.wait(t) // active from the start: nothing to tell

		sys.set(idle.Sample{Idle: time.Minute}, true)
		got.wait(t, true)
		sys.set(idle.Sample{Idle: 2 * time.Minute}, true)
		time.Sleep(20 * time.Millisecond)
		got.wait(t, true) // told once

		sys.set(idle.Sample{Idle: time.Second}, true)
		got.wait(t, true, false)
	})

	t.Run("a locked screen is idle at once", func(t *testing.T) {
		sys, got := &system{}, &changes{}
		sys.set(idle.Sample{Locked: true}, true)
		start(t, sys, got)
		got.wait(t, true)

		sys.set(idle.Sample{}, true)
		got.wait(t, true, false)
	})

	t.Run("a system that can't tell is never idle", func(t *testing.T) {
		sys, got := &system{}, &changes{}
		sys.set(idle.Sample{Locked: true, Idle: time.Hour}, false)
		start(t, sys, got)
		time.Sleep(20 * time.Millisecond)
		got.wait(t)
	})
}

func TestSystem(t *testing.T) {
	// On a computer with a session, it tells; in CI it may not.
	if s, ok := idle.System(); ok {
		t.Logf("idle for %s, locked: %t", s.Idle, s.Locked)
		assert.GreaterOrEqual(t, s.Idle, time.Duration(0))
	}
}
