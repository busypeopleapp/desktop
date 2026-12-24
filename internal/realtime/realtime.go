// Package realtime opens the realtime sockets of the workspaces' pages (a
// Wails service): a server lets a browser's sockets come only from its
// workspaces' addresses, which the app's page (wails://) is not. Go opens
// them with the workspace's address as their Origin, and relays their
// frames to the page as events.
//
// Servers from the cli-client change on skip the Origin check for the
// tickets of a desktop session (signed in with X-BusyPeople-Client:
// desktop/<version>, as every session of the app is). The Origin is sent
// all the same: self-hosted servers from before refuse a socket without
// it, so do sessions an older build signed in without the header
// (unknown to the server), and the new servers ignore it.
//
// The socket's address holds the single-use ticket the page asked for; the
// session's token is never used here, and the address is never logged.
package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/busypeopleapp/desktop/internal/workspaces"
)

// EventOpen is sent to the page, with an Opened, when a socket opened.
const EventOpen = "realtime:open"

// EventMessage is sent to the page, with a Message, for each frame.
const EventMessage = "realtime:message"

// EventClose is sent to the page, with a Closed, when a socket closed or
// failed to open.
const EventClose = "realtime:close"

// MaxFrame is the largest frame read, in bytes.
const MaxFrame = 16 << 20

// FrameIdle and FrameActive tell a server that the user is idle on this
// computer (no input for a while, the screen locked), and back: once every
// device of theirs is idle, the server shows them away on its own.
const (
	FrameIdle   = `{"type":"presence.idle"}`
	FrameActive = `{"type":"presence.active"}`
)

// ErrNotRealtime is an address that isn't the workspace's realtime socket.
var ErrNotRealtime = errors.New("not the workspace's realtime socket")

// ErrUnknownSocket is a socket not open, or closed since.
var ErrUnknownSocket = errors.New("no such socket")

// Workspaces finds a workspace added by its id.
type Workspaces interface {
	Get(id string) (workspaces.Entry, error)
}

// Opened tells the page that its socket opened.
type Opened struct {
	ID string `json:"id"`
}

// Message is a frame of a socket, for the page.
type Message struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

// Closed tells the page that its socket closed, as a browser's WebSocket
// says it: the code (1006 when it never opened, or dropped) and reason.
type Closed struct {
	ID     string `json:"id"`
	Code   int    `json:"code"`
	Reason string `json:"reason"`
}

// Sockets is the Wails service of the pages' realtime sockets. Its methods
// are safe for concurrent use.
type Sockets struct {
	workspaces Workspaces
	emit       func(name string, data any)
	log        *slog.Logger

	ownStatus atomic.Pointer[func(workspace, status string)]
	idle      atomic.Bool

	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	conns  map[string]*socket
	wg     sync.WaitGroup
}

// New makes the service; emit sends an event to the page.
func New(list Workspaces, emit func(string, any), log *slog.Logger) *Sockets {
	ctx, cancel := context.WithCancel(context.Background())
	return &Sockets{
		workspaces: list,
		emit:       emit,
		log:        log,
		ctx:        ctx,
		cancel:     cancel,
		conns:      map[string]*socket{},
	}
}

// Open opens a workspace's realtime socket at address, under the page's
// id for it, and returns at once: EventOpen, then EventMessage for each
// frame, and EventClose at the end (or if it fails to open). The address
// must be the workspace's server's /realtime.
func (s *Sockets) Open(ctx context.Context, id, workspace, address string) error {
	e, err := s.workspaces.Get(workspace)
	if err != nil {
		return err
	}
	if err = isRealtime(e.API, address); err != nil {
		return err
	}
	sock := &socket{window: windowOf(ctx)}
	s.mu.Lock()
	if _, taken := s.conns[id]; taken || id == "" {
		s.mu.Unlock()
		return fmt.Errorf("socket %q already open", id)
	}
	s.conns[id] = sock
	s.mu.Unlock()

	s.wg.Go(func() { s.run(id, e, address, sock) })
	return nil
}

// SetIdle tells every server, on each open socket, whether the user is
// idle on this computer; a socket opened while idle tells it as it opens.
//
//wails:ignore
func (s *Sockets) SetIdle(idle bool) {
	if s.idle.Swap(idle) == idle {
		return
	}
	frame := FrameActive
	if idle {
		frame = FrameIdle
	}
	s.mu.Lock()
	socks := make([]*socket, 0, len(s.conns))
	for _, sock := range s.conns {
		socks = append(socks, sock)
	}
	s.mu.Unlock()
	for _, sock := range socks {
		s.sendPresence(sock, frame)
	}
}

