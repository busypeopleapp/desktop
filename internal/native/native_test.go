package native_test

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/busypeopleapp/desktop/internal/native"
	"github.com/busypeopleapp/desktop/internal/updates"
)

// notifier is a fake system: answer is the user's answer when asked.
type notifier struct {
	mu         sync.Mutex
	allowed    bool
	answer     bool
	requested  int
	sent       []notifications.NotificationOptions
	categories []notifications.NotificationCategory
	removed    []string
}

func (f *notifier) CheckNotificationAuthorization() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.allowed, nil
}

func (f *notifier) RequestNotificationAuthorization() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requested++
	f.allowed = f.answer
	return f.answer, nil
}

func (f *notifier) SendNotification(options notifications.NotificationOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, options)
	return nil
}

func (f *notifier) SendNotificationWithActions(options notifications.NotificationOptions) error {
	return f.SendNotification(options)
}

func (f *notifier) RegisterNotificationCategory(category notifications.NotificationCategory) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.categories = append(f.categories, category)
	return nil
}

func (f *notifier) RemoveDeliveredNotification(identifier string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, identifier)
	return nil
}

// dock is a fake Dock: badge is what it shows, "" for nothing.
type dock struct {
	badge  string
	hidden bool
}

func (d *dock) SetBadge(label string) error {
	d.badge = label
	return nil
}

func (d *dock) RemoveBadge() error {
	d.badge = ""
	return nil
}

func (d *dock) HideAppIcon() { d.hidden = true }
func (d *dock) ShowAppIcon() { d.hidden = false }

// autostart is a fake start at login.
type autostart struct{ on bool }

func (a *autostart) Enable() error            { a.on = true; return nil }
func (a *autostart) Disable() error           { a.on = false; return nil }
func (a *autostart) IsEnabled() (bool, error) { return a.on, nil }

// tray is a fake menu bar: what it shows last.
type tray struct {
	label  string
	status native.Status
	items  []native.Item
}

func (t *tray) Render(label string, status native.Status, items []native.Item) {
	t.label, t.status, t.items = label, status, items
}

// fixture is a service with fakes for everything around it.
type fixture struct {
	native    *native.Native
	notifier  *notifier
	dock      *dock
	autostart *autostart
	tray      *tray
	now       time.Time
	events    []string
	focused   int
	quit      int
	revealed  []string
	statusMu  sync.Mutex
	statuses  []native.Status
	prefsPath string
	updates   *fakeUpdates
	// os is the system the service runs on, the test's by default.
	os string
}

// fakeUpdates is the app's updates, in the status the test sets.
type fakeUpdates struct {
	status   updates.Status
	checks   int
	restarts int
}

func (u *fakeUpdates) Status() updates.Status { return u.status }
func (u *fakeUpdates) Check()                 { u.checks++ }
func (u *fakeUpdates) Restart() error         { u.restarts++; return nil }

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		notifier:  &notifier{answer: true},
		dock:      &dock{},
		autostart: &autostart{},
		tray:      &tray{},
		now:       time.Date(2026, 12, 19, 14, 30, 0, 0, time.UTC),
		prefsPath: filepath.Join(t.TempDir(), "preferences.json"),
	}
	f.native = f.make(t)
	return f
}

// make makes the service again on the same fakes and preferences' file.
func (f *fixture) make(t *testing.T) *native.Native {
	t.Helper()
	o := native.Options{
		Version:   "1.2.3",
		Notifier:  f.notifier,
		Dock:      f.dock,
		Autostart: f.autostart,
		Tray:      f.tray,
		PrefsPath: f.prefsPath,
		OS:        f.os,
		Workspaces: func() []native.Workspace {
			return []native.Workspace{
				{ID: "ws1", Name: "Acme", SignedIn: true},
				{ID: "ws2", Name: "Globex", SignedIn: false},
			}
		},
		SetStatus: func(_ context.Context, s native.Status) error {
			f.statusMu.Lock()
			defer f.statusMu.Unlock()
			f.statuses = append(f.statuses, s)
			return nil
		},
		Emit: func(name string, data any) {
			switch d := data.(type) {
			case string:
				name += ":" + d
			case native.Open:
				name += ":" + d.Workspace + d.Path
			case native.Reply:
				name += ":" + d.Workspace + "/" + d.Key + ":" + d.Text
			case native.Action:
				name += ":" + d.Workspace + "/" + d.Key + ":" + d.Action
			case native.Add:
				if d.Address != "" {
					name += ":" + d.Address
				}
			}
			f.events = append(f.events, name)
		},
		Focus:  func() { f.focused++ },
		Reveal: func(path string) { f.revealed = append(f.revealed, path) },
		Quit:   func() { f.quit++ },
		Log:    slog.New(slog.DiscardHandler),
		Now:    func() time.Time { return f.now },
	}
	if f.updates != nil {
		o.Updates = f.updates
	}
	n, err := native.New(o)
	require.NoError(t, err)
	return n
}

