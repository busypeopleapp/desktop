// Package signin signs the app in to a workspace through the system
// browser, whatever the sign-in method (a passkey only works on the
// workspace's own address): it opens the workspace's /app/authorize page
// with a PKCE challenge (RFC 7636), receives the one-time code at the app's
// scheme or at a loopback server (RFC 8252), and trades it with its verifier
// at POST /sessions for the app's own long session. The same hand-off, with
// intent reauth, confirms it is the user in the browser for the app's
// session (POST /sessions/reauth): the changes to the account's security
// need a recent confirmation, and a security key or a provider can't give
// one in the app.
package signin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/instance"
)

// SchemeRedirect is where the browser hands the code to the app on its own
// scheme (busypeople://, declared in the app's bundle).
const SchemeRedirect = "busypeople://auth/callback"

// ErrCanceled is a sign-in given up: by the user, or by another one
// started for the same workspace.
var ErrCanceled = errors.New("sign-in canceled")

// ErrRefused is a code the server refused: expired (two minutes), already
// used, or not this attempt's.
var ErrRefused = errors.New("sign-in refused")

// ErrUnsupported is a server too old to hand a confirmation to the app.
var ErrUnsupported = errors.New("the server can't confirm it is the user in the browser")

// ReauthSince is the first server version that hands a confirmation to the
// app (POST /sessions/app with intent reauth).
const ReauthSince = "v1.6.0"

// Redirect is how the browser hands the code back.
type Redirect int

const (
	// ViaScheme sends it to busypeople://auth/callback, which the system
	// gives the running app (see HandleURL).
	ViaScheme Redirect = iota
	// ViaLoopback sends it to a server of the app on 127.0.0.1, for when
	// the scheme is not registered (a development build).
	ViaLoopback
)

// intent is what a hand-off's code is for.
type intent string

const (
	intentSignIn intent = "signin"
	intentReauth intent = "reauth"
)

// Flows runs the sign-ins: one at a time per workspace.
type Flows struct {
	client *apiclient.Clients
	open   func(address string) error

	mu       sync.Mutex
	attempts map[string]*attempt // by state
}

// New makes the sign-ins of an API client, opening the browser with open.
func New(client *apiclient.Clients, open func(address string) error) *Flows {
	return &Flows{client: client, open: open, attempts: map[string]*attempt{}}
}

// SignIn opens the browser on the workspace's sign-in page and waits for
// the code (until ctx ends), then trades it for the app's session.
func (f *Flows) SignIn(ctx context.Context, ws instance.Workspace, via Redirect) (apiclient.Session, error) {
	var s apiclient.Session
	err := f.handOff(ctx, ws, via, intentSignIn, func(code, verifier string) error {
		var err error
		s, err = f.client.Trade(ctx, ws.API, ws.ID, code, verifier)
		return err
	})
	return s, err
}

// Reauth opens the browser on the workspace's page that confirms it is the
// user, with any method the browser has, and waits for the code (until ctx
// ends), then trades it for a recent confirmation of the app's session,
// whose token is given. ErrUnsupported is a server too old to do it.
func (f *Flows) Reauth(ctx context.Context, ws instance.Workspace, via Redirect, token string) error {
	version, err := f.client.ServerVersion(ctx, ws.API)
	if err != nil {
		return err
	}
	if !apiclient.AtLeast(version, ReauthSince) {
		return ErrUnsupported
	}
	return f.handOff(ctx, ws, via, intentReauth, func(code, verifier string) error {
		return f.client.Reauth(ctx, ws.API, ws.ID, token, code, verifier)
	})
}

// HandleURL takes a URL the system gave the app (busypeople://...): the
// code of a sign-in under way. It tells whether the URL was a sign-in's.
func (f *Flows) HandleURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != SchemeRedirect {
		return false
	}
	return f.deliver(u.Query())
}

// Cancel gives up the sign-ins under way for a workspace.
func (f *Flows) Cancel(workspace string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.attempts {
		if a.workspace == workspace {
			a.cancel()
		}
	}
}

// attempt is a sign-in waiting for its code.
type attempt struct {
	workspace string
	verifier  string
	state     string
	redirect  string
	intent    intent
	codes     chan string
	canceled  chan struct{}
	once      sync.Once
	server    *http.Server
}

