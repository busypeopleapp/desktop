package main

import (
	"fmt"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// callWindowURL is the call window's page: the frontend renders the call
// there instead of the shell.
const callWindowURL = "/?window=call"

// The call window's size, and its size made small (⌘M).
const (
	callWidth       = 960
	callHeight      = 640
	callSmallWidth  = 320
	callSmallHeight = 200
)

// mediaPermissions lets the pages use the camera and the microphone: the
// system asks once for the app (its Info.plist says why), the webview
// doesn't ask again each time.
var mediaPermissions = map[application.PermissionType]application.Permission{
	application.PermissionCamera:     application.PermissionAllow,
	application.PermissionMicrophone: application.PermissionAllow,
	// The others as the system has them.
	application.PermissionGeolocation:   application.PermissionDefault,
	application.PermissionNotifications: application.PermissionDefault,
	application.PermissionClipboardRead: application.PermissionDefault,
}

// callWindow is the window a call runs in, one at a time (calls.Window).
// While it is open it stays on top, can't be minimized nor hidden (WebKit
// would nearly stop the call: ⌘M makes it small instead), and the Mac
// doesn't go to sleep.
type callWindow struct {
	// app is the application, once made.
	app **application.App
	// closed tells the calls that the user closed the window.
	closed func()
	// gone closes what the window's page left open: its realtime sockets.
	gone func(name string)

	mu    sync.Mutex
	win   *application.WebviewWindow
	made  int
	small bool
	size  [2]int
	awake map[string]func()
}

// Show shows the call window, made if there is none; fresh, a new one
// replaces the one open.
func (c *callWindow) Show(fresh bool) {
	c.mu.Lock()
	if c.win != nil && fresh {
		old := c.win
		c.win = nil
		c.mu.Unlock()
		c.end(old)
		old.Close()
		c.mu.Lock()
	}
	if c.win == nil {
		c.win = c.make()
	}
	win := c.win
	c.mu.Unlock()
	win.Show()
	win.Focus()
}

// Close closes the call window: its call is over.
func (c *callWindow) Close() {
	c.mu.Lock()
	win := c.win
	c.win = nil
	c.mu.Unlock()
	if win != nil {
		c.end(win)
		win.Close()
	}
}

// make makes a call window; the caller holds mu.
func (c *callWindow) make() *application.WebviewWindow {
	c.made++
	c.small = false
	name := fmt.Sprintf("call-%d", c.made)
	win := (*c.app).Window.NewWithOptions(application.WebviewWindowOptions{
		Name:        name,
		Title:       productName,
		Width:       callWidth,
		Height:      callHeight,
		MinWidth:    callSmallWidth,
		MinHeight:   callSmallHeight,
		AlwaysOnTop: true,
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarDefault,
		},
		URL:             callWindowURL,
		Permissions:     mediaPermissions,
		DevToolsEnabled: true,
		KeyBindings: map[string]func(application.Window){
			"CmdOrCtrl+M": func(application.Window) { c.toggleSmall(name) },
		},
	})
	if c.awake == nil {
		c.awake = map[string]func(){}
	}
	c.awake[name] = keepAwake()
	win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		application.InvokeSync(func() { lockCallWindow(win.NativeWindow()) })
	})
	// Minimized anyway (Window > Minimize, a double click on the title
	// bar): back at once, made small instead.
	win.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) {
		win.UnMinimise()
		c.makeSmall(name)
	})
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		c.mu.Lock()
		current := c.win == win
		if current {
			c.win = nil
		}
		c.mu.Unlock()
		c.end(win)
		// Closed by the user: the call ends with its page.
		if current {
			c.closed()
		}
	})
	return win
}

// end lets the Mac sleep again and closes the sockets of a call window
// going away; more than once does nothing more.
func (c *callWindow) end(win *application.WebviewWindow) {
	name := win.Name()
	c.mu.Lock()
	release := c.awake[name]
	delete(c.awake, name)
	c.mu.Unlock()
	if release != nil {
		release()
	}
	c.gone(name)
}

// makeSmall makes the call window small, if it isn't.
func (c *callWindow) makeSmall(name string) {
	c.mu.Lock()
	small := c.small
	c.mu.Unlock()
	if !small {
		c.toggleSmall(name)
	}
}

// toggleSmall makes the call window small (the video only), or back to its
// size: ⌘M, since it can't be minimized.
func (c *callWindow) toggleSmall(name string) {
	c.mu.Lock()
	win := c.win
	if win == nil || win.Name() != name {
		c.mu.Unlock()
		return
	}
	small := !c.small
	c.small = small
	if small {
		w, h := win.Size()
		c.size = [2]int{w, h}
	}
	size := c.size
	c.mu.Unlock()
	if small {
		win.SetSize(callSmallWidth, callSmallHeight)
	} else {
		win.SetSize(size[0], size[1])
	}
}