// item finds an item of the menu by its label, in submenus too.
func item(t *testing.T, items []native.Item, label string) native.Item {
	t.Helper()
	for _, it := range items {
		if it.Label == label {
			return it
		}
		for _, c := range it.Children {
			if c.Label == label {
				return c
			}
		}
	}
	t.Fatalf("no item %q in the menu", label)
	return native.Item{}
}

func labels(items []native.Item) []string {
	var out []string
	for _, it := range items {
		if !it.Separator {
			out = append(out, it.Label)
		}
	}
	return out
}

func TestNative_Version(t *testing.T) {
	f := newFixture(t)
	assert.Equal(t, "1.2.3", f.native.Version())
}

func TestNative_Notify(t *testing.T) {
	f := newFixture(t)
	note := native.Notification{Workspace: "ws1", Subtitle: "Acme", Title: "Camille", Body: "Hello", Path: "/chats/c1"}

	require.NoError(t, f.native.Notify(note))
	require.NoError(t, f.native.Notify(note))
	assert.Equal(t, 1, f.notifier.requested, "the system asks once")
	require.Len(t, f.notifier.sent, 2)
	got := f.notifier.sent[0]
	assert.Equal(t, "Camille", got.Title)
	assert.Equal(t, "Acme", got.Subtitle)
	assert.Equal(t, "Hello", got.Body)
	assert.Equal(t, "ws1", got.ThreadID)
	assert.Equal(t, "ws1", got.Data["workspace"])
	assert.Equal(t, "/chats/c1", got.Data["path"])
	assert.NotEqual(t, f.notifier.sent[0].ID, f.notifier.sent[1].ID)
}

func TestNative_NotifyRefused(t *testing.T) {
	f := newFixture(t)
	f.notifier.answer = false
	note := native.Notification{Workspace: "ws1", Title: "Camille"}

	require.NoError(t, f.native.Notify(note))
	require.NoError(t, f.native.Notify(note))
	assert.Equal(t, 1, f.notifier.requested, "a refusal isn't asked again")
	assert.Empty(t, f.notifier.sent)

	// Allowed later in the system's settings.
	f.notifier.allowed = true
	require.NoError(t, f.native.Notify(note))
	assert.Len(t, f.notifier.sent, 1)
}

func TestNative_NotifyWithoutNotifier(t *testing.T) {
	n, err := native.New(native.Options{PrefsPath: filepath.Join(t.TempDir(), "p.json")})
	require.NoError(t, err)
	assert.NoError(t, n.Notify(native.Notification{Workspace: "ws1", Title: "x"}))
}

func TestNative_SetBadge(t *testing.T) {
	f := newFixture(t)

	require.NoError(t, f.native.SetBadge("ws1", 3))
	assert.Equal(t, "3", f.dock.badge)
	assert.Equal(t, "3", f.tray.label)
	assert.Contains(t, labels(f.tray.items), "Acme (3)")
	require.NoError(t, f.native.SetBadge("ws2", 4))
	assert.Equal(t, "7", f.dock.badge)
	require.NoError(t, f.native.SetBadge("ws1", 0))
	assert.Equal(t, "4", f.dock.badge)
	require.NoError(t, f.native.SetBadge("ws2", 120))
	assert.Equal(t, "99+", f.tray.label)
	require.NoError(t, f.native.SetBadge("ws2", 0))
	assert.Empty(t, f.dock.badge)
	assert.Empty(t, f.tray.label)
}

