package updates_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/busypeopleapp/desktop/internal/updates"
)

// engine is a fake updater: found is the release a check finds (nil: up to
// date), failCheck and failDownload make them fail.
type engine struct {
	mu           sync.Mutex
	found        *updater.Release
	failCheck    bool
	failDownload bool
	failRestart  bool
	checks       int
	restarts     int
}

func (e *engine) Check(context.Context) (*updater.Release, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.checks++
	if e.failCheck {
		return nil, errors.New("offline")
	}
	return e.found, nil
}

func (e *engine) DownloadAndInstall(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.failDownload {
		return errors.New("bad signature")
	}
	return nil
}

func (e *engine) Restart(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.restarts++
	if e.failRestart {
		return errors.New("staged artifact is unavailable")
	}
	return nil
}

func (e *engine) count() (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.checks, e.restarts
}

type fixture struct {
	updates *updates.Updates
	engine  *engine
	quit    atomic.Int32
	changed atomic.Int32

	mu     sync.Mutex
	events []updates.Status
}

func newFixture(e *engine) *fixture {
	f := &fixture{engine: e}
	o := updates.Options{
		Emit: func(name string, data any) {
			if name == updates.EventStatus {
				f.mu.Lock()
				f.events = append(f.events, data.(updates.Status))
				f.mu.Unlock()
			}
		},
		Changed: func() { f.changed.Add(1) },
		Quitting: func(on bool) {
			if on {
				f.quit.Add(1)
			} else {
				f.quit.Add(-1)
			}
		},
		Log: slog.New(slog.DiscardHandler),
	}
	if e != nil {
		o.Engine = e
	}
	f.updates = updates.New(o)
	return f
}

// settled waits for the status to reach state.
func (f *fixture) settled(t *testing.T, state updates.State) updates.Status {
	t.Helper()
	require.Eventually(t, func() bool { return f.updates.Status().State == state },
		time.Second, 5*time.Millisecond, "never %s", state)
	return f.updates.Status()
}

func (f *fixture) states() []updates.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]updates.State, len(f.events))
	for i, s := range f.events {
		out[i] = s.State
	}
	return out
}

func TestUpdates_Found(t *testing.T) {
	f := newFixture(&engine{found: &updater.Release{Version: "1.2.0"}})
	assert.Equal(t, updates.StateIdle, f.updates.Status().State)
	require.ErrorIs(t, f.updates.Restart(), updates.ErrNotReady)

	f.updates.Check()
	got := f.settled(t, updates.StateReady)
	assert.Equal(t, "1.2.0", got.Version)
	assert.Equal(t,
		[]updates.State{updates.StateChecking, updates.StateDownloading, updates.StateReady},
		f.states())
	assert.EqualValues(t, 3, f.changed.Load(), "the menu bar told each time")

	// Ready: no more checks until the restart.
	f.updates.Check()
	time.Sleep(20 * time.Millisecond)
	checks, _ := f.engine.count()
	assert.Equal(t, 1, checks)

	require.NoError(t, f.updates.Restart())
	_, restarts := f.engine.count()
	assert.Equal(t, 1, restarts)
	assert.EqualValues(t, 1, f.quit.Load(), "the windows told first")
}

func TestUpdates_UpToDate(t *testing.T) {
	f := newFixture(&engine{})
	f.updates.Check()
	got := f.settled(t, updates.StateUpToDate)
	assert.Empty(t, got.Version)
}

func TestUpdates_Errors(t *testing.T) {
	e := &engine{failCheck: true}
	f := newFixture(e)
	f.updates.Check()
	f.settled(t, updates.StateError)

	// The next check tries again; a download that fails is an error too.
	e.mu.Lock()
	e.failCheck, e.failDownload, e.found = false, true, &updater.Release{Version: "1.2.0"}
	e.mu.Unlock()
	f.updates.Check()
	require.Eventually(t, func() bool {
		s := f.states()
		return len(s) == 5 && s[4] == updates.StateError
	}, time.Second, 5*time.Millisecond)
	assert.Equal(t, []updates.State{
		updates.StateChecking, updates.StateError,
		updates.StateChecking, updates.StateDownloading, updates.StateError,
	}, f.states())
}

func TestUpdates_Off(t *testing.T) {
	f := newFixture(nil)
	assert.Equal(t, updates.StateOff, f.updates.Status().State)
	f.updates.Check()
	require.NoError(t, f.updates.ServiceStartup(context.Background(), application.ServiceOptions{}))
	require.NoError(t, f.updates.ServiceShutdown())
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, updates.StateOff, f.updates.Status().State)
	assert.Empty(t, f.states())
}

func TestUpdates_Periodic(t *testing.T) {
	e := &engine{}
	f := newFixture(nil)
	f.updates = updates.New(updates.Options{
		Engine:   e,
		Interval: 10 * time.Millisecond,
		Log:      slog.New(slog.DiscardHandler),
	})
	require.NoError(t, f.updates.ServiceStartup(context.Background(), application.ServiceOptions{}))
	require.Eventually(t, func() bool { c, _ := e.count(); return c >= 3 }, time.Second, 5*time.Millisecond,
		"at start, then every interval")
	require.NoError(t, f.updates.ServiceShutdown())
	checks, _ := e.count()
	time.Sleep(30 * time.Millisecond)
	after, _ := e.count()
	assert.Equal(t, checks, after, "stopped")
}