// OnOwnStatus sets what is called when a workspace's server says the
// signed-in user's status changed (chosen elsewhere, or found on coming
// back online): never offline, which follows the sockets, nor an away the
// server set because the user is idle everywhere.
//
//wails:ignore
func (s *Sockets) OnOwnStatus(f func(workspace, status string)) {
	s.ownStatus.Store(&f)
}

// Send sends a frame on a socket.
func (s *Sockets) Send(id, data string) error {
	conn, err := s.conn(id)
	if err != nil {
		return err
	}
	return conn.Write(s.ctx, websocket.MessageText, []byte(data))
}

// Close closes a socket with a code and a reason, as the page's
// WebSocket.close does; EventClose follows.
func (s *Sockets) Close(id string, code int, reason string) error {
	s.mu.Lock()
	sock, ok := s.conns[id]
	s.mu.Unlock()
	if !ok {
		return nil
	}
	sock.close(websocket.StatusCode(code), reason)
	return nil
}

// CloseWindow closes the sockets a window's page opened: the window is
// gone, and its page with it, which can't close them any more.
//
//wails:ignore
func (s *Sockets) CloseWindow(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sock := range s.conns {
		if sock.window == name {
			sock.close(websocket.StatusGoingAway, "")
		}
	}
}

// ServiceShutdown closes every socket.
func (s *Sockets) ServiceShutdown() error {
	s.cancel()
	s.mu.Lock()
	for _, sock := range s.conns {
		sock.close(websocket.StatusGoingAway, "")
	}
	s.mu.Unlock()
	s.wg.Wait()
	return nil
}

// closeAbnormal is the code of a socket that closed without a close frame,
// or never opened: as a browser's WebSocket says it.
const closeAbnormal = 1006

// dialTimeout is the longest wait for a socket to open.
const dialTimeout = 30 * time.Second

// presenceAnswer is how long after a presence frame an unknown_type error
// is taken as the answer of a server from before them.
const presenceAnswer = 10 * time.Second

// ticketParam finds the ticket in an address.
var ticketParam = regexp.MustCompile(`ticket=[^&"'\s]*`)

// socket is an open socket, or one opening.
type socket struct {
	// window is the name of the window whose page opened it.
	window string

	mu      sync.Mutex
	conn    *websocket.Conn
	closing bool
	code    websocket.StatusCode
	reason  string

	// The presence frames sent whose answer may still come (an error from
	// a server from before them), until when, and whether one came.
	presenceSent  int
	presenceUntil time.Time
	noPresence    bool
}

// close closes the socket, or has it closed as soon as it opens.
func (k *socket) close(code websocket.StatusCode, reason string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closing {
		return
	}
	k.closing, k.code, k.reason = true, code, reason
	if k.conn != nil {
		go func(conn *websocket.Conn) { _ = conn.Close(code, reason) }(k.conn)
	}
}

// run opens a socket, relays its frames until it closes, then tells the
// page.
func (s *Sockets) run(id string, e workspaces.Entry, address string, sock *socket) {
	workspace, origin := e.ID, e.URL
	closed := Closed{ID: id, Code: closeAbnormal}
	defer func() {
		s.mu.Lock()
		delete(s.conns, id)
		s.mu.Unlock()
		s.log.Info("realtime socket closed", "socket", id, "workspace", workspace, "code", closed.Code)
		s.emit(EventClose, closed)
	}()

	dialCtx, cancel := context.WithTimeout(s.ctx, dialTimeout)
	// The workspace's address, which every server takes (see the package).
	conn, res, err := websocket.Dial(dialCtx, address, &websocket.DialOptions{
		HTTPHeader: map[string][]string{"Origin": {strings.TrimRight(origin, "/")}},
	})
	cancel()
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		// The address holds the ticket: never logged.
		s.log.Warn(
			"failed to open a realtime socket",
			"socket", id, "workspace", workspace, "status", statusOf(res), "error", hideTicket(err),
		)
		return
	}
	conn.SetReadLimit(MaxFrame)

	sock.mu.Lock()
	sock.conn = conn
	closing, code, reason := sock.closing, sock.code, sock.reason
	sock.mu.Unlock()
	if closing {
		_ = conn.Close(code, reason)
		closed.Code, closed.Reason = int(code), reason
		return
	}

	s.log.Info("realtime socket open", "socket", id, "workspace", workspace)
	s.emit(EventOpen, Opened{ID: id})
	if s.idle.Load() {
		s.sendPresence(sock, FrameIdle)
	}
	for {
		_, data, rerr := conn.Read(s.ctx)
		if rerr != nil {
			closed.Code, closed.Reason = closeOf(rerr, sock)
			_ = conn.CloseNow()
			return
		}
		// Not the page's: it never sent the frame refused.
		if sock.refusedPresence(data) {
			s.log.Info(
				"the server doesn't know presence frames, not sent on this socket any more",
				"socket", id, "workspace", workspace,
			)
			continue
		}
		s.emit(EventMessage, Message{ID: id, Data: string(data)})
		if f := s.ownStatus.Load(); f != nil {
			if status, ok := ownStatus(e.UserID, data); ok {
				(*f)(workspace, status)
			}
		}
	}
}