func TestNative_Menu(t *testing.T) {
	f := newFixture(t)
	assert.Equal(t, []string{
		"Open BusyPeople",
		"Search BusyPeople…",
		"Acme",
		"Globex (signed out)",
		"Add a workspace…",
		"Status: Online",
		"Pause notifications",
		"Open at login",
		"Show in Dock",
		"Quit BusyPeople",
	}, labels(f.native.Menu()))

	item(t, f.native.Menu(), "Acme").OnClick()
	item(t, f.native.Menu(), "Search BusyPeople…").OnClick()
	item(t, f.native.Menu(), "Add a workspace…").OnClick()
	item(t, f.native.Menu(), "Open BusyPeople").OnClick()
	assert.Equal(t, 4, f.focused)
	assert.Equal(
		t,
		[]string{native.EventOpenWorkspace + ":ws1", native.EventSearch, native.EventAddWorkspace},
		f.events,
	)

	item(t, f.native.Menu(), "Quit BusyPeople").OnClick()
	assert.Equal(t, 1, f.quit)
}

func TestNative_SetCurrent(t *testing.T) {
	f := newFixture(t)
	assert.Equal(t, "CmdOrCtrl+1", item(t, f.native.Menu(), "Acme").Accelerator)
	assert.Equal(t, "CmdOrCtrl+2", item(t, f.native.Menu(), "Globex (signed out)").Accelerator)
	assert.False(t, item(t, f.native.Menu(), "Acme").Checked)

	f.native.SetCurrent("ws1")
	assert.True(t, item(t, f.tray.items, "Acme").Checked, "shown again")
	assert.False(t, item(t, f.tray.items, "Globex (signed out)").Checked)

	f.native.SetCurrent("")
	assert.False(t, item(t, f.tray.items, "Acme").Checked)

	f.native.OpenNth(1)
	f.native.OpenNth(5) // none
	assert.Equal(t, []string{native.EventOpenWorkspace + ":ws2"}, f.events)
}

func TestNative_Startup(t *testing.T) {
	f := newFixture(t)
	assert.Equal(t, native.Startup{}, f.native.Startup())

	f.native.SetCurrent("ws2")
	f.native.SetCurrent("")
	f.native.SetStartWith("ws1")
	// Kept: the app opened again.
	f.native = f.make(t)
	assert.Equal(t, native.Startup{StartWith: "ws1", LastUsed: "ws2"}, f.native.Startup())

	f.native.SetStartWith("")
	assert.Equal(t, native.Startup{LastUsed: "ws2"}, f.native.Startup())
}

func TestNative_Follow(t *testing.T) {
	t.Run("before the page started, the link waits for it", func(t *testing.T) {
		f := newFixture(t)
		f.native.Follow(native.Link{Workspace: "ws1", Path: "/tasks/1"})
		assert.Empty(t, f.events)
		assert.Equal(t, 1, f.focused)
		assert.Equal(t,
			native.Startup{Link: &native.Link{Workspace: "ws1", Path: "/tasks/1"}},
			f.native.Startup(),
		)
		assert.Equal(t, native.Startup{}, f.native.Startup(), "once")
	})

	t.Run("once started, opened at once", func(t *testing.T) {
		f := newFixture(t)
		f.native.Startup()
		f.native.Follow(native.Link{Workspace: "ws1", Path: "/tasks/1"})
		f.native.Follow(native.Link{Address: "https://other.example.test"})
		assert.Equal(t, []string{
			native.EventOpenWorkspace + ":ws1/tasks/1",
			native.EventAddWorkspace + ":https://other.example.test",
		}, f.events)
		assert.Equal(t, 2, f.focused)
	})
}

func TestNative_Labels(t *testing.T) {
	f := newFixture(t)
	l := native.EnglishLabels()
	l.Open, l.SignedOut = "Ouvrir BusyPeople", "%s (déconnecté)"
	f.native.SetLabels(l)
	got := labels(f.tray.items)
	assert.Contains(t, got, "Ouvrir BusyPeople")
	assert.Contains(t, got, "Globex (déconnecté)")
}

func TestNative_Pause(t *testing.T) {
	f := newFixture(t)
	note := native.Notification{Workspace: "ws1", Title: "x"}

	item(t, f.native.Menu(), "For an hour").OnClick()
	assert.Contains(t, labels(f.native.Menu()), "Notifications paused until 15:30")
	require.NoError(t, f.native.Notify(note))
	assert.Empty(t, f.notifier.sent, "paused")

	// Kept: the app opened again is still paused.
	f.native = f.make(t)
	require.NoError(t, f.native.Notify(note))
	assert.Empty(t, f.notifier.sent)

	f.now = f.now.Add(61 * time.Minute)
	require.NoError(t, f.native.Notify(note))
	assert.Len(t, f.notifier.sent, 1, "the pause is over")

	item(t, f.native.Menu(), "Until tomorrow").OnClick()
	assert.Contains(t, labels(f.native.Menu()), "Notifications paused until tomorrow")
	item(t, f.native.Menu(), "Resume notifications").OnClick()
	assert.Contains(t, labels(f.native.Menu()), "Pause notifications")
}

