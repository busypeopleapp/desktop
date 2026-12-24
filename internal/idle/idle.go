// Package idle tells when the user is away from this computer: its screen
// locked, or no keyboard or mouse input for a while. The servers are told
// (realtime.Sockets.SetIdle), and show the user away once every device of
// theirs is idle.
package idle

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// DefaultThreshold is how long without input makes the user idle.
const DefaultThreshold = 5 * time.Minute

// DefaultPoll is how often the system is asked.
const DefaultPoll = 5 * time.Second

// Sample is what the system says.
type Sample struct {
	// Idle is the time since the last keyboard or mouse input.
	Idle time.Duration
	// Locked is a locked screen.
	Locked bool
}

// Probe asks the system; false where it can't tell, never idle then.
type Probe func() (Sample, bool)

// Options are a Watcher's.
type Options struct {
	// Threshold is DefaultThreshold when zero.
	Threshold time.Duration
	// Poll is DefaultPoll when zero.
	Poll time.Duration
	// Probe is System when nil.
	Probe Probe
	// Changed is called when the user becomes idle (true) or comes back
	// (false), from the Watcher's goroutine.
	Changed func(idle bool)
	Log     *slog.Logger
}

// Watcher follows whether the user is idle.
type Watcher struct {
	o      Options
	idle   bool
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New makes a Watcher; Start starts it.
func New(o Options) *Watcher {
	if o.Threshold <= 0 {
		o.Threshold = DefaultThreshold
	}
	if o.Poll <= 0 {
		o.Poll = DefaultPoll
	}
	if o.Probe == nil {
		o.Probe = System
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Watcher{o: o}
}

// Start asks the system every Poll until Stop.
func (w *Watcher) Start(ctx context.Context) {
	ctx, w.cancel = context.WithCancel(ctx)
	w.wg.Go(func() {
		t := time.NewTicker(w.o.Poll)
		defer t.Stop()
		for {
			w.check(ctx)
			select {
			case <-t.C:
			case <-ctx.Done():
				return
			}
		}
	})
}

// Stop stops it.
func (w *Watcher) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}

// check asks the system and tells a change.
func (w *Watcher) check(ctx context.Context) {
	s, ok := w.o.Probe()
	idle := ok && (s.Locked || s.Idle >= w.o.Threshold)
	if idle == w.idle {
		return
	}
	w.idle = idle
	if idle {
		w.o.Log.InfoContext(ctx, "user idle", "locked", s.Locked)
	} else {
		w.o.Log.InfoContext(ctx, "user back")
	}
	if w.o.Changed != nil {
		w.o.Changed(idle)
	}
}
