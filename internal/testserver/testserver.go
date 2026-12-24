// Package testserver fakes a BusyPeople instance for the tests: the web
// app's configuration on its workspaces' addresses, and the API's routes the
// app uses. Every host goes to one test server, so the workspaces' real
// subdomains can be used.
package testserver

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Fixed values of the fake instance.
const (
	AppDomain   = "example.test"
	APIHost     = "api.example.test"
	WorkspaceID = "019e06b5-c039-7d20-b172-7efe683205ba"
	Slug        = "acme"
	Name        = "Acme"
	UserID      = "019e06b5-0000-7000-8000-000000000001"
	SessionID   = "019e06b5-0000-7000-8000-000000000002"
	Email       = "ada@example.test"
)

// DevVersion is the version a server that is not a release tells, which
// every client accepts.
const DevVersion = "0.0.0"

// pathSessions is the API's sessions route.
const pathSessions = "/sessions"

// refused is the API's answer to a bad session or code.
var refused = apiError("BadAuthentication")

// Server is a fake instance.
type Server struct {
	*httptest.Server

	mu       sync.Mutex
	codes    map[string]code // by code
	reauths  []string        // the tokens confirmed (POST /sessions/reauth), in order
	tokens   map[string]bool // valid tokens
	next     int
	version  string
	config   *string // the web's configuration; nil: the default
	minimum  string  // the oldest desktop app taken; "" for none
	status   string
	Requests []*http.Request // the API's requests, in order
}

// Status is the status the user set last (PUT /realtime/presence), "" if
// none.
func (s *Server) Status() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// New starts a fake instance, stopped at the test's end.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{codes: map[string]code{}, tokens: map[string]bool{}, version: DevVersion}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Client is an HTTP client that sends every host to the fake instance.
func (s *Server) Client() *http.Client {
	addr := s.Listener.Addr().String()
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // the test server's own certificate
	}}
}

// WorkspaceURL is the fake workspace's address.
func WorkspaceURL() string {
	return "https://" + Slug + "." + AppDomain
}

// AddCode makes a sign-in code bound to a PKCE challenge, as POST
// /sessions/app does.
func (s *Server) AddCode(c, challenge string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[c] = code{challenge: challenge}
}

// AddReauthCode makes a code that confirms it is the user, bound to a PKCE
// challenge, as POST /sessions/app with intent reauth does.
func (s *Server) AddReauthCode(c, challenge string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[c] = code{challenge: challenge, reauth: true}
}

// Reauths are the tokens of the sessions confirmed with a code (POST
// /sessions/reauth), in order.
func (s *Server) Reauths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.reauths...)
}

// AddToken makes a valid session token.
func (s *Server) AddToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[token] = true
}

// RevokeToken ends a session, as signing out elsewhere does.
func (s *Server) RevokeToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, token)
}

// SetVersion sets the version the server tells (GET /monitoring/version),
// DevVersion by default.
func (s *Server) SetVersion(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.version = v
}

// SetMinVersion sets the oldest version of the desktop app the instance
// takes (app_min_versions), "" for none. An older app, as its
// X-BusyPeople-Client names it, is answered 426 AppUpdateRequired, but on
// GET /monitoring/version, GET /settings/public and DELETE /sessions. The
// versions compare as major.minor.patch.
func (s *Server) SetMinVersion(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.minimum = v
}

// SetConfig sets what the workspaces' addresses answer at
// /.well-known/busypeople.json, as it is; "" answers 404. By default, the
// instance's own (API at APIHost, AppDomain).
func (s *Server) SetConfig(doc string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = &doc
}

// Challenge is the S256 PKCE challenge of a verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.Host)
	if host != APIHost {
		s.serveWeb(w, r, host)
		return
	}
	s.mu.Lock()
	s.Requests = append(s.Requests, r.Clone(context.Background()))
	minimum := s.minimum
	s.mu.Unlock()
	if refuseApp(w, r, minimum) {
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/monitoring/version":
		s.mu.Lock()
		version := s.version
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"version": version})
	case r.Method == http.MethodGet && r.URL.Path == "/settings/public":
		publicSettings(w, minimum)
	case r.Method == http.MethodGet && r.URL.Path == "/workspaces/by_slug/"+Slug:
		writeJSON(w, http.StatusOK, map[string]string{"id": WorkspaceID, "slug": Slug, "name": Name})
	case r.Method == http.MethodPost && r.URL.Path == pathSessions:
		s.trade(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/sessions/reauth":
		s.reauth(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/sessions/refresh":
		if s.authorized(r) == "" {
			writeJSON(w, http.StatusUnauthorized, refused)
			return
		}
		writeJSON(w, http.StatusCreated, s.session())
	case r.Method == http.MethodGet && r.URL.Path == pathSessions:
		if s.authorized(r) == "" {
			writeJSON(w, http.StatusUnauthorized, refused)
			return
		}
		writeJSON(w, http.StatusOK, s.session())
	case r.Method == http.MethodPut && r.URL.Path == "/realtime/presence":
		s.setStatus(w, r)
	case r.Method == http.MethodDelete && r.URL.Path == pathSessions:
		if token := s.authorized(r); token != "" {
			s.RevokeToken(token)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(w, http.StatusNotFound, apiError("NotFound"))
	}
}

// serveWeb serves the web app's configuration as its image does, on the
// workspaces' addresses, and a page elsewhere.
func (s *Server) serveWeb(w http.ResponseWriter, r *http.Request, host string) {
	if !strings.HasSuffix(host, "."+AppDomain) || r.URL.Path != "/.well-known/busypeople.json" {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, "<!doctype html><title>BusyPeople</title>")
		return
	}
	doc := fmt.Sprintf(`{"api_url":"https://%s","app_domain":"%s","version":"v1.9.0"}`, APIHost, AppDomain)
	s.mu.Lock()
	if s.config != nil {
		doc = *s.config
	}
	s.mu.Unlock()
	if doc == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprint(w, doc)
}

