package main

import (
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/busypeopleapp/desktop/internal/native"

	_ "embed"
)

// trayTemplateIcon is the menu bar's icon on macOS: the logo in black and
// transparency, which the system shows white or black to suit the bar.
//
//go:embed assets/tray-template.png
var trayTemplateIcon []byte

// trayIcon is the icon of the system tray elsewhere: the logo in colour.
//
//go:embed assets/tray.png
var trayIcon []byte

// trayView shows the native service's menu in the menu bar (the system
// tray on Windows and Linux). Its tray comes with the app, after the
// service is made: renders before it are dropped, ServiceStartup renders
// again.
type trayView struct {
	mu   sync.Mutex
	tray *application.SystemTray
}

// Render shows the unread count and the status's dot beside the icon, and
// the items in its menu.
func (v *trayView) Render(count string, status native.Status, items []native.Item) {
	v.mu.Lock()
	tray := v.tray
	v.mu.Unlock()
	if tray == nil {
		return
	}
	menu := application.NewMenu()
	addItems(menu, items)
	tray.SetMenu(menu)
	tray.SetLabel(native.TrayLabel(count, status))
}

// attach gives the view its tray, with the app's icon.
func (v *trayView) attach(tray *application.SystemTray) {
	// The status's dot is colored: Wails' default parser drops colors, and
	// its documentation asks to replace it.
	application.SystemTrayLabelParser = native.ParseTrayLabel //nolint:reassign // Wails' own extension point.
	if runtime.GOOS == goosMacOS {
		tray.SetTemplateIcon(trayTemplateIcon)
	} else {
		tray.SetIcon(trayIcon)
	}
	tray.SetTooltip("BusyPeople")
	v.mu.Lock()
	v.tray = tray
	v.mu.Unlock()
}

// addItems adds the native service's items to a Wails menu.
func addItems(menu *application.Menu, items []native.Item) {
	for _, it := range items {
		switch {
		case it.Separator:
			menu.AddSeparator()
		case it.Role != "":
			addRole(menu, it)
		case len(it.Children) > 0:
			addItems(menu.AddSubmenu(it.Label), it.Children)
		default:
			var mi *application.MenuItem
			if it.Checkable {
				mi = menu.AddCheckbox(it.Label, it.Checked)
			} else {
				mi = menu.Add(it.Label)
			}
			if it.Accelerator != "" {
				mi.SetAccelerator(it.Accelerator)
			}
			if it.Disabled {
				mi.SetEnabled(false)
			}
			if click := it.OnClick; click != nil {
				mi.OnClick(func(*application.Context) { click() })
			}
		}
	}
}

// autostart is the app's start at login, once the app is made.
type autostart struct {
	app **application.App
}

func (a autostart) Enable() error            { return (*a.app).Autostart.Enable() }
func (a autostart) Disable() error           { return (*a.app).Autostart.Disable() }
func (a autostart) IsEnabled() (bool, error) { return (*a.app).Autostart.IsEnabled() }
