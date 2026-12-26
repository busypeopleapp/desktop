package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/busypeopleapp/desktop/frontend"
	"github.com/busypeopleapp/desktop/internal/native"
	"github.com/busypeopleapp/desktop/internal/notices"
)

// websiteURL is BusyPeople's website, in the Help menu.
const websiteURL = "https://busypeople.app"

// reportURL is where the Help menu sends a problem to report: the
// repository's new issue, which the release workflow sets to its own
// (-X main.reportURL=...).
var reportURL = "https://github.com/busypeopleapp/desktop/issues/new"

// roles are Wails' items for the native service's roles: the system runs
// them, in the window in front.
var roles = map[native.Role]application.Role{
	native.RoleAbout:              application.About,
	native.RoleServices:           application.ServicesMenu,
	native.RoleHide:               application.Hide,
	native.RoleHideOthers:         application.HideOthers,
	native.RoleShowAll:            application.UnHide,
	native.RoleCloseWindow:        application.CloseWindow,
	native.RoleUndo:               application.Undo,
	native.RoleRedo:               application.Redo,
	native.RoleCut:                application.Cut,
	native.RoleCopy:               application.Copy,
	native.RolePaste:              application.Paste,
	native.RolePasteAndMatchStyle: application.PasteAndMatchStyle,
	native.RoleDelete:             application.Delete,
	native.RoleSelectAll:          application.SelectAll,
	native.RoleReload:             application.Reload,
	native.RoleActualSize:         application.ResetZoom,
	native.RoleZoomIn:             application.ZoomIn,
	native.RoleZoomOut:            application.ZoomOut,
	native.RoleFullScreen:         application.ToggleFullscreen,
	native.RoleMinimize:           application.Minimise,
	native.RoleZoom:               application.Zoom,
	native.RoleBringAllToFront:    application.Front,
}

// menusView shows the native service's menus as the app's, once the app
// has launched: Wails can't set them while it starts (the services start
// before its menus can be made). Renders before then are kept, and shown
// at launch.
type menusView struct {
	mu      sync.Mutex
	app     **application.App
	started bool
	pending []native.Item
}

// Render replaces the app's menus, or keeps them for the launch.
func (v *menusView) Render(menus []native.Item) {
	v.mu.Lock()
	started := v.started
	if !started {
		v.pending = menus
	}
	v.mu.Unlock()
	if started {
		v.set(menus)
	}
}

// attach shows the app's menus once Wails can make them: when the app
// has launched.
func (v *menusView) attach(app *application.App) {
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		v.launched()
	})
}

// launched shows the menus kept, the app being ready for them.
func (v *menusView) launched() {
	v.mu.Lock()
	v.started = true
	menus := v.pending
	v.pending = nil
	v.mu.Unlock()
	if menus != nil {
		v.set(menus)
	}
}

// set replaces the app's menus. Never under v.mu: Wails sets them on the
// main thread, and waits for it.
func (v *menusView) set(menus []native.Item) {
	app := *v.app
	if app == nil {
		return
	}
	menu := application.NewMenu()
	addItems(menu, menus)
	app.Menu.Set(menu)
}

// openDevTools opens the developer console of the window in front, or of
// the app's window. Builds without the devtools tag have none: see the
// packaging skill.
func openDevTools(app *application.App) {
	win := app.Window.Current()
	if win == nil {
		win, _ = app.Window.GetByName("main")
	}
	if win != nil {
		win.OpenDevTools()
	}
}

// addRole adds one of the system's items, with the item's label.
func addRole(menu *application.Menu, it native.Item) {
	role, ok := roles[it.Role]
	if !ok {
		return
	}
	one := application.NewMenu()
	one.AddRole(role)
	item := one.ItemAt(0)
	if item == nil {
		return
	}
	if it.Label != "" {
		item.SetLabel(it.Label)
	}
	menu.Append(one)
}

// openLicenses opens the third-party licenses' text with the system's app
// for it.
func openLicenses(app *application.App, log *slog.Logger) {
	path, err := notices.Write(frontend.Dist(), os.Getenv("APPDIR"), filepath.Join(os.TempDir(), productName))
	if err == nil {
		err = app.Browser.OpenFile(path)
	}
	if err != nil {
		log.Warn("failed to open the third-party licenses", "error", err)
	}
}
