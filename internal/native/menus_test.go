package native_test

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/native"
)

// menus is a fake of the app's menus: what they show last.
type menus struct {
	items   []native.Item
	renders int
}

func (m *menus) Render(items []native.Item) {
	m.items = items
	m.renders++
}

// menusFixture is a service for the app's menus on os, with what its
// menus did.
type menusFixture struct {
	native   *native.Native
	menus    *menus
	opened   []string
	revealed []string
	devTools int
	licenses int
	events   []string
}

func newMenusFixture(t *testing.T, os string) *menusFixture {
	t.Helper()
	f := &menusFixture{menus: &menus{}}
	n, err := native.New(native.Options{
		OS:        os,
		PrefsPath: filepath.Join(t.TempDir(), "preferences.json"),
		Menus:     f.menus,
		Workspaces: func() []native.Workspace {
			return []native.Workspace{
				{ID: "ws1", Name: "Acme", SignedIn: true},
				{ID: "ws2", Name: "Globex", SignedIn: false},
			}
		},
		Emit:          func(name string, data any) { f.events = append(f.events, name+":"+data.(native.Open).Workspace) },
		Focus:         func() {},
		Quit:          func() {},
		OpenURL:       func(address string) { f.opened = append(f.opened, address) },
		Reveal:        func(path string) { f.revealed = append(f.revealed, path) },
		DevTools:      func() { f.devTools++ },
		Licenses:      func() { f.licenses++ },
		Website:       "https://busypeople.app",
		ReportProblem: "https://github.com/busypeopleapp/desktop/issues/new",
		LogPath:       "/logs/BusyPeople.log",
		Log:           slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	f.native = n
	return f
}

// menu finds a menu of the app by its label.
func menu(t *testing.T, items []native.Item, label string) native.Item {
	t.Helper()
	for _, it := range items {
		if it.Label == label {
			return it
		}
	}
	t.Fatalf("no menu %q", label)
	return native.Item{}
}

func TestNative_AppMenus_Mac(t *testing.T) {
	f := newMenusFixture(t, "darwin")
	menus := f.native.AppMenus()

	assert.Equal(t, []string{"BusyPeople", "File", "Edit", "View", "Window", "Help"}, labels(menus))

	edit := menu(t, menus, "Edit")
	assert.Equal(t, native.RoleCopy, item(t, edit.Children, "Copy").Role)
	assert.Equal(t, native.RolePaste, item(t, edit.Children, "Paste").Role)

	window := menu(t, menus, "Window").Children
	assert.Equal(t, []string{
		"Minimize", "Zoom", "Acme", "Globex (signed out)", "Developer console", "Bring all to front",
	}, labels(window))
	assert.Equal(t, "CmdOrCtrl+1", item(t, window, "Acme").Accelerator)
	assert.Equal(t, "CmdOrCtrl+2", item(t, window, "Globex (signed out)").Accelerator)
	assert.Equal(t, native.DevToolsShortcut, item(t, window, "Developer console").Accelerator)

	item(t, window, "Globex (signed out)").OnClick()
	assert.Equal(t, []string{native.EventOpenWorkspace + ":ws2"}, f.events)
	item(t, window, "Developer console").OnClick()
	assert.Equal(t, 1, f.devTools)
}

func TestNative_AppMenus_Find(t *testing.T) {
	var events []string
	n, err := native.New(native.Options{
		OS:        "darwin",
		PrefsPath: filepath.Join(t.TempDir(), "preferences.json"),
		Emit:      func(name string, _ any) { events = append(events, name) },
		Focus:     func() {},
	})
	require.NoError(t, err)
	edit := menu(t, n.AppMenus(), "Edit").Children

	for _, tc := range []struct{ label, shortcut string }{
		{"Find…", native.FindShortcut},
		{"Find next", native.FindNextShortcut},
		{"Find previous", native.FindPreviousShortcut},
	} {
		it := item(t, edit, tc.label)
		assert.Equal(t, tc.shortcut, it.Accelerator)
		it.OnClick()
	}
	assert.Equal(t, []string{native.EventFind, native.EventFindNext, native.EventFindPrevious}, events)
}

func TestNative_AppMenus_Linux(t *testing.T) {
	f := newMenusFixture(t, "linux")
	menus := f.native.AppMenus()

	// No Edit menu: Wails' items there do nothing and would take Ctrl+C.
	assert.Equal(t, []string{"File", "View", "Window", "Help"}, labels(menus))
	assert.Equal(t, []string{"Quit BusyPeople"}, labels(menu(t, menus, "File").Children))
	assert.NotContains(t, labels(menu(t, menus, "Window").Children), "Bring all to front")
}

func TestNative_AppMenus_Help(t *testing.T) {
	f := newMenusFixture(t, "darwin")
	help := menu(t, f.native.AppMenus(), "Help").Children

	assert.Equal(t, []string{"BusyPeople website", "Report a problem…", "Third-party licenses", "Show the logs"},
		labels(help))
	item(t, help, "BusyPeople website").OnClick()
	item(t, help, "Report a problem…").OnClick()
	item(t, help, "Third-party licenses").OnClick()
	item(t, help, "Show the logs").OnClick()
	assert.Equal(t, []string{"https://busypeople.app", "https://github.com/busypeopleapp/desktop/issues/new"}, f.opened)
	assert.Equal(t, []string{"/logs/BusyPeople.log"}, f.revealed)
	assert.Equal(t, 1, f.licenses)
}

func TestNative_AppMenus_Licenses(t *testing.T) {
	workspaces := []native.Workspace{
		{ID: "ws1", Name: "Acme", SignedIn: true},
		{ID: "ws2", Name: "Globex"},
		{ID: "ws3", Name: "Initech", SignedIn: true, UpdateRequired: true},
	}
	for name, tc := range map[string]struct {
		current string
		page    bool
	}{
		"signed in":       {"ws1", true},
		"no workspace":    {"", false},
		"signed out":      {"ws2", false},
		"update required": {"ws3", false},
		"removed":         {"ws4", false},
	} {
		t.Run(name, func(t *testing.T) {
			m := &menus{}
			var opened []native.Open
			texts := 0
			n, err := native.New(native.Options{
				OS:         "darwin",
				PrefsPath:  filepath.Join(t.TempDir(), "p.json"),
				Menus:      m,
				Workspaces: func() []native.Workspace { return workspaces },
				Emit:       func(_ string, data any) { opened = append(opened, data.(native.Open)) },
				Focus:      func() {},
				Licenses:   func() { texts++ },
				Log:        slog.New(slog.DiscardHandler),
			})
			require.NoError(t, err)
			// The menu made before the workspace is shown follows it too.
			help := menu(t, n.AppMenus(), "Help").Children
			n.SetCurrent(tc.current)
			item(t, help, "Third-party licenses").OnClick()

			if tc.page {
				assert.Equal(t, []native.Open{{Workspace: tc.current, Path: "/licences"}}, opened)
				assert.Zero(t, texts)
			} else {
				assert.Empty(t, opened)
				assert.Equal(t, 1, texts)
			}
		})
	}
}

func TestNative_AppMenus_WithoutOptions(t *testing.T) {
	n, err := native.New(native.Options{OS: "darwin", PrefsPath: filepath.Join(t.TempDir(), "p.json")})
	require.NoError(t, err)
	menus := n.AppMenus()

	// Neither Help nor the developer console without what they open.
	assert.Equal(t, []string{"BusyPeople", "File", "Edit", "View", "Window"}, labels(menus))
	assert.Equal(t, []string{"Minimize", "Zoom", "Bring all to front"}, labels(menu(t, menus, "Window").Children))
}

func TestNative_AppMenus_Labels(t *testing.T) {
	f := newMenusFixture(t, "darwin")
	l := native.EnglishLabels()
	l.Menus.Edit = "Édition"
	l.Menus.Copy = "Copier"

	f.native.SetLabels(l)

	require.Positive(t, f.menus.renders)
	edit := menu(t, f.menus.items, "Édition")
	assert.Equal(t, native.RoleCopy, item(t, edit.Children, "Copier").Role)
}
