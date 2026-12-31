// Package native is what the page calls in Go for the system around it:
// the app's version, notifications, the count on the app's icon, and the
// menu bar's icon with its menu (the workspaces and their unread counts,
// status, paused notifications, start at login, the Dock's icon, quit). It
// wraps Wails' notifications and dock services, which the page never calls.
package native

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/busypeopleapp/desktop/internal/updates"
)

// EventOpenWorkspace is sent to the page, with an Open, when the user
// opened a workspace from outside the window (a notification, the menu
// bar, ⌘1 to ⌘9): the window is in front, the page shows the workspace,
// at the Open's path when it has one.
const EventOpenWorkspace = "workspace:open"

// EventAddWorkspace is sent to the page, with an Add, when the user asked
// to add a workspace: from the menu bar, or following a link to one not
// added yet.
const EventAddWorkspace = "workspace:add"

// EventSearch is sent to the page when the user asked, from the menu bar,
// to search: the page opens its palette.
const EventSearch = "palette:open"

// The events sent to the page when the user finds a text in it: opening the
// find bar, going to the next match or the previous one.
const (
	EventFind         = "find:open"
	EventFindNext     = "find:next"
	EventFindPrevious = "find:previous"
)

// MaxLogMessage is the longest message of a page that Log keeps, in bytes:
// longer ones are cut.
const MaxLogMessage = 2000

// MaxShortcuts is how many workspaces have a shortcut: ⌘1 to ⌘9.
const MaxShortcuts = 9

// Notifier shows the system's notifications (Wails' notifications service).
type Notifier interface {
	CheckNotificationAuthorization() (bool, error)
	RequestNotificationAuthorization() (bool, error)
	SendNotification(options notifications.NotificationOptions) error
	SendNotificationWithActions(options notifications.NotificationOptions) error
	RegisterNotificationCategory(category notifications.NotificationCategory) error
	RemoveDeliveredNotification(identifier string) error
}

// Dock is the app's icon in the Dock or the taskbar (Wails' dock service).
type Dock interface {
	SetBadge(label string) error
	RemoveBadge() error
	HideAppIcon()
	ShowAppIcon()
}

// Autostart starts the app at login (Wails' autostart manager).
type Autostart interface {
	Enable() error
	Disable() error
	IsEnabled() (bool, error)
}

// Tray shows the menu bar's icon: the unread count beside it (empty for
// none), the status chosen (a dot unless online), the items in its menu.
type Tray interface {
	Render(count string, status Status, items []Item)
}

// Menus shows the app's menus: the menu bar's on macOS, the windows' on
// Linux.
type Menus interface {
	Render(menus []Item)
}

// Item is an item of a menu: the menu bar's icon's, or the app's.
type Item struct {
	// Label is the item's text.
	Label string
	// Role makes it one of the system's own items, which the system runs
	// (copy, paste, minimize...): it has no OnClick.
	Role Role
	// Separator makes it a line between groups, without anything else.
	Separator bool
	// Checkable shows a check, Checked whether it is on.
	Checkable bool
	Checked   bool
	// Accelerator is its shortcut, as Wails writes them (CmdOrCtrl+K).
	Accelerator string
	// Disabled greys it out: it tells, nothing to choose.
	Disabled bool
	// Children make it a submenu.
	Children []Item
	// OnClick runs when it is chosen.
	OnClick func()
}

// Workspace is a workspace added, for the menu bar.
type Workspace struct {
	ID       string
	Name     string
	SignedIn bool
	// UpdateRequired: its server asks for a newer app, so its pages
	// aren't shown.
	UpdateRequired bool
}