// code is a one-time code of POST /sessions/app.
type code struct {
	challenge string
	reauth    bool // intent reauth: for POST /sessions/reauth only
}

// setStatus answers PUT /realtime/presence: the user's status.
func (s *Server) setStatus(w http.ResponseWriter, r *http.Request) {
	if s.authorized(r) == "" {
		writeJSON(w, http.StatusUnauthorized, refused)
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError("BadRequest"))
		return
	}
	s.mu.Lock()
	s.status = body.Status
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) trade(w http.ResponseWriter, r *http.Request) {
	if !s.use(r, false) {
		writeJSON(w, http.StatusUnauthorized, refused)
		return
	}
	writeJSON(w, http.StatusCreated, s.session())
}

// reauth confirms the session with a code of intent reauth.
func (s *Server) reauth(w http.ResponseWriter, r *http.Request) {
	token := s.authorized(r)
	if token == "" || !s.use(r, true) {
		writeJSON(w, http.StatusUnauthorized, refused)
		return
	}
	s.mu.Lock()
	s.reauths = append(s.reauths, token)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.session())
}

// use uses up the request's code (once, even refused), and tells whether it
// was a valid one of the intent, for its verifier, in the workspace.
func (s *Server) use(r *http.Request, reauth bool) bool {
	var in struct {
		Code     string `json:"code"`
		Verifier string `json:"code_verifier"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	c, ok := s.codes[in.Code]
	delete(s.codes, in.Code)
	s.mu.Unlock()
	return ok && c.reauth == reauth && Challenge(in.Verifier) == c.challenge &&
		r.Header.Get("X-Busypeople-Workspace") == WorkspaceID
}

// session opens a new session: a new valid token.
func (s *Server) session() map[string]any {
	s.mu.Lock()
	s.next++
	token := fmt.Sprintf("token-%d", s.next)
	s.tokens[token] = true
	s.mu.Unlock()
	return map[string]any{
		"session": map[string]any{
			"id": SessionID, "token": token, "expire": "2027-01-19T08:00:00Z", "method": "password", "mfa": false,
		},
		"user": map[string]any{"id": UserID, "email": Email},
	}
}

// authorized is the request's token when the server holds it valid.
func (s *Server) authorized(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ok || !s.tokens[token] {
		return ""
	}
	return token
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// apiError is the API's answer to a failure of a type.
func apiError(kind string) map[string]string {
	return map[string]string{"type": kind}
}

// refuseApp answers 426 AppUpdateRequired to a desktop app older than
// minimum, but on the routes it still calls; it tells whether it did.
func refuseApp(w http.ResponseWriter, r *http.Request, minimum string) bool {
	if minimum == "" || anyAppVersion(r) || !older(r.Header.Get("X-Busypeople-Client"), minimum) {
		return false
	}
	writeJSON(w, http.StatusUpgradeRequired, map[string]any{
		"type": "AppUpdateRequired",
		"data": map[string]string{"app_kind": "desktop", "min_version": minimum},
	})
	return true
}

// publicSettings answers GET /settings/public, with the desktop app's
// minimum version if any.
func publicSettings(w http.ResponseWriter, minimum string) {
	mins := map[string]string{}
	if minimum != "" {
		mins["desktop"] = minimum
	}
	writeJSON(w, http.StatusOK, map[string]any{"list": []any{}, "app_min_versions": mins})
}

// anyAppVersion tells the routes an app older than the minimum still calls.
func anyAppVersion(r *http.Request) bool {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/monitoring/version",
		r.Method == http.MethodGet && r.URL.Path == "/settings/public",
		r.Method == http.MethodDelete && r.URL.Path == pathSessions:
		return true
	default:
		return false
	}
}

// older tells whether a desktop app (desktop/1.2.3) is older than minimum
// (1.2.3); any other client, or a version that isn't one, is not.
func older(client, minimum string) bool {
	version, ok := strings.CutPrefix(client, "desktop/")
	if !ok {
		return false
	}
	v, ok := numbers(version)
	if !ok {
		return false
	}
	m, _ := numbers(minimum)
	for i := range v {
		if v[i] != m[i] {
			return v[i] < m[i]
		}
	}
	return false
}

// numbers reads major.minor.patch, a v first or not.
func numbers(version string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) != len(out) {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