func TestChannels(t *testing.T) {
	var asked []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		channel := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".json")
		version := map[string]string{"stable": "1.1.0", "beta": "1.2.0-beta.1"}[channel]
		_, _ = fmt.Fprintf(w, `{"schemaVersion":1,"version":%q,"channel":%q,"artifacts":[
			{"url":"https://example.invalid/app.zip","filename":"app.zip","platform":"darwin","arch":"arm64"}]}`,
			version, channel)
	}))
	defer srv.Close()

	var beta atomic.Bool
	c, err := updates.NewChannels(srv.URL+"/{{channel}}.json", beta.Load)
	require.NoError(t, err)
	req := updater.CheckRequest{CurrentVersion: "1.0.0", Platform: "darwin", Arch: "arm64"}

	rel, err := c.Check(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, rel)
	assert.Equal(t, "1.1.0", rel.Version)

	beta.Store(true)
	assert.Equal(t, updates.ChannelBeta, c.Channel())
	rel, err = c.Check(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, rel)
	assert.Equal(t, "1.2.0-beta.1", rel.Version)
	assert.Equal(t, []string{"/stable.json", "/beta.json"}, asked)

	_, err = updates.NewChannels("https://example.invalid/stable.json", nil)
	require.Error(t, err, "a URL without {{channel}}")
}

func TestUpdates_RestartFails(t *testing.T) {
	e := &engine{found: &updater.Release{Version: "1.2.0"}, failRestart: true}
	f := newFixture(e)
	f.updates.Check()
	f.settled(t, updates.StateReady)

	require.Error(t, f.updates.Restart())
	assert.EqualValues(t, 0, f.quit.Load(), "the windows stay")
	// Downloaded again, ready again.
	require.Eventually(t, func() bool { c, _ := e.count(); return c == 2 }, time.Second, 5*time.Millisecond)
	got := f.settled(t, updates.StateReady)
	assert.Equal(t, "1.2.0", got.Version)
	assert.Contains(t, f.states(), updates.StateError)
}

func TestUpdates_RolledBack(t *testing.T) {
	state := filepath.Join(t.TempDir(), "updates.json")
	found := &updater.Release{Version: "1.2.0"}
	start := func(version string) (*updates.Updates, *engine) {
		e := &engine{found: found}
		u := updates.New(updates.Options{
			Engine: e, Version: version, StatePath: state, Log: slog.New(slog.DiscardHandler),
		})
		return u, e
	}
	settled := func(u *updates.Updates, state updates.State) {
		t.Helper()
		require.Eventually(t, func() bool { return u.Status().State == state }, time.Second, 5*time.Millisecond)
	}

	// 1.1.0 restarts into 1.2.0...
	u, _ := start("1.1.0")
	require.NoError(t, u.ServiceStartup(context.Background(), application.ServiceOptions{}))
	settled(u, updates.StateReady)
	require.NoError(t, u.Restart())
	require.NoError(t, u.ServiceShutdown())
	assert.FileExists(t, state, "the install under way kept")

	// ...and comes back as 1.1.0: rolled back, 1.2.0 isn't offered again.
	u, e := start("1.1.0")
	require.NoError(t, u.ServiceStartup(context.Background(), application.ServiceOptions{}))
	settled(u, updates.StateUpToDate)
	require.NoError(t, u.ServiceShutdown())
	checks, _ := e.count()
	assert.Equal(t, 1, checks)

	// Still skipped at the next start; the user asking gets it anyway.
	u, _ = start("1.1.0")
	require.NoError(t, u.ServiceStartup(context.Background(), application.ServiceOptions{}))
	settled(u, updates.StateUpToDate)
	require.NoError(t, u.ServiceShutdown())
	u.Check()
	settled(u, updates.StateReady)

	// A newer version is offered as usual.
	found = &updater.Release{Version: "1.3.0"}
	u, _ = start("1.1.0")
	require.NoError(t, u.ServiceStartup(context.Background(), application.ServiceOptions{}))
	settled(u, updates.StateReady)
	require.NoError(t, u.ServiceShutdown())
}

func TestUpdates_Updated(t *testing.T) {
	state := filepath.Join(t.TempDir(), "updates.json")
	u := updates.New(updates.Options{
		Engine: &engine{found: &updater.Release{Version: "1.2.0"}}, Version: "1.1.0", StatePath: state,
		Log: slog.New(slog.DiscardHandler),
	})
	u.Check()
	require.Eventually(
		t,
		func() bool { return u.Status().State == updates.StateReady },
		time.Second,
		5*time.Millisecond,
	)
	require.NoError(t, u.Restart())

	// Back as 1.2.0: it worked, nothing left to keep.
	updates.New(updates.Options{
		Engine: &engine{}, Version: "1.2.0", StatePath: state, Log: slog.New(slog.DiscardHandler),
	})
	assert.NoFileExists(t, state)
}