// Labels are the menu bar's texts, in the user's language: the page gives
// them, English until it does. SignedOut takes the workspace's name, Status
// the status chosen and PausedUntil the time, as %s.
type Labels struct {
	Open           string `json:"open"`
	Search         string `json:"search"`
	Add            string `json:"add"`
	SignedOut      string `json:"signedOut"`
	Status         string `json:"status"`
	Online         string `json:"online"`
	Away           string `json:"away"`
	DoNotDisturb   string `json:"doNotDisturb"`
	Pause          string `json:"pause"`
	PauseHour      string `json:"pauseHour"`
	PauseTomorrow  string `json:"pauseTomorrow"`
	PausedUntil    string `json:"pausedUntil"`
	PausedTomorrow string `json:"pausedTomorrow"`
	Resume         string `json:"resume"`
	StartAtLogin   string `json:"startAtLogin"`
	ShowInDock     string `json:"showInDock"`
	Quit           string `json:"quit"`
	// The updates: Downloading and RestartToUpdate take the new version.
	CheckForUpdates    string `json:"checkForUpdates"`
	CheckingForUpdates string `json:"checkingForUpdates"`
	Downloading        string `json:"downloading"`
	RestartToUpdate    string `json:"restartToUpdate"`
	UpToDate           string `json:"upToDate"`
	UpdateFailed       string `json:"updateFailed"`
	BetaUpdates        string `json:"betaUpdates"`
	// Downloaded is a download's notification; it takes the file's name.
	Downloaded string `json:"downloaded"`
	// The notifications' buttons.
	Notifications NotificationLabels `json:"notifications"`
	// The app's menus (AppMenus).
	Menus MenuLabels `json:"menus"`
}

// Updates is the app's updates, for the menu bar.
type Updates interface {
	Status() updates.Status
	Check()
	Restart() error
}

// Add is what EventAddWorkspace starts with.
type Add struct {
	// Address is the workspace's, when a link gave it.
	Address string `json:"address,omitempty"`
	// Path is the link's page, opened once the workspace is added.
	Path string `json:"path,omitempty"`
}

// Link is a link the browser handed to the app: a workspace held, at a
// page of it, or the address of one to add.
type Link struct {
	Workspace string `json:"workspace,omitempty"`
	Path      string `json:"path,omitempty"`
	Address   string `json:"address,omitempty"`
}

// Open is what EventOpenWorkspace opens: a workspace, at a page of it.
type Open struct {
	// Workspace is the workspace's id.
	Workspace string `json:"workspace"`
	// Path is the page, from /, with its query; empty for where it was.
	Path string `json:"path,omitempty"`
}

// Notification is a notification of a workspace's page.
type Notification struct {
	// Workspace is the workspace's id.
	Workspace string `json:"workspace"`
	// Subtitle names where it comes from: the workspace's name.
	Subtitle string `json:"subtitle"`
	// Title is the notification's title.
	Title string `json:"title"`
	// Body is its text.
	Body string `json:"body"`
	// Path is the page a click on it opens, from /; empty for where the
	// workspace was.
	Path string `json:"path,omitempty"`
	// Key is the page's name for it, which its actions come back with
	// (EventNotificationReply); empty when it has none.
	Key string `json:"key,omitempty"`
	// Reply gives it a reply field (a chat's), with a Key.
	Reply bool `json:"reply,omitempty"`
}

// Startup is the workspace to open at startup: the one the user chose,
// or the last one used.
type Startup struct {
	// StartWith is the one the user chose; empty for the last one used.
	StartWith string `json:"startWith"`
	// LastUsed is the one the window showed last; empty before any.
	LastUsed string `json:"lastUsed"`
	// Link is the link the app was opened with, before the page started.
	Link *Link `json:"link,omitempty"`
}

// Options are what the service works with. Notifier, Dock, Autostart and
// Tray are nil where the system has none for the app.
type Options struct {
	Version   string
	Notifier  Notifier
	Dock      Dock
	Autostart Autostart
	Tray      Tray
	// PrefsPath is where the preferences are kept.
	PrefsPath string
	// Workspaces lists the workspaces added, SetStatus sets the user's
	// status in every one signed in.
	Workspaces func() []Workspace
	SetStatus  func(ctx context.Context, status Status) error
	// Emit sends an event to the page, Focus brings the window to the
	// front, Quit quits the app.
	Emit  func(name string, data any)
	Focus func()
	Quit  func()
	// Reveal shows a file in Finder, Explorer or the file manager.
	Reveal func(path string)
	// Menus shows the app's menus; nil, the app has none of its own.
	Menus Menus
	// OS is the system the menus are for, runtime.GOOS by default.
	OS string
	// OpenURL opens an address in the system's browser, DevTools the
	// developer console of the window in front.
	OpenURL  func(address string)
	DevTools func()
	// Website and ReportProblem are the Help menu's addresses, LogPath
	// its log file; each empty, the menu doesn't have it.
	Website       string
	ReportProblem string
	LogPath       string
	// Licenses opens the third-party licenses' text, when no workspace
	// shows its Licenses page; nil, the menu has none.
	Licenses func()
	// Updates is the app's updates; nil, the menu has none.
	Updates Updates
	Log     *slog.Logger
	// Now is the time, time.Now by default.
	Now func() time.Time
}