func TestNative_Status(t *testing.T) {
	f := newFixture(t)
	assert.True(t, item(t, f.native.Menu(), "Online").Checked)
	f.native.Render()
	assert.Equal(t, native.StatusOnline, f.tray.status)

	item(t, f.native.Menu(), "Do not disturb").OnClick()
	assert.Equal(t, native.StatusDND, f.tray.status, "the menu bar's dot")
	assert.True(t, item(t, f.native.Menu(), "Do not disturb").Checked)
	assert.False(t, item(t, f.native.Menu(), "Online").Checked)
	assert.Contains(t, labels(f.native.Menu()), "Status: Do not disturb")
	assert.Eventually(t, func() bool {
		f.statusMu.Lock()
		defer f.statusMu.Unlock()
		return slices.Equal(f.statuses, []native.Status{native.StatusDND})
	}, time.Second, 10*time.Millisecond)

	require.NoError(t, f.native.Notify(native.Notification{Workspace: "ws1", Title: "x"}))
	assert.Empty(t, f.notifier.sent, "do not disturb")
}

func TestNative_ChooseStatus(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.native.ChooseStatus(context.Background(), native.StatusAway))
	assert.Equal(t, []native.Status{native.StatusAway}, f.statuses, "at once")
	assert.True(t, item(t, f.tray.items, "Away").Checked)
	f.native = f.make(t)
	assert.True(t, item(t, f.native.Menu(), "Away").Checked, "kept")
}

func TestNative_FollowStatus(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	require.NoError(t, f.native.FollowStatus(ctx, native.StatusOnline))
	assert.Empty(t, f.statuses, "already shown")

	require.NoError(t, f.native.FollowStatus(ctx, native.StatusDND))
	assert.Equal(t, []native.Status{native.StatusDND}, f.statuses, "set everywhere")
	assert.True(t, item(t, f.tray.items, "Do not disturb").Checked)

	// Said back by every workspace: nothing more.
	require.NoError(t, f.native.FollowStatus(ctx, native.StatusDND))
	require.NoError(t, f.native.FollowStatus(ctx, "offline"))
	require.NoError(t, f.native.FollowStatus(ctx, "invisible"))
	assert.Equal(t, []native.Status{native.StatusDND}, f.statuses)

	f.native = f.make(t)
	assert.True(t, item(t, f.native.Menu(), "Do not disturb").Checked, "kept")
}

func TestNative_StartAtLoginAndDock(t *testing.T) {
	f := newFixture(t)

	item(t, f.native.Menu(), "Open at login").OnClick()
	assert.True(t, f.autostart.on)
	assert.True(t, item(t, f.native.Menu(), "Open at login").Checked)

	assert.True(t, item(t, f.native.Menu(), "Show in Dock").Checked)
	item(t, f.native.Menu(), "Show in Dock").OnClick()
	assert.True(t, f.dock.hidden)
	assert.False(t, item(t, f.native.Menu(), "Show in Dock").Checked)

	// Kept: the app opened again hides its Dock icon at once.
	f.dock.hidden = false
	f.native = f.make(t)
	require.NoError(t, f.native.ServiceStartup(context.Background(), application.ServiceOptions{}))
	assert.True(t, f.dock.hidden)
}

func TestNative_Opened(t *testing.T) {
	f := newFixture(t)
	f.native.Startup()
	for _, info := range []map[string]any{
		{"workspace": "ws1"},
		{"workspace": "ws1", "path": "/chats/c1?thread=m1"},
		{"workspace": "ws1", "path": "//elsewhere.example/x"},
	} {
		f.native.Opened(notifications.NotificationResult{Response: notifications.NotificationResponse{UserInfo: info}})
	}
	assert.Equal(t, 3, f.focused)
	assert.Equal(t, []string{
		native.EventOpenWorkspace + ":ws1",
		native.EventOpenWorkspace + ":ws1/chats/c1?thread=m1",
		native.EventOpenWorkspace + ":ws1",
	}, f.events, "only a page of the workspace")
}