// sendPresence sends a presence frame on an open socket, unless its server
// refused one already.
func (s *Sockets) sendPresence(sock *socket, frame string) {
	sock.mu.Lock()
	conn := sock.conn
	if conn == nil || sock.closing || sock.noPresence {
		sock.mu.Unlock()
		return
	}
	now := time.Now()
	if now.After(sock.presenceUntil) {
		sock.presenceSent = 0
	}
	sock.presenceSent++
	sock.presenceUntil = now.Add(presenceAnswer)
	sock.mu.Unlock()
	_ = conn.Write(s.ctx, websocket.MessageText, []byte(frame))
}

// refusedPresence tells whether a frame is a server's refusal of a
// presence frame sent on the socket: a server from before them answers
// each with an unknown_type error (which doesn't name the frame) and keeps
// the socket open. The socket then sends none any more.
func (k *socket) refusedPresence(data []byte) bool {
	if !bytes.Contains(data, []byte("unknown_type")) {
		return false
	}
	var f struct {
		Type string `json:"type"`
		Data struct {
			Code string `json:"code"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &f) != nil || f.Type != "error" || f.Data.Code != "unknown_type" {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.presenceSent == 0 || time.Now().After(k.presenceUntil) {
		return false
	}
	k.presenceSent--
	k.noPresence = true
	return true
}

// presenceFrame is a presence frame of the server: {type, data}.
type presenceFrame struct {
	Type string `json:"type"`
	Data struct {
		User   string `json:"user"`
		Status string `json:"status"`
		Auto   bool   `json:"auto"`
	} `json:"data"`
}

// ownStatus reads the user's own status in a presence frame; not offline,
// nor an away the server set on its own.
func ownStatus(user string, data []byte) (string, bool) {
	if user == "" || !bytes.Contains(data, []byte(`"presence"`)) {
		return "", false
	}
	var f presenceFrame
	if json.Unmarshal(data, &f) != nil || f.Type != "presence" || f.Data.User != user {
		return "", false
	}
	if f.Data.Status == "" || f.Data.Status == "offline" || f.Data.Auto {
		return "", false
	}
	return f.Data.Status, true
}

// conn returns an open socket's connection.
func (s *Sockets) conn(id string) (*websocket.Conn, error) {
	s.mu.Lock()
	sock, ok := s.conns[id]
	s.mu.Unlock()
	if !ok {
		return nil, ErrUnknownSocket
	}
	sock.mu.Lock()
	defer sock.mu.Unlock()
	if sock.conn == nil || sock.closing {
		return nil, ErrUnknownSocket
	}
	return sock.conn, nil
}

// closeOf is the code and reason a socket closed with: the server's, the
// page's when it closed it, or 1006.
func closeOf(err error, sock *socket) (int, string) {
	if ce, ok := errors.AsType[websocket.CloseError](err); ok {
		return int(ce.Code), ce.Reason
	}
	sock.mu.Lock()
	defer sock.mu.Unlock()
	if sock.closing {
		return int(sock.code), sock.reason
	}
	return closeAbnormal, ""
}

// isRealtime checks that address is the realtime socket of the server at
// api: same host, ws or wss as its http or https, at its /realtime.
func isRealtime(api, address string) error {
	a, err := url.Parse(api)
	if err != nil {
		return err
	}
	u, err := url.Parse(address)
	if err != nil {
		return ErrNotRealtime
	}
	scheme := map[string]string{"https": "wss", "http": "ws"}[a.Scheme]
	path := strings.TrimRight(a.Path, "/") + "/realtime"
	if scheme == "" || u.Scheme != scheme || u.Host != a.Host || u.Path != path || u.User != nil {
		return ErrNotRealtime
	}
	return nil
}

// hideTicket is an error's text without the ticket its address holds.
func hideTicket(err error) string {
	return ticketParam.ReplaceAllString(err.Error(), "ticket=…")
}

// statusOf is a failed opening's HTTP status, 0 without an answer.
func statusOf(res *http.Response) int {
	if res == nil {
		return 0
	}
	return res.StatusCode
}

// windowOf names the window whose page made a call; empty when unknown.
func windowOf(ctx context.Context) string {
	if w, ok := ctx.Value(application.WindowKey).(application.Window); ok && w != nil {
		return w.Name()
	}
	return ""
}