// Native is the Wails service of the system around the page.
type Native struct {
	o Options

	mu     sync.Mutex
	counts map[string]int
	// current is the workspace the window shows, if any.
	current string
	prefs   Prefs
	labels  Labels
	authMu  sync.Mutex
	asked   bool
	sent    atomic.Uint64
	// started is set once the page asked for Startup; link waits for it.
	started bool
	link    *Link
	// categories are the labels of the notifications' categories
	// registered, ringing each workspace's call notification shown.
	categories *NotificationLabels
	ringing    map[string]string
}

// New makes the service, with the preferences kept at o.PrefsPath.
func New(o Options) (*Native, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.OS == "" {
		o.OS = runtime.GOOS
	}
	prefs, err := LoadPrefs(o.PrefsPath)
	if err != nil {
		return nil, err
	}
	return &Native{
		o:       o,
		counts:  map[string]int{},
		prefs:   prefs,
		labels:  EnglishLabels(),
		ringing: map[string]string{},
	}, nil
}

// EnglishLabels are the menu bar's texts until the page gives them.
func EnglishLabels() Labels {
	return Labels{
		Open:           "Open BusyPeople",
		Search:         "Search BusyPeople…",
		Add:            "Add a workspace…",
		SignedOut:      "%s (signed out)",
		Status:         "Status: %s",
		Online:         "Online",
		Away:           "Away",
		DoNotDisturb:   "Do not disturb",
		Pause:          "Pause notifications",
		PauseHour:      "For an hour",
		PauseTomorrow:  "Until tomorrow",
		PausedUntil:    "Notifications paused until %s",
		PausedTomorrow: "Notifications paused until tomorrow",
		Resume:         "Resume notifications",
		StartAtLogin:   "Open at login",
		ShowInDock:     "Show in Dock",
		Quit:           "Quit BusyPeople",

		CheckForUpdates:    "Check for updates…",
		CheckingForUpdates: "Checking for updates…",
		Downloading:        "Downloading BusyPeople %s…",
		RestartToUpdate:    "Restart to update to %s",
		UpToDate:           "BusyPeople is up to date",
		UpdateFailed:       "Couldn’t check for updates",
		BetaUpdates:        "Receive beta updates",
		Downloaded:         "%s downloaded",
		Notifications:      englishNotificationLabels(),
		Menus:              englishMenuLabels(),
	}
}

// BetaUpdates tells whether the user chose the beta updates.
//
//wails:ignore
func (n *Native) BetaUpdates() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.prefs.BetaUpdates
}

// Version is the app's version: a release's (1.2.3), or dev.
func (n *Native) Version() string {
	return n.o.Version
}

// Log writes a page's line to the app's log (level "info", "warn" or
// "error"; any other is a warning), with its workspace (none: the shell's
// own), so a workspace not shown that fails leaves a trace. The page never
// holds a session token; its message is cut at MaxLogMessage bytes.
func (n *Native) Log(level, workspace, message string) {
	if len(message) > MaxLogMessage {
		message = strings.ToValidUTF8(message[:MaxLogMessage], "") + "…"
	}
	lvl := slog.LevelWarn
	switch level {
	case "info":
		lvl = slog.LevelInfo
	case "error":
		lvl = slog.LevelError
	}
	n.o.Log.Log(context.Background(), lvl, "page: "+message, "workspace", workspace)
}

// Notify shows a notification of a workspace, unless the user paused them
// or chose not to be disturbed, and once they allowed them: the first one
// asks the system, which asks the user.
func (n *Native) Notify(note Notification) error {
	if n.o.Notifier == nil || n.quiet() || !n.allowedToNotify() {
		return nil
	}
	options := notifications.NotificationOptions{
		ID:       fmt.Sprintf("%s-%d-%d", note.Workspace, n.o.Now().UnixNano(), n.sent.Add(1)),
		Title:    note.Title,
		Subtitle: note.Subtitle,
		Body:     note.Body,
		ThreadID: n.threadID(note.Workspace, note.Subtitle),
		Data:     map[string]any{"workspace": note.Workspace, "path": note.Path, "key": note.Key},
	}
	if note.Reply && note.Key != "" {
		options.CategoryID = CategoryMessage
		return n.o.Notifier.SendNotificationWithActions(options)
	}
	return n.o.Notifier.SendNotification(options)
}