func TestNative_Downloaded(t *testing.T) {
	f := newFixture(t)
	item(t, f.native.Menu(), "For an hour").OnClick() // paused: the user just asked for it, told all the same
	f.native.Downloaded("/Users/me/Downloads/report (1).pdf")
	require.Len(t, f.notifier.sent, 1)
	sent := f.notifier.sent[0]
	assert.Equal(t, "report (1).pdf downloaded", sent.Title)

	f.native.Opened(notifications.NotificationResult{Response: notifications.NotificationResponse{UserInfo: sent.Data}})
	assert.Equal(t, []string{"/Users/me/Downloads/report (1).pdf"}, f.revealed)
	assert.Empty(t, f.events)
}

func TestNative_Log(t *testing.T) {
	var out bytes.Buffer
	n, err := native.New(native.Options{
		PrefsPath: filepath.Join(t.TempDir(), "p.json"),
		Log:       slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{ReplaceAttr: noTime})),
	})
	require.NoError(t, err)

	n.Log("error", "ws1", "boom")
	n.Log("warn", "", "careful")
	n.Log("debug", "ws2", "odd level")
	n.Log("info", "", "fyi")
	n.Log("error", "ws1", strings.Repeat("é", native.MaxLogMessage))

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 5)
	assert.Equal(t, `level=ERROR msg="page: boom" workspace=ws1`, lines[0])
	assert.Equal(t, `level=WARN msg="page: careful" workspace=""`, lines[1])
	assert.Equal(t, `level=WARN msg="page: odd level" workspace=ws2`, lines[2])
	assert.Equal(t, `level=INFO msg="page: fyi" workspace=""`, lines[3])
	assert.Contains(t, lines[4], "…", "cut")
	assert.Less(t, len(lines[4]), native.MaxLogMessage+100)
}

func noTime(_ []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey {
		return slog.Attr{}
	}
	return a
}

func TestNative_UpdatesMenu(t *testing.T) {
	f := newFixture(t)
	assert.NotContains(t, labels(f.native.Menu()), "Check for updates…", "no updates: no items")

	f.updates = &fakeUpdates{status: updates.Status{State: updates.StateOff}}
	f.native = f.make(t)
	assert.NotContains(t, labels(f.native.Menu()), "Check for updates…", "off: no items")

	cases := []struct {
		status updates.Status
		want   []string
	}{
		{updates.Status{State: updates.StateIdle}, []string{"Check for updates…"}},
		{updates.Status{State: updates.StateChecking}, []string{"Checking for updates…"}},
		{updates.Status{State: updates.StateDownloading, Version: "1.3.0"}, []string{"Downloading BusyPeople 1.3.0…"}},
		{updates.Status{State: updates.StateReady, Version: "1.3.0"}, []string{"Restart to update to 1.3.0"}},
		{updates.Status{State: updates.StateUpToDate}, []string{"BusyPeople is up to date", "Check for updates…"}},
		{updates.Status{State: updates.StateError}, []string{"Couldn’t check for updates", "Check for updates…"}},
	}
	for _, c := range cases {
		f.updates.status = c.status
		menu := labels(f.native.Menu())
		for _, want := range c.want {
			assert.Contains(t, menu, want, c.status.State)
		}
		assert.Contains(t, menu, "Receive beta updates", c.status.State)
	}

	f.updates.status = updates.Status{State: updates.StateChecking}
	assert.True(t, item(t, f.native.Menu(), "Checking for updates…").Disabled)

	f.updates.status = updates.Status{State: updates.StateIdle}
	item(t, f.native.Menu(), "Check for updates…").OnClick()
	assert.Equal(t, 1, f.updates.checks)

	f.updates.status = updates.Status{State: updates.StateReady, Version: "1.3.0"}
	item(t, f.native.Menu(), "Restart to update to 1.3.0").OnClick()
	assert.Equal(t, 1, f.updates.restarts)

	// The beta channel: kept, and checked on at once.
	assert.False(t, f.native.BetaUpdates())
	beta := item(t, f.native.Menu(), "Receive beta updates")
	assert.False(t, beta.Checked)
	beta.OnClick()
	assert.True(t, f.native.BetaUpdates())
	assert.Equal(t, 2, f.updates.checks)
	assert.True(t, f.make(t).BetaUpdates(), "kept in the preferences")
}
