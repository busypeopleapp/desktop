// Package shell is what the app's page calls in Go (a Wails service): the
// workspaces added, signing in to them through the browser, and the API
// requests of their pages, sent with a session the page never sees. It
// also keeps the sessions alive: each refresh restarts their full length.
// It tells the page when a workspace's instance no longer takes this
// version of the app, which must then be updated.
package shell

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/instance"
	"github.com/busypeopleapp/desktop/internal/keychain"
	"github.com/busypeopleapp/desktop/internal/proxy"
	"github.com/busypeopleapp/desktop/internal/signin"
	"github.com/busypeopleapp/desktop/internal/workspaces"
)

// EventSignedOut is sent to the page, with the workspace's id, when its
// session ended: refused by the server (expired, revoked elsewhere,
// password changed...) or signed out here.
const EventSignedOut = "workspace:signed-out"

// EventSession is sent to the page, with the workspace's id, when the app
// holds a new session for it: signed in, or refreshed.
const EventSession = "workspace:session"

// EventChanged is sent to the page when the list of workspaces changed.
const EventChanged = "workspaces:changed"

// MaxInitials is how many characters a workspace's initials have at most.
const MaxInitials = 3

// ErrInvalidLook is initials longer than MaxInitials, or a color not
// written #RRGGBB.
var ErrInvalidLook = errors.New("invalid initials or color")

// presencePath is where a page sets the user's status.
const presencePath = "/realtime/presence"

// ReauthTimeout is how long a confirmation in the browser may take: the
// user may sign in at a provider meanwhile.
const ReauthTimeout = 10 * time.Minute

// RefreshEvery is how often the sessions are refreshed while the app runs,
// besides at its start. A session lasts 31 days by default from its last
// refresh, so a day keeps it alive with a wide margin.
const RefreshEvery = 24 * time.Hour

// Keychain keeps the sessions' tokens, by workspace id.
type Keychain interface {
	Get(workspace string) (string, error)
	Set(workspace, token string) error
	Delete(workspace string) error
}

// Shell is the Wails service of the app's page.
type Shell struct {
	api      *apiclient.Clients
	proxy    *proxy.Proxy
	flows    *signin.Flows
	registry *workspaces.Registry
	keys     Keychain
	via      signin.Redirect
	emit     func(name string, data any)
	log      *slog.Logger

	stop     context.CancelFunc
	stopped  sync.WaitGroup
	refreshM sync.Mutex
	chosen   atomic.Pointer[func(context.Context, apiclient.Status) error]

	outdatedM sync.Mutex
	outdated  map[string]string // the minimum version, by workspace id
}

// New makes the service. via is how the browser hands sign-in codes back;
// emit sends an event to the page.
func New(
	clients *apiclient.Clients,
	prox *proxy.Proxy,
	flows *signin.Flows,
	registry *workspaces.Registry,
	keys Keychain,
	via signin.Redirect,
	emit func(string, any),
	log *slog.Logger,
) *Shell {
	return &Shell{
		api:      clients,
		proxy:    prox,
		flows:    flows,
		registry: registry,
		keys:     keys,
		via:      via,
		emit:     emit,
		log:      log,
		outdated: map[string]string{},
	}
}

// Workspace is a workspace as the page sees it: no token.
type Workspace struct {
	workspaces.Entry

	// SignedIn tells that the app holds a session for it.
	SignedIn bool `json:"signedIn"`
	// UpdateRequired tells that its instance no longer takes this version
	// of the app: the oldest version it takes, or "unknown" when it
	// didn't say; empty while it takes this one.
	UpdateRequired string `json:"updateRequired,omitempty"`
}

// Workspaces lists the workspaces added, in order.
func (s *Shell) Workspaces() []Workspace {
	entries := s.registry.List()
	out := make([]Workspace, len(entries))
	for i, e := range entries {
		_, err := s.keys.Get(e.ID)
		out[i] = Workspace{Entry: e, SignedIn: err == nil, UpdateRequired: s.updateRequired(e.ID)}
	}
	return out
}

// Add finds the workspace at an address and signs in to it through the
// browser; it returns once signed in (or failed, or canceled).
func (s *Shell) Add(ctx context.Context, address string) (Workspace, error) {
	ws, err := instance.Find(ctx, s.api, address)
	if err != nil {
		return Workspace{}, err
	}
	return s.signIn(ctx, ws)
}