// Downloaded tells that a download was kept: a notification, which shows
// the file when clicked. Sent even with notifications paused: the user
// just asked for it.
//
//wails:ignore
func (n *Native) Downloaded(path string) {
	if n.o.Notifier == nil || !n.allowedToNotify() {
		return
	}
	n.mu.Lock()
	label := n.labels.Downloaded
	n.mu.Unlock()
	if label == "" {
		label = EnglishLabels().Downloaded
	}
	id := fmt.Sprintf("download-%d-%d", n.o.Now().UnixNano(), n.sent.Add(1))
	err := n.o.Notifier.SendNotification(notifications.NotificationOptions{
		ID:    id,
		Title: fmt.Sprintf(label, filepath.Base(path)),
		Data:  map[string]any{"reveal": path},
	})
	if err != nil {
		n.o.Log.Warn("failed to tell a download", "error", err)
	}
}

// SetBadge sets a workspace's unread count; the app's icon and the menu
// bar show the workspaces' total, nothing at 0.
func (n *Native) SetBadge(workspace string, count int) error {
	n.mu.Lock()
	if count > 0 {
		n.counts[workspace] = count
	} else {
		delete(n.counts, workspace)
	}
	label := badgeLabel(n.total())
	n.mu.Unlock()

	n.Render()
	if n.o.Dock == nil {
		return nil
	}
	if label == "" {
		return n.o.Dock.RemoveBadge()
	}
	return n.o.Dock.SetBadge(label)
}

// SetCurrent tells which workspace the window shows, empty when none: the
// menu bar checks it, and it is the last one used.
func (n *Native) SetCurrent(workspace string) {
	n.mu.Lock()
	changed := n.current != workspace
	n.current = workspace
	n.mu.Unlock()
	if !changed {
		return
	}
	if workspace == "" {
		n.Render()
		return
	}
	n.update(func(p *Prefs) { p.LastUsed = workspace })
}

// Startup tells which workspace to open at startup. The page checks that
// it is still there.
func (n *Native) Startup() Startup {
	n.mu.Lock()
	defer n.mu.Unlock()
	link := n.link
	n.started, n.link = true, nil
	return Startup{StartWith: n.prefs.StartWith, LastUsed: n.prefs.LastUsed, Link: link}
}

// Follow opens a link the browser handed to the app, in front: its
// workspace at its page, or the form to add the workspace, filled in.
// Before the page started, the link waits for it (Startup).
//
//wails:ignore
func (n *Native) Follow(l Link) {
	if l.Workspace != "" {
		n.Show(Open{Workspace: l.Workspace, Path: l.Path})
		return
	}
	n.mu.Lock()
	if !n.started {
		n.link = &l
		n.mu.Unlock()
		n.o.Focus()
		return
	}
	n.mu.Unlock()
	n.open(EventAddWorkspace, Add{Address: l.Address, Path: l.Path})
}

// SetStartWith chooses the workspace opened at startup; empty for the last
// one used.
func (n *Native) SetStartWith(workspace string) {
	n.update(func(p *Prefs) { p.StartWith = workspace })
}

// SetLabels gives the menu bar's texts in the user's language.
func (n *Native) SetLabels(labels Labels) {
	n.mu.Lock()
	n.labels = labels
	n.mu.Unlock()
	n.registerCategories(labels.Notifications)
	n.Render()
}

// Render shows the menu bar's icon again: the workspaces or the counts
// changed.
//
//wails:ignore
func (n *Native) Render() {
	if n.o.Menus != nil {
		n.o.Menus.Render(n.AppMenus())
	}
	if n.o.Tray == nil {
		return
	}
	n.mu.Lock()
	label, status := badgeLabel(n.total()), n.prefs.Status
	n.mu.Unlock()
	if status == "" {
		status = StatusOnline
	}
	n.o.Tray.Render(label, status, n.Menu())
}