func (a *attempt) cancel() {
	a.once.Do(func() { close(a.canceled) })
}

// authorizeURL is the workspace's page that hands the sign-in to the app.
func (a *attempt) authorizeURL(ws instance.Workspace) string {
	sum := sha256.Sum256([]byte(a.verifier))
	u, _ := url.Parse(ws.URL)
	u = u.JoinPath("app", "authorize")
	q := url.Values{
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"redirect_uri":          {a.redirect},
		"state":                 {a.state},
	}
	if a.intent != intentSignIn {
		// Without it for a sign-in, as before: any server's page knows it.
		q.Set("intent", string(a.intent))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// start makes an attempt, cancelling the workspace's earlier one, with its
// loopback server when the code comes that way.
func (f *Flows) start(ws instance.Workspace, via Redirect, what intent) (*attempt, error) {
	f.Cancel(ws.ID)
	a := &attempt{
		workspace: ws.ID,
		intent:    what,
		verifier:  random(32), // 43 characters, as RFC 7636 asks at least
		state:     random(16),
		redirect:  SchemeRedirect,
		codes:     make(chan string, 1),
		canceled:  make(chan struct{}),
	}
	if via == ViaLoopback {
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		a.redirect = "http://" + ln.Addr().String() + "/callback"
		a.server = &http.Server{
			ReadHeaderTimeout: 5 * time.Second,
			Handler:           f.loopback(ws),
		}
		go func() { _ = a.server.Serve(ln) }()
	}
	f.mu.Lock()
	f.attempts[a.state] = a
	f.mu.Unlock()
	return a, nil
}

// handOff opens the browser on the workspace's /app/authorize page for
// what, waits for the code (until ctx ends), and hands it with its verifier
// to trade, before the attempt ends (its loopback server answers the
// browser meanwhile). A code trade's API refuses is ErrRefused. An
// instance that no longer takes this version of the app is an
// apiclient.ErrUpdateRequired, before the browser opens.
func (f *Flows) handOff(
	ctx context.Context,
	ws instance.Workspace,
	via Redirect,
	what intent,
	trade func(code, verifier string) error,
) error {
	// Told now rather than after signing in, which the trade would refuse.
	// Its minimum unread, the trade tells as well.
	if err := f.client.CheckApp(ctx, ws.API); errors.Is(err, apiclient.ErrUpdateRequired) {
		return err
	}
	a, err := f.start(ws, via, what)
	if err != nil {
		return err
	}
	defer f.end(a)

	if err = f.open(a.authorizeURL(ws)); err != nil {
		return fmt.Errorf("failed to open the browser: %w", err)
	}
	var code string
	select {
	case code = <-a.codes:
	case <-a.canceled:
		return ErrCanceled
	case <-ctx.Done():
		return ctx.Err()
	}
	err = trade(code, a.verifier)
	if errors.Is(err, apiclient.ErrUnauthorized) {
		return ErrRefused
	}
	return err
}

// end forgets an attempt and stops its loopback server.
func (f *Flows) end(a *attempt) {
	f.mu.Lock()
	delete(f.attempts, a.state)
	f.mu.Unlock()
	if a.server != nil {
		_ = a.server.Close()
	}
}

// loopback answers the browser's redirect: it takes the code, then sends
// the browser to the workspace's /app/authorized page instead of a page of
// its own, so the user ends on a page of the workspace.
func (f *Flows) loopback(ws instance.Workspace) http.Handler {
	done, _ := url.Parse(ws.URL)
	done = done.JoinPath("app", "authorized")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		if !f.deliver(r.URL.Query()) {
			http.Error(w, "This sign-in wasn't started here.", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, done.String(), http.StatusFound)
	})
}

// deliver hands a code to the attempt of its state.
func (f *Flows) deliver(q url.Values) bool {
	state, code := q.Get("state"), q.Get("code")
	if state == "" || code == "" {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for s, a := range f.attempts {
		if subtle.ConstantTimeCompare([]byte(s), []byte(state)) == 1 {
			select {
			case a.codes <- code:
			default: // a code was already received: the first one counts
			}
			return true
		}
	}
	return false
}

// random is n random bytes in unpadded base64url.
func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