// SignIn signs in again to a workspace already added.
func (s *Shell) SignIn(ctx context.Context, id string) (Workspace, error) {
	e, err := s.registry.Get(id)
	if err != nil {
		return Workspace{}, err
	}
	return s.signIn(ctx, e.Workspace)
}

// Reauth confirms it is the user in the browser, with any method it has (a
// security key, a passkey, a provider…), for the workspace's session: it
// then counts as a recent sign-in, which changes to the account's security
// need. It returns once confirmed (or failed, canceled, or after
// ReauthTimeout); signin.ErrUnsupported is a server too old to do it.
func (s *Shell) Reauth(ctx context.Context, id string) error {
	e, err := s.registry.Get(id)
	if err != nil {
		return err
	}
	token, err := s.keys.Get(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, ReauthTimeout)
	defer cancel()
	err = s.flows.Reauth(ctx, e.Workspace, s.via, token)
	s.sawUpdate(id, err)
	if err != nil {
		s.log.InfoContext(ctx, "confirmation in the browser failed", "workspace", id, "error", err)
		return err
	}
	s.log.InfoContext(ctx, "confirmed in the browser", "workspace", id)
	s.emit(EventSession, id)
	return nil
}

// CancelSignIn gives up a sign-in under way for a workspace.
func (s *Shell) CancelSignIn(id string) {
	s.flows.Cancel(id)
}

// SignOut ends the workspace's session (at the server too, when it
// answers) and keeps the workspace in the list.
func (s *Shell) SignOut(ctx context.Context, id string) error {
	e, err := s.registry.Get(id)
	if err != nil {
		return err
	}
	if token, kerr := s.keys.Get(id); kerr == nil {
		if serr := s.api.SignOut(ctx, e.API, e.ID, token); serr != nil && !errors.Is(serr, apiclient.ErrUnauthorized) {
			s.log.WarnContext(ctx, "failed to end the session at the server", "workspace", id, "error", serr)
		}
	}
	if err = s.keys.Delete(id); err != nil {
		return err
	}
	s.emit(EventSignedOut, id)
	s.emit(EventChanged, nil)
	return nil
}

// Remove signs out of a workspace and takes it out of the list.
func (s *Shell) Remove(ctx context.Context, id string) error {
	if err := s.SignOut(ctx, id); err != nil && !errors.Is(err, workspaces.ErrNotFound) {
		return err
	}
	if err := s.registry.Remove(id); err != nil {
		return err
	}
	s.emit(EventChanged, nil)
	return nil
}

// Customize sets the initials and color the rail shows for a workspace;
// empty for its name's initials and no color.
func (s *Shell) Customize(id, initials, color string) error {
	initials = strings.TrimSpace(initials)
	color = strings.ToUpper(strings.TrimSpace(color))
	if utf8.RuneCountInString(initials) > MaxInitials || (color != "" && !hexColor.MatchString(color)) {
		return ErrInvalidLook
	}
	if err := s.registry.Customize(id, initials, color); err != nil {
		return err
	}
	s.emit(EventChanged, nil)
	return nil
}

// Move puts a workspace at index to of the list (0 first).
func (s *Shell) Move(id string, to int) error {
	if err := s.registry.Move(id, to); err != nil {
		return err
	}
	s.emit(EventChanged, nil)
	return nil
}

// Request sends a request of a workspace's page to its API with the
// workspace's session. A 401 ends the session here, as the server did. A
// status the page chooses goes to OnStatusChosen's function instead, which
// sets it in every workspace.
func (s *Shell) Request(ctx context.Context, id string, req proxy.Request) (proxy.Response, error) {
	if res, ok, err := s.statusChosen(ctx, req); ok {
		return res, err
	}
	e, err := s.registry.Get(id)
	if err != nil {
		return proxy.Response{}, err
	}
	token, err := s.keys.Get(id)
	if err != nil && !errors.Is(err, keychain.ErrNotFound) {
		return proxy.Response{}, err
	}
	res, err := s.proxy.Do(ctx, proxy.Target{API: e.API, Workspace: e.ID, Token: token}, req)
	if err != nil {
		return proxy.Response{}, err
	}
	if res.Status == 401 && token != "" {
		s.ended(ctx, id)
	}
	if res.Status < http.StatusInternalServerError {
		s.sawUpdate(id, apiclient.UpdateRequired(res.Status, res.Body))
	}
	return res, nil
}