// Menu is the menu bar's menu, as it is now.
//
//wails:ignore
func (n *Native) Menu() []Item {
	n.mu.Lock()
	l, prefs, current := n.labels, n.prefs, n.current
	counts := maps.Clone(n.counts)
	n.mu.Unlock()

	items := []Item{
		{Label: l.Open, OnClick: n.o.Focus},
		{Label: l.Search, Accelerator: "CmdOrCtrl+K", OnClick: func() { n.open(EventSearch, nil) }},
		{Separator: true},
	}
	items = append(items, n.workspaceItems(l, counts, current)...)
	items = append(items,
		Item{Label: l.Add, OnClick: func() { n.open(EventAddWorkspace, Add{}) }},
		Item{Separator: true},
		n.statusMenu(l, prefs.Status),
		n.pauseMenu(l, prefs.PausedUntil),
		Item{Separator: true},
	)
	if up := n.updatesMenu(l, prefs.BetaUpdates); len(up) > 0 {
		items = append(append(items, up...), Item{Separator: true})
	}
	if n.o.Autostart != nil {
		on, err := n.o.Autostart.IsEnabled()
		if err != nil {
			n.o.Log.Warn("failed to read the start at login", "error", err)
		}
		items = append(
			items,
			Item{Label: l.StartAtLogin, Checkable: true, Checked: on, OnClick: func() { n.setAutostart(!on) }},
		)
	}
	if n.o.Dock != nil {
		items = append(
			items,
			Item{
				Label:     l.ShowInDock,
				Checkable: true,
				Checked:   !prefs.HideDock,
				OnClick:   func() { n.setHideDock(!prefs.HideDock) },
			},
		)
	}
	return append(items,
		Item{Separator: true},
		Item{Label: l.Quit, Accelerator: QuitShortcut, OnClick: n.o.Quit},
	)
}

// OpenNth opens the workspace at index i of the list (0 first), as ⌘1 to
// ⌘9 do; nothing when there is none.
//
//wails:ignore
func (n *Native) OpenNth(i int) {
	if n.o.Workspaces == nil {
		return
	}
	list := n.o.Workspaces()
	if i < 0 || i >= len(list) {
		return
	}
	n.open(EventOpenWorkspace, Open{Workspace: list[i].ID})
}

// Find opens the page's find bar, as ⌘F does.
//
//wails:ignore
func (n *Native) Find() { n.open(EventFind, nil) }

// FindNext goes to the find bar's next match, as ⌘G does.
//
//wails:ignore
func (n *Native) FindNext() { n.open(EventFindNext, nil) }

// FindPrevious goes to the find bar's previous match, as ⇧⌘G does.
//
//wails:ignore
func (n *Native) FindPrevious() { n.open(EventFindPrevious, nil) }

// Opened handles the user's answer to a notification:
//   - a reply (a chat's) and the call's Answer and Decline go to the page
//     (EventNotificationReply, EventNotificationAction), which acts on
//     them where it stands: the window stays where it is;
//   - a click brings the window to the front, at the workspace's page,
//     once the page started (Startup) when the click launched the app.
//
// Wails calls it on the system's thread: it is called on a goroutine.
//
//wails:ignore
func (n *Native) Opened(result notifications.NotificationResult) {
	if result.Error != nil {
		// A click on Windows' group of notifications says nothing else.
		n.o.Log.Warn("failed to read a notification's response", "error", result.Error)
		n.o.Focus()
		return
	}
	info := result.Response.UserInfo
	if ws, ok := info["workspace"].(string); ok && ws != "" {
		path, _ := info["path"].(string)
		if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
			path = "" // only a page of the workspace
		}
		if n.act(ws, path, result.Response) {
			return
		}
		n.Show(Open{Workspace: ws, Path: path})
		return
	}
	if path, ok := result.Response.UserInfo["reveal"].(string); ok && path != "" && n.o.Reveal != nil {
		n.o.Reveal(path)
		return
	}
	n.o.Focus()
}

// ChooseStatus keeps the status the user chose (in the menu bar, or a
// page's) and sets it in every workspace signed in; the error is the first
// workspace's that failed.
//
//wails:ignore
func (n *Native) ChooseStatus(ctx context.Context, s Status) error {
	n.update(func(p *Prefs) { p.Status = s })
	return n.applyStatus(ctx, s)
}

