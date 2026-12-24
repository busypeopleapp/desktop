// Package media is what the page asks Go about the system's media: whether
// the system lets the app use the camera, the microphone and the screen
// (macOS asks once, then keeps the answer in its Privacy & Security
// settings), and opening those settings. Web's pages stay silent when a
// capture is refused: the page explains it with what this service tells.
//
// It also lets the pages share a screen: WebKit asks the app before a page
// captures the screen, through a private delegate method Wails doesn't
// answer, which WebKit takes as a refusal. Started, the service answers it
// on macOS, letting the user pick a screen in WebKit's own prompt.
package media

import (
	"context"
	"errors"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Kind is what the page captures.
type Kind string

// The kinds of capture.
const (
	KindCamera     Kind = "camera"
	KindMicrophone Kind = "microphone"
	KindScreen     Kind = "screen"
)

// Access is what the system lets the app do for a kind of capture.
type Access string

// The system's answers. Unknown is a system that doesn't tell (Windows and
// Linux: the webview asks itself), or a kind that isn't one.
const (
	AccessGranted       Access = "granted"
	AccessDenied        Access = "denied"
	AccessRestricted    Access = "restricted"
	AccessNotDetermined Access = "notDetermined"
	AccessUnknown       Access = "unknown"
)

// ErrUnsupported is a system whose settings the app can't open.
var ErrUnsupported = errors.New("the system's privacy settings can't be opened here")

// ErrInvalidKind is a kind of capture that isn't one.
var ErrInvalidKind = errors.New("invalid kind of capture")

// System is the system's side: what it lets the app capture, its settings,
// and WebKit's question before a screen is captured.
type System interface {
	Access(kind Kind) Access
	OpenSettings(kind Kind) error
	// AnswerScreenCapture lets the pages ask to capture a screen; false
	// when it couldn't (another webview than Wails').
	AnswerScreenCapture() bool
}

// Options are what the service is made with.
type Options struct {
	// System is the system's side; the running system's when nil.
	System System
	Log    *slog.Logger
}

// Media is the Wails service of the system's media.
type Media struct {
	system System
	log    *slog.Logger
}

// New makes the service.
func New(o Options) *Media {
	if o.System == nil {
		o.System = platform{}
	}
	return &Media{system: o.System, log: o.Log}
}

// Access tells what the system lets the app do for a kind of capture.
func (m *Media) Access(kind Kind) Access {
	if !valid(kind) {
		return AccessUnknown
	}
	return m.system.Access(kind)
}

// OpenSettings opens the system's privacy settings for a kind of capture,
// where the user lets BusyPeople use it.
func (m *Media) OpenSettings(kind Kind) error {
	if !valid(kind) {
		return ErrInvalidKind
	}
	err := m.system.OpenSettings(kind)
	if err != nil {
		m.log.Warn("failed to open the privacy settings", "kind", kind, "error", err)
	}
	return err
}

// ServiceStartup lets the pages share a screen.
func (m *Media) ServiceStartup(context.Context, application.ServiceOptions) error {
	if !m.system.AnswerScreenCapture() {
		m.log.Warn("screen sharing can't be offered: the webview's delegate wasn't found")
	}
	return nil
}

// valid tells whether a kind of capture is one.
func valid(kind Kind) bool {
	switch kind {
	case KindCamera, KindMicrophone, KindScreen:
		return true
	default:
		return false
	}
}