// OnStatusChosen gives the function that sets a status a page chose: the
// user's status is the app's, for every workspace.
//
//wails:ignore
func (s *Shell) OnStatusChosen(f func(ctx context.Context, status apiclient.Status) error) {
	s.chosen.Store(&f)
}

// Refresh refreshes a workspace's session now, at its page's request. A
// session the server refuses ends here.
func (s *Shell) Refresh(ctx context.Context, id string) error {
	s.refreshM.Lock()
	defer s.refreshM.Unlock()
	e, err := s.registry.Get(id)
	if err != nil {
		return err
	}
	return s.refresh(ctx, e)
}

// Expire forgets a workspace's session without asking the server: its page
// saw the server refuse it.
func (s *Shell) Expire(ctx context.Context, id string) {
	if _, err := s.keys.Get(id); err != nil {
		return
	}
	s.ended(ctx, id)
}

// SetStatus sets the status the user chose in every workspace signed in;
// it returns the first failure, having tried them all.
//
//wails:ignore
func (s *Shell) SetStatus(ctx context.Context, status apiclient.Status) error {
	var first error
	for _, e := range s.registry.List() {
		token, err := s.keys.Get(e.ID)
		if err != nil {
			continue
		}
		err = s.api.SetStatus(ctx, e.API, e.ID, token, status)
		s.sawUpdate(e.ID, err)
		if errors.Is(err, apiclient.ErrUnauthorized) {
			s.ended(ctx, e.ID)
			continue
		}
		if errors.Is(err, apiclient.ErrUpdateRequired) {
			// Its page tells the user to update the app.
			continue
		}
		if err != nil {
			s.log.WarnContext(ctx, "failed to set the status", "workspace", e.ID, "error", err)
			if first == nil {
				first = err
			}
			continue
		}
		s.log.InfoContext(ctx, "status set", "workspace", e.ID, "api", e.API, "status", status)
	}
	return first
}

// Start refreshes the sessions now, then every RefreshEvery, until Stop.
//
//wails:ignore
func (s *Shell) Start(ctx context.Context) error {
	ctx, s.stop = context.WithCancel(context.WithoutCancel(ctx))
	s.stopped.Go(func() {
		s.RefreshAll(ctx)
		t := time.NewTicker(RefreshEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.RefreshAll(ctx)
			}
		}
	})
	return nil
}

// Stop stops the refreshes and waits for the one under way.
//
//wails:ignore
func (s *Shell) Stop() error {
	if s.stop != nil {
		s.stop()
	}
	s.stopped.Wait()
	return nil
}

// RefreshAll refreshes every workspace's session: at the app's start, on
// wake, and every RefreshEvery. A session the server refuses ends here.
//
//wails:ignore
func (s *Shell) RefreshAll(ctx context.Context) {
	s.refreshM.Lock()
	defer s.refreshM.Unlock()
	for _, e := range s.registry.List() {
		err := s.refresh(ctx, e)
		if err != nil && !errors.Is(err, keychain.ErrNotFound) && !errors.Is(err, apiclient.ErrUnauthorized) &&
			!errors.Is(err, apiclient.ErrUpdateRequired) {
			// Offline, or the server down: the next refresh tries again.
			s.log.InfoContext(ctx, "failed to refresh a session", "workspace", e.ID, "error", err)
		}
	}
}

// hexColor is a color written #RRGGBB.
var hexColor = regexp.MustCompile(`^#[0-9A-F]{6}$`)

// statusChosen hands a status the page chose (PUT /realtime/presence) to
// OnStatusChosen's function, which answers for the server; ok is false for
// any other request, or one it can't read (the server judges it).
func (s *Shell) statusChosen(ctx context.Context, req proxy.Request) (proxy.Response, bool, error) {
	f := s.chosen.Load()
	path, _, _ := strings.Cut(req.Path, "?")
	if f == nil || req.Method != http.MethodPut || path != presencePath {
		return proxy.Response{}, false, nil
	}
	status, known := chosenStatus(req.Body)
	if !known {
		return proxy.Response{}, false, nil
	}
	if err := (*f)(ctx, status); err != nil {
		return proxy.Response{}, true, err
	}
	return proxy.Response{Status: http.StatusNoContent, Headers: map[string]string{}}, true, nil
}

