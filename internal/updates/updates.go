// Package updates keeps the app up to date (a Wails service): it checks for
// a new version at start and every few hours, on the stable or the beta
// channel, downloads and verifies it in the background, and tells the menu
// bar and the page when it is ready, for the user to restart into it.
//
// The work is Wails' updater's (signed manifests, the swap of the app, the
// restart); this package drives it. Builds without a version or a signing
// key (development, `make build`) never update: their updates are off.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

// EventStatus is the event the page receives when the status changes; its
// data is a Status.
const EventStatus = "updates:status"

// ErrNotReady is a restart asked before a new version is ready.
var ErrNotReady = errors.New("no update ready")

// DefaultInterval is how often the app checks for a new version.
const DefaultInterval = 6 * time.Hour

// State is where the updates are.
type State string

// The states of the updates.
const (
	// StateOff: this build never updates (development).
	StateOff State = "off"
	// StateIdle: not checked yet.
	StateIdle State = "idle"
	// StateChecking: looking for a new version.
	StateChecking State = "checking"
	// StateUpToDate: the last check found nothing newer.
	StateUpToDate State = "up-to-date"
	// StateDownloading: a new version is downloaded and verified.
	StateDownloading State = "downloading"
	// StateReady: a new version waits for a restart.
	StateReady State = "ready"
	// StateError: the last check or download failed; the next check
	// tries again.
	StateError State = "error"
)

// Status is what the menu bar and the page show of the updates.
type Status struct {
	State State `json:"state"`
	// Version is the new version, once one is downloading or ready.
	Version string `json:"version,omitempty"`
}

// Engine is Wails' updater, as this package uses it.
type Engine interface {
	Check(ctx context.Context) (*updater.Release, error)
	DownloadAndInstall(ctx context.Context) error
	Restart(ctx context.Context) error
}

// Options are what the service works with.
type Options struct {
	// Engine updates the app; nil, updates are off.
	Engine Engine
	// Interval is how often it checks, DefaultInterval when zero.
	Interval time.Duration
	// Emit sends an event to the page, Changed tells the menu bar.
	Emit    func(name string, data any)
	Changed func()
	// Quitting(true) runs right before the app quits to restart: its
	// windows must close for good; Quitting(false) if it can't after all.
	Quitting func(bool)
	// Version is the version running. StatePath is where the updates keep
	// what they need across a restart (an install under way, a version
	// skipped); none, nothing is kept.
	Version   string
	StatePath string
	Log       *slog.Logger
}

// Updates is the Wails service of the updates. Its methods are safe for
// concurrent use.
type Updates struct {
	o Options

	mu       sync.Mutex
	status   Status
	busy     bool
	skipped  string
	stop     context.CancelFunc
	finished chan struct{}
}

// New makes the service.
func New(o Options) *Updates {
	if o.Interval <= 0 {
		o.Interval = DefaultInterval
	}
	u := &Updates{o: o, status: Status{State: StateIdle}}
	if o.Engine == nil {
		u.status.State = StateOff
	}
	u.afterRestart()
	return u
}

// Status is where the updates are.
func (u *Updates) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

// Check looks for a new version now (the menu's Check for Updates, or the
// channel changed), and downloads it: the status tells how it goes. Nothing
// while a check runs, once a version is ready, or with updates off.
//
// Asked by the user, it also offers a version skipped, as its install was
// rolled back: they may want to try again.
func (u *Updates) Check() {
	go u.check(context.Background(), true)
}

// Restart quits the app and opens the version downloaded. Nothing to
// restart into is ErrNotReady. If it can't (the download gone), the app
// stays, the status says the error, and the version is downloaded again.
func (u *Updates) Restart() error {
	st := u.Status()
	if st.State != StateReady {
		return ErrNotReady
	}
	u.o.Log.Info("restarting to update", "version", st.Version)
	u.save(stored{From: u.o.Version, To: st.Version, Skipped: u.skippedVersion()})
	u.quitting(true)
	err := u.o.Engine.Restart(context.Background())
	if err == nil {
		return nil
	}
	u.quitting(false)
	u.save(stored{Skipped: u.skippedVersion()})
	u.o.Log.Warn("failed to restart to update", "version", st.Version, "error", err)
	u.set(Status{State: StateError})
	u.Check()
	return err
}

// ServiceStartup checks at start, then every Interval, until the app
// quits.
func (u *Updates) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if u.o.Engine == nil {
		return nil
	}
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	finished := make(chan struct{})
	u.mu.Lock()
	u.stop, u.finished = stop, finished
	u.mu.Unlock()
	go func() {
		defer close(finished)
		u.check(ctx, false)
		ticker := time.NewTicker(u.o.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				u.check(ctx, false)
			}
		}
	}()
	return nil
}