// FollowStatus takes a status a workspace's server says the user has, chosen
// elsewhere (the browser, the phone): if it isn't the one shown, it becomes
// it, in the menu bar and in every workspace, as if chosen in the menu. The
// servers then say it back, which changes nothing.
//
//wails:ignore
func (n *Native) FollowStatus(ctx context.Context, s Status) error {
	switch s {
	case StatusOnline, StatusAway, StatusDND:
	default:
		return nil
	}
	// Several workspaces say it at once: the first one changes it.
	n.mu.Lock()
	shown := n.prefs.Status
	if shown == "" {
		shown = StatusOnline
	}
	if shown == s {
		n.mu.Unlock()
		return nil
	}
	n.prefs.Status = s
	n.mu.Unlock()
	n.update(func(*Prefs) {})
	n.o.Log.InfoContext(ctx, "status followed", "status", s)
	return n.applyStatus(ctx, s)
}

// ServiceStartup starts the Wails services it wraps, which the app doesn't
// register (the page never calls them), applies the preferences, and shows
// the menu bar's icon.
func (n *Native) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	for _, s := range []any{n.o.Notifier, n.o.Dock} {
		if starter, ok := s.(interface {
			ServiceStartup(context.Context, application.ServiceOptions) error
		}); ok {
			if err := starter.ServiceStartup(ctx, options); err != nil {
				return err
			}
		}
	}
	n.mu.Lock()
	prefs := n.prefs
	n.mu.Unlock()
	if prefs.HideDock && n.o.Dock != nil {
		n.o.Dock.HideAppIcon()
	}
	if prefs.Status != "" && prefs.Status != StatusOnline {
		go func() { _ = n.applyStatus(context.WithoutCancel(ctx), prefs.Status) }()
	}
	n.Render()
	return nil
}

// ServiceShutdown stops them.
func (n *Native) ServiceShutdown() error {
	for _, s := range []any{n.o.Notifier, n.o.Dock} {
		if stopper, ok := s.(interface{ ServiceShutdown() error }); ok {
			if err := stopper.ServiceShutdown(); err != nil {
				return err
			}
		}
	}
	return nil
}

// statusMenu is the submenu of the status the user chose, for every
// workspace.
func (n *Native) statusMenu(l Labels, current Status) Item {
	if current == "" {
		current = StatusOnline
	}
	choice := func(label string, s Status) Item {
		return Item{Label: label, Checkable: true, Checked: current == s, OnClick: func() { n.setStatus(s) }}
	}
	name := map[Status]string{StatusOnline: l.Online, StatusAway: l.Away, StatusDND: l.DoNotDisturb}[current]
	return Item{Label: fmt.Sprintf(l.Status, name), Children: []Item{
		choice(l.Online, StatusOnline),
		choice(l.Away, StatusAway),
		choice(l.DoNotDisturb, StatusDND),
	}}
}

// pauseMenu is the submenu that pauses the notifications, or says until
// when they are and resumes them.
func (n *Native) pauseMenu(l Labels, until time.Time) Item {
	now := n.o.Now()
	if until.After(now) {
		label := fmt.Sprintf(l.PausedUntil, until.Format("15:04"))
		if y, m, d := until.Date(); y != now.Year() || m != now.Month() || d != now.Day() {
			label = l.PausedTomorrow
		}
		return Item{Label: label, Children: []Item{
			{Label: l.Resume, OnClick: func() { n.pause(time.Time{}) }},
		}}
	}
	return Item{Label: l.Pause, Children: []Item{
		{Label: l.PauseHour, OnClick: func() { n.pause(n.o.Now().Add(time.Hour)) }},
		{Label: l.PauseTomorrow, OnClick: func() { n.pause(tomorrowMorning(n.o.Now())) }},
	}}
}

// updatesMenu is the menu's updates: where they are, what to do, and the
// beta channel; none when this build doesn't update.
func (n *Native) updatesMenu(l Labels, beta bool) []Item {
	if n.o.Updates == nil {
		return nil
	}
	st := n.o.Updates.Status()
	check := Item{Label: l.CheckForUpdates, OnClick: n.o.Updates.Check}
	var items []Item
	switch st.State {
	case updates.StateOff:
		return nil
	case updates.StateChecking:
		items = []Item{{Label: l.CheckingForUpdates, Disabled: true}}
	case updates.StateDownloading:
		items = []Item{{Label: fmt.Sprintf(l.Downloading, st.Version), Disabled: true}}
	case updates.StateReady:
		items = []Item{{Label: fmt.Sprintf(l.RestartToUpdate, st.Version), OnClick: func() {
			if err := n.o.Updates.Restart(); err != nil {
				n.o.Log.Warn("failed to restart to update", "error", err)
			}
		}}}
	case updates.StateUpToDate:
		items = []Item{{Label: l.UpToDate, Disabled: true}, check}
	case updates.StateError:
		items = []Item{{Label: l.UpdateFailed, Disabled: true}, check}
	case updates.StateIdle:
		items = []Item{check}
	}
	return append(items, Item{
		Label:     l.BetaUpdates,
		Checkable: true,
		Checked:   beta,
		OnClick:   func() { n.setBetaUpdates(!beta) },
	})
}

