// Package calls runs the workspaces' calls in a window of their own (a
// Wails service), as web's pages ask through their platform's openCall: the
// main window stays free, and the call keeps its pace when the main window
// is hidden or minimized (WebKit slows a page by its own window).
//
// One call at a time: a call asked while another runs replaces it, its
// window made again (its page gone, the call it ran ends with it).
package calls

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
)

// ErrNoCall is a call window asking for its call when none was asked.
var ErrNoCall = errors.New("no call to run")

// ErrInvalidCall is a call that isn't web's IPlatformCall, or a workspace
// or page that can't be one.
var ErrInvalidCall = errors.New("invalid call")

// Request is the call the call window runs: the workspace's id, and web's
// IPlatformCall as the page gave it (JSON: a chat's call, an event's, or the
// one ringing to answer), which only the call window's page reads.
type Request struct {
	Workspace string `json:"workspace"`
	Call      string `json:"call"`
}

// Window is the call window, as the app makes it.
type Window interface {
	// Show shows the call window, made if there is none; fresh, the one
	// open is closed first, and a new one made (a new page).
	Show(fresh bool)
	// Close closes the call window, if one is open.
	Close()
}

// Calls is the Wails service of the call window. Its methods are safe for
// concurrent use.
type Calls struct {
	window   Window
	openPage func(workspace, path string)
	ring     func()
	log      *slog.Logger

	mu      sync.Mutex
	current *Request
	key     string
}

// New makes the service: openPage opens a page of a workspace in the main
// window (a link followed in the call window); ring brings the main window
// forward if it is hidden or minimized (a call ringing there).
func New(window Window, openPage func(workspace, path string), ring func(), log *slog.Logger) *Calls {
	return &Calls{window: window, openPage: openPage, ring: ring, log: log}
}

// Open runs a call in the call window: web's pages call it (their
// platform's openCall) instead of running it themselves. The call already
// running there brings its window to the front; another one replaces it.
func (c *Calls) Open(workspace, call string) error {
	key, ok := keyOf(call)
	if workspace == "" || !ok {
		return ErrInvalidCall
	}
	req := Request{Workspace: workspace, Call: call}
	c.mu.Lock()
	// The same call, however asked (joined, answered): it goes on.
	same := c.current != nil && c.current.Workspace == workspace && c.key == key
	if !same {
		c.current, c.key = &req, key
	}
	c.mu.Unlock()
	c.log.Info("call opened", "workspace", workspace, "again", same)
	c.window.Show(!same)
	return nil
}

// Ring tells that a call rings for the user in the main window's page (web's
// platform ringing, a chat's call): the main window comes forward if it is
// hidden or minimized, so its incoming-call dialog is seen.
func (c *Calls) Ring(workspace, chat, call string) error {
	if workspace == "" || chat == "" || call == "" {
		return ErrInvalidCall
	}
	c.log.Info("call ringing", "workspace", workspace, "chat", chat, "call", call)
	c.ring()
	return nil
}

// Request is the call the call window's page runs.
func (c *Calls) Request() (Request, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == nil {
		return Request{}, ErrNoCall
	}
	return *c.current, nil
}

// Ended closes the call window: its page says the call is over (left,
// ended, or given up before it started).
func (c *Calls) Ended() {
	c.mu.Lock()
	c.current = nil
	c.mu.Unlock()
	c.log.Info("call ended")
	c.window.Close()
}

// OpenPage opens a page of the call's workspace in the main window: a link
// followed in the call window. Only a path of the workspace (one "/").
func (c *Calls) OpenPage(path string) error {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return ErrInvalidCall
	}
	c.mu.Lock()
	current := c.current
	c.mu.Unlock()
	if current == nil {
		return ErrNoCall
	}
	c.openPage(current.Workspace, path)
	return nil
}

// Closed forgets the call: its window was closed (by the user, or the app
// quitting), which ends it.
//
//wails:ignore
func (c *Calls) Closed() {
	c.mu.Lock()
	c.current = nil
	c.mu.Unlock()
}

// keyOf names the call a request is about, however asked: its chat, or
// its event (and occurrence, for a series).
func keyOf(raw string) (string, bool) {
	var c struct {
		Chat  string `json:"chat"`
		Event *struct {
			Event      string `json:"event"`
			Occurrence string `json:"occurrence"`
		} `json:"event"`
	}
	if json.Unmarshal([]byte(raw), &c) != nil {
		return "", false
	}
	switch {
	case c.Chat != "":
		return "chat " + c.Chat, true
	case c.Event != nil && c.Event.Event != "":
		return "event " + c.Event.Event + " " + c.Event.Occurrence, true
	default:
		return "", false
	}
}