// ServiceShutdown stops the checks.
func (u *Updates) ServiceShutdown() error {
	u.mu.Lock()
	stop, finished := u.stop, u.finished
	u.mu.Unlock()
	if stop != nil {
		stop()
		<-finished
	}
	return nil
}

// check looks for a new version and downloads it, unless a check runs, a
// version is ready or updates are off. The version skipped is offered only
// when the user asked.
func (u *Updates) check(ctx context.Context, asked bool) {
	u.mu.Lock()
	if u.o.Engine == nil || u.busy || u.status.State == StateReady {
		u.mu.Unlock()
		return
	}
	u.busy = true
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.busy = false
		u.mu.Unlock()
	}()

	u.set(Status{State: StateChecking})
	release, err := u.o.Engine.Check(ctx)
	switch {
	case err != nil:
		u.o.Log.WarnContext(ctx, "failed to check for updates", "error", err)
		u.set(Status{State: StateError})
		return
	case release == nil:
		u.o.Log.InfoContext(ctx, "up to date")
		u.set(Status{State: StateUpToDate})
		return
	case !asked && release.Version == u.skippedVersion():
		u.o.Log.InfoContext(ctx, "update skipped: its install was rolled back", "version", release.Version)
		u.set(Status{State: StateUpToDate})
		return
	}
	u.o.Log.InfoContext(ctx, "update found", "version", release.Version)
	u.set(Status{State: StateDownloading, Version: release.Version})
	if err = u.o.Engine.DownloadAndInstall(ctx); err != nil {
		u.o.Log.WarnContext(ctx, "failed to download the update", "version", release.Version, "error", err)
		u.set(Status{State: StateError})
		return
	}
	u.o.Log.InfoContext(ctx, "update ready", "version", release.Version)
	u.set(Status{State: StateReady, Version: release.Version})
}

// quitting tells the app it quits to restart, or doesn't after all.
func (u *Updates) quitting(on bool) {
	if u.o.Quitting != nil {
		u.o.Quitting(on)
	}
}

// set changes the status, and tells the page and the menu bar.
func (u *Updates) set(s Status) {
	u.mu.Lock()
	u.status = s
	u.mu.Unlock()
	if u.o.Emit != nil {
		u.o.Emit(EventStatus, s)
	}
	if u.o.Changed != nil {
		u.o.Changed()
	}
}

// stored is what the updates keep across a restart.
type stored struct {
	// From and To are the install under way: the version that restarted,
	// and the one it restarted into.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Skipped is a version whose install was rolled back: the app came
	// back on From. It isn't offered again unless the user asks.
	Skipped string `json:"skipped,omitempty"`
}

// afterRestart reads what the last restart left: back on the version that
// restarted, its install was rolled back (Wails' updater restores the app
// when the new one fails to start or to verify), and that version is
// skipped from now on.
func (u *Updates) afterRestart() {
	st, ok := u.load()
	if !ok {
		return
	}
	u.mu.Lock()
	u.skipped = st.Skipped
	u.mu.Unlock()
	if st.To == "" {
		return
	}
	switch u.o.Version {
	case st.To:
		u.o.Log.Info("updated", "from", st.From, "to", st.To)
	case st.From:
		u.o.Log.Warn("the update's install was rolled back: not offered again", "version", st.To)
		u.mu.Lock()
		u.skipped = st.To
		u.mu.Unlock()
	}
	u.save(stored{Skipped: u.skippedVersion()})
}

// skippedVersion is the version not offered again, if any.
func (u *Updates) skippedVersion() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.skipped
}

// load reads what is kept; none (or unreadable: as none) is false.
func (u *Updates) load() (stored, bool) {
	var st stored
	if u.o.StatePath == "" {
		return st, false
	}
	data, err := os.ReadFile(u.o.StatePath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			u.o.Log.Warn("failed to read the updates' state", "error", err)
		}
		return st, false
	}
	if err = json.Unmarshal(data, &st); err != nil {
		u.o.Log.Warn("failed to read the updates' state", "error", err)
		return st, false
	}
	return st, true
}

// save keeps st; an empty one removes the file.
func (u *Updates) save(st stored) {
	if u.o.StatePath == "" {
		return
	}
	if st == (stored{}) {
		if err := os.Remove(u.o.StatePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			u.o.Log.Warn("failed to clear the updates' state", "error", err)
		}
		return
	}
	data, err := json.Marshal(st)
	if err == nil {
		err = os.WriteFile(u.o.StatePath, data, 0o600)
	}
	if err != nil {
		u.o.Log.Warn("failed to keep the updates' state", "error", err)
	}
}