// setBetaUpdates changes the channel, and checks on the new one.
func (n *Native) setBetaUpdates(on bool) {
	n.update(func(p *Prefs) { p.BetaUpdates = on })
	n.o.Log.Info("beta updates", "on", on)
	if n.o.Updates != nil {
		n.o.Updates.Check()
	}
}

// open brings the window to the front and tells the page what to show.
func (n *Native) open(event string, data any) {
	n.o.Focus()
	n.o.Emit(event, data)
}

// setStatus keeps the user's status and sets it in every workspace.
func (n *Native) setStatus(s Status) {
	n.update(func(p *Prefs) { p.Status = s })
	go func() { _ = n.applyStatus(context.Background(), s) }()
}

// applyStatus sets the status in every workspace signed in.
func (n *Native) applyStatus(ctx context.Context, s Status) error {
	if n.o.SetStatus == nil {
		return nil
	}
	err := n.o.SetStatus(ctx, s)
	if err != nil {
		n.o.Log.WarnContext(ctx, "failed to set the status everywhere", "status", s, "error", err)
	}
	return err
}

// pause pauses the notifications until then; zero resumes them.
func (n *Native) pause(until time.Time) {
	n.update(func(p *Prefs) { p.PausedUntil = until })
}

// setHideDock hides or shows the app's icon in the Dock.
func (n *Native) setHideDock(hide bool) {
	if hide {
		n.o.Dock.HideAppIcon()
	} else {
		n.o.Dock.ShowAppIcon()
	}
	n.update(func(p *Prefs) { p.HideDock = hide })
}

// setAutostart starts the app at login, or no more.
func (n *Native) setAutostart(on bool) {
	var err error
	if on {
		err = n.o.Autostart.Enable()
	} else {
		err = n.o.Autostart.Disable()
	}
	if err != nil {
		n.o.Log.Warn("failed to change the start at login", "on", on, "error", err)
	}
	n.Render()
}

// update changes the preferences, keeps them, and shows the menu again.
func (n *Native) update(change func(*Prefs)) {
	n.mu.Lock()
	change(&n.prefs)
	prefs := n.prefs
	n.mu.Unlock()
	if err := prefs.save(n.o.PrefsPath); err != nil {
		n.o.Log.Warn("failed to keep the preferences", "error", err)
	}
	n.Render()
}

// quiet tells whether the notifications are paused, or the user doesn't
// want to be disturbed.
func (n *Native) quiet() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.prefs.Status == StatusDND || n.prefs.PausedUntil.After(n.o.Now())
}

// total is the workspaces' unread count; the caller holds mu.
func (n *Native) total() int {
	total := 0
	for _, c := range n.counts {
		total += c
	}
	return total
}

// allowedToNotify tells whether the user allows the notifications, which
// they may change in the system's settings at any time. The system asks
// them once, at the first notification: the answer is theirs.
func (n *Native) allowedToNotify() bool {
	n.authMu.Lock()
	defer n.authMu.Unlock()
	allowed, err := n.o.Notifier.CheckNotificationAuthorization()
	if err == nil && !allowed && !n.asked {
		n.asked = true
		allowed, err = n.o.Notifier.RequestNotificationAuthorization()
	}
	if err != nil {
		n.o.Log.Warn("failed to check the notifications' authorization", "error", err)
		return false
	}
	return allowed
}

// badgeLabel is a count as the app's icon shows it: nothing at 0, 99+ at
// most.
func badgeLabel(count int) string {
	switch {
	case count <= 0:
		return ""
	case count > 99:
		return "99+"
	default:
		return strconv.Itoa(count)
	}
}

// tomorrowMorning is 8 in the morning, the day after now.
func tomorrowMorning(now time.Time) time.Time {
	y, m, d := now.AddDate(0, 0, 1).Date()
	return time.Date(y, m, d, 8, 0, 0, 0, now.Location())
}