// chosenStatus reads the status of a PUT /realtime/presence's body; known
// is false when it isn't one the app knows.
func chosenStatus(raw []byte) (apiclient.Status, bool) {
	var body struct {
		Status apiclient.Status `json:"status"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return "", false
	}
	switch body.Status {
	case apiclient.StatusOnline, apiclient.StatusAway, apiclient.StatusDND:
		return body.Status, true
	default:
		return "", false
	}
}

// signIn signs in to a workspace through the browser, then keeps its
// session and adds it to the list (or updates it).
func (s *Shell) signIn(ctx context.Context, ws instance.Workspace) (Workspace, error) {
	session, err := s.flows.SignIn(ctx, ws, s.via)
	if err != nil {
		return Workspace{}, err
	}
	if err = s.keys.Set(ws.ID, session.Token); err != nil {
		return Workspace{}, fmt.Errorf("failed to keep the session: %w", err)
	}
	e := workspaces.Entry{Workspace: ws, UserID: session.User.ID, Email: session.User.Email}
	if err = s.registry.Put(e); err != nil {
		return Workspace{}, err
	}
	s.emit(EventSession, ws.ID)
	s.emit(EventChanged, nil)
	return Workspace{Entry: e, SignedIn: true}, nil
}

// refresh refreshes a workspace's session; the caller holds refreshM. A
// session the server refuses ends here.
func (s *Shell) refresh(ctx context.Context, e workspaces.Entry) error {
	token, err := s.keys.Get(e.ID)
	if err != nil {
		return err
	}
	fresh, err := s.api.Refresh(ctx, e.API, e.ID, token)
	s.sawUpdate(e.ID, err)
	if errors.Is(err, apiclient.ErrUnauthorized) {
		s.ended(ctx, e.ID)
	}
	if err != nil {
		return err
	}
	if err = s.keys.Set(e.ID, fresh.Token); err != nil {
		return fmt.Errorf("failed to keep a refreshed session: %w", err)
	}
	s.emit(EventSession, e.ID)
	return nil
}

// ended forgets a session the server refused.
func (s *Shell) ended(ctx context.Context, id string) {
	if err := s.keys.Delete(id); err != nil {
		s.log.ErrorContext(ctx, "failed to forget an ended session", "workspace", id, "error", err)
	}
	s.emit(EventSignedOut, id)
	s.emit(EventChanged, nil)
}

// unknownVersion is Workspace.UpdateRequired when the instance didn't say
// which version it takes.
const unknownVersion = "unknown"

// updateRequired is the oldest version of the app a workspace's instance
// takes, once it refused this one; empty while it takes it.
func (s *Shell) updateRequired(id string) string {
	s.outdatedM.Lock()
	defer s.outdatedM.Unlock()
	return s.outdated[id]
}

// sawUpdate keeps what a call to a workspace's API tells of the app's
// version: refused (an apiclient.ErrUpdateRequired) or taken (any answer of
// the API). It tells the page when that changes. A call that got no answer
// tells nothing.
func (s *Shell) sawUpdate(id string, err error) {
	var refused *apiclient.UpdateRequiredError
	minimum := ""
	switch {
	case errors.As(err, &refused):
		minimum = cmp.Or(refused.MinVersion, unknownVersion)
	case err != nil && !apiclient.Answered(err):
		return
	}
	s.outdatedM.Lock()
	before := s.outdated[id]
	if minimum == "" {
		delete(s.outdated, id)
	} else {
		s.outdated[id] = minimum
	}
	s.outdatedM.Unlock()
	if before == minimum {
		return
	}
	if minimum != "" {
		s.log.Warn("the instance no longer takes this version of the app", "workspace", id, "minimum", minimum)
	} else {
		s.log.Info("the instance takes this version of the app again", "workspace", id)
	}
	s.emit(EventChanged, nil)
}
