// Package apiclient is the app's own calls to a workspace's API, through the
// server's Go client (busypeople.tech/server/pkg/api): finding a workspace
// by its slug, opening, refreshing and ending the app's sessions, and
// whether the instance still takes this version of the app. The page's
// requests go through internal/proxy instead.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"busypeople.tech/server/pkg/api"
)

// Errors of the API, as [errors.Is] matches them.
var (
	// ErrUnauthorized is a 401: the session, or the code, is no longer
	// valid.
	ErrUnauthorized = api.ErrUnauthorized
	// ErrNotFound is a 404.
	ErrNotFound = api.ErrNotFound
	// ErrIncompatibleVersion is a server whose API this version of the app
	// doesn't speak: another major version, or an older one.
	ErrIncompatibleVersion = api.ErrIncompatibleVersion
	// ErrUpdateRequired is an instance that no longer takes this version
	// of the app (426 AppUpdateRequired, server v1.7.0 and later): it
	// is an [*UpdateRequiredError], which tells the oldest version it
	// takes.
	ErrUpdateRequired = errors.New("app update required")
)

// UpdateRequiredError is an instance that no longer takes this version of
// the app: the user must update it.
type UpdateRequiredError struct {
	// MinVersion is the oldest version of the app the instance takes
	// (major.minor.patch); empty when it didn't say.
	MinVersion string
}

// Error describes the error, with the version needed.
func (e *UpdateRequiredError) Error() string {
	if e.MinVersion == "" {
		return ErrUpdateRequired.Error()
	}
	return ErrUpdateRequired.Error() + ": " + e.MinVersion + " or later"
}

// Is matches the error with ErrUpdateRequired.
func (e *UpdateRequiredError) Is(target error) bool {
	return target == ErrUpdateRequired
}

// Answered tells whether an error is the API's own answer (a 4xx), rather
// than a call that got none, or a 5xx a proxy before it may have sent.
func Answered(err error) bool {
	var apiErr *api.APIError
	var update *UpdateRequiredError
	return errors.As(err, &update) || (errors.As(err, &apiErr) && apiErr.Status < http.StatusInternalServerError)
}

// UpdateRequired reads an answer of the API (status and body): an
// [*UpdateRequiredError] for a 426, nil for any other.
func UpdateRequired(status int, body []byte) error {
	if status != http.StatusUpgradeRequired {
		return nil
	}
	var answer struct {
		Data struct {
			MinVersion string `json:"min_version"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &answer)
	return &UpdateRequiredError{MinVersion: answer.Data.MinVersion}
}

// Session is the app's session in a workspace, as the API opens and
// refreshes it.
type Session struct {
	// ID is the session's id.
	ID string
	// Token is the session's JWT: kept in the keychain, never given to the
	// page.
	Token string
	// Expire is when the session ends unless refreshed.
	Expire time.Time
	// User is who is signed in.
	User User
}

// User is who is signed in.
type User struct {
	ID    string
	Email string
}

// Found is a workspace the API knows.
type Found struct {
	ID   string
	Name string
}

// Clients makes the server's clients, one per API and workspace, each
// checking once that the server speaks its API.
type Clients struct {
	http *http.Client
	name string

	mu       sync.Mutex
	clients  map[key]*api.ClientWithResponses
	versions map[string]string // by API
}

// New makes the clients over an HTTP client, naming the app to the API as
// name (desktop/<version>).
func New(httpClient *http.Client, name string) *Clients {
	return &Clients{
		http:     httpClient,
		name:     name,
		clients:  map[key]*api.ClientWithResponses{},
		versions: map[string]string{},
	}
}

// HTTP returns the underlying HTTP client.
func (c *Clients) HTTP() *http.Client {
	return c.http
}

// Name is what the app tells the API it is (desktop/<version>).
func (c *Clients) Name() string {
	return c.name
}

// WorkspaceBySlug asks the API at apiURL for the workspace of a slug.
func (c *Clients) WorkspaceBySlug(ctx context.Context, apiURL, slug string) (Found, error) {
	client, err := c.client(ctx, apiURL, "")
	if err != nil {
		return Found{}, err
	}
	res, err := client.WorkspacesBySlugSlugGetWithResponse(ctx, slug)
	if err != nil {
		return Found{}, classify(err)
	}
	if res.JSON200 == nil {
		return Found{}, errors.New("the API answered no workspace")
	}
	return Found{ID: res.JSON200.Id.String(), Name: res.JSON200.Name}, nil
}

// Trade trades a sign-in code and its PKCE verifier for the app's session
// in a workspace.
func (c *Clients) Trade(ctx context.Context, apiURL, workspace, code, verifier string) (Session, error) {
	client, err := c.client(ctx, apiURL, workspace)
	if err != nil {
		return Session{}, err
	}
	res, err := client.SessionsPostWithResponse(
		ctx,
		&api.SessionsPostParams{},
		api.SessionsPostJSONRequestBody{Code: &code, CodeVerifier: &verifier},
	)
	if err != nil {
		return Session{}, classify(err)
	}
	out := res.JSON201
	if out == nil {
		out = res.JSON200
	}
	return session(out)
}

// Reauth makes a session count as a recent sign-in, from when the user
// confirmed it was them in the browser: it trades the one-time code of POST
// /sessions/app with intent reauth, and its PKCE verifier, at POST
// /sessions/reauth (server v1.6.0 and later).
func (c *Clients) Reauth(ctx context.Context, apiURL, workspace, token, code, verifier string) error {
	client, err := c.client(ctx, apiURL, workspace)
	if err != nil {
		return err
	}
	// The body by hand: code_verifier is newer than the pkg/api the app
	// keeps, that of the oldest server it supports.
	body, err := json.Marshal(map[string]string{"code": code, "code_verifier": verifier})
	if err != nil {
		return err
	}
	_, err = client.SessionsReauthPostWithBodyWithResponse(
		withToken(ctx, token),
		"application/json",
		bytes.NewReader(body),
	)
	return classify(err)
}

// ServerVersion is the version of the server at apiURL (0.0.0 for one that
// isn't a release), read once.
func (c *Clients) ServerVersion(ctx context.Context, apiURL string) (string, error) {
	c.mu.Lock()
	v, ok := c.versions[apiURL]
	c.mu.Unlock()
	if ok {
		return v, nil
	}
	client, err := c.client(ctx, apiURL, "")
	if err != nil {
		return "", err
	}
	res, err := client.MonitoringVersionGetWithResponse(ctx)
	if err != nil {
		return "", err
	}
	if res.JSON200 == nil {
		return "", errors.New("the API answered no version")
	}
	c.mu.Lock()
	c.versions[apiURL] = res.JSON200.Version
	c.mu.Unlock()
	return res.JSON200.Version, nil
}

// AtLeast tells whether a server's version is since or later. A server that
// isn't a release (0.0.0, a development build) is every version, as for
// pkg/api's check; a version it can't read is none.
func AtLeast(server, since string) bool {
	s, ok := parseVersion(server)
	if !ok {
		return false
	}
	if s == [3]int{} {
		return true
	}
	m, ok := parseVersion(since)
	if !ok {
		return false
	}
	for i := range s {
		if s[i] != m[i] {
			return s[i] > m[i]
		}
	}
	return true
}

// Refresh renews a session for its full length, and returns its new token.
func (c *Clients) Refresh(ctx context.Context, apiURL, workspace, token string) (Session, error) {
	client, err := c.client(ctx, apiURL, workspace)
	if err != nil {
		return Session{}, err
	}
	res, err := client.SessionsRefreshGetWithResponse(withToken(ctx, token))
	if err != nil {
		return Session{}, classify(err)
	}
	out := res.JSON200
	if out == nil {
		// The server answers 201 where its document says 200 (server
		// v1.2.0), so the generated client leaves the answer unread.
		out = &api.SessionsPostOutput{}
		if err = json.Unmarshal(res.Body, out); err != nil {
			return Session{}, fmt.Errorf("failed to read the refreshed session: %w", err)
		}
	}
	return session(out)
}

// SignOut ends a session at the server.
func (c *Clients) SignOut(ctx context.Context, apiURL, workspace, token string) error {
	client, err := c.client(ctx, apiURL, workspace)
	if err != nil {
		return err
	}
	_, err = client.SessionsDeleteWithResponse(withToken(ctx, token))
	return err
}

// Status is the status a user chose, which the workspaces' members see.
type Status string

// The statuses a user chooses.
const (
	StatusOnline Status = "online"
	StatusAway   Status = "away"
	StatusDND    Status = "dnd"
)

// SetStatus sets the status the session's user chose, on its instance.
func (c *Clients) SetStatus(ctx context.Context, apiURL, workspace, token string, status Status) error {
	client, err := c.client(ctx, apiURL, workspace)
	if err != nil {
		return err
	}
	_, err = client.RealtimePresencePutWithResponse(
		withToken(ctx, token),
		api.RealtimePresencePutJSONRequestBody{Status: api.RealtimePutPresenceInputStatus(status)},
	)
	return classify(err)
}

// CheckApp tells whether the instance at apiURL still takes this version
// of the app: an [*UpdateRequiredError] when it is older than the
// instance's minimum (GET /settings/public's app_min_versions, server
// v1.7.0 and later). A version that isn't a release (dev) is never too
// old, as the server judges it.
func (c *Clients) CheckApp(ctx context.Context, apiURL string) error {
	minimum, err := c.MinVersion(ctx, apiURL)
	if err != nil {
		return err
	}
	_, mine, _ := strings.Cut(c.name, "/")
	if minimum != "" && Older(mine, minimum) {
		return &UpdateRequiredError{MinVersion: minimum}
	}
	return nil
}

// MinVersion is the oldest version of the desktop app the instance at
// apiURL takes; empty for none (or a server older than v1.7.0).
func (c *Clients) MinVersion(ctx context.Context, apiURL string) (string, error) {
	client, err := c.client(ctx, apiURL, "")
	if err != nil {
		return "", err
	}
	res, err := client.SettingsPublicGetWithResponse(ctx)
	if err != nil {
		return "", err
	}
	// By hand: app_min_versions is newer than the pkg/api the app keeps.
	var settings struct {
		AppMinVersions map[string]string `json:"app_min_versions"`
	}
	if err = json.Unmarshal(res.Body, &settings); err != nil {
		return "", fmt.Errorf("failed to read the public settings: %w", err)
	}
	return settings.AppMinVersions[appKind], nil
}

// Older tells whether the app's version comes before minimum, as the server
// judges it: a pre-release before its release; a version it can't read
// (dev) is never older.
func Older(version, minimum string) bool {
	v, ok := parseVersion(version)
	if !ok {
		return false
	}
	m, ok := parseVersion(minimum)
	if !ok {
		return false
	}
	for i := range v {
		if v[i] != m[i] {
			return v[i] < m[i]
		}
	}
	// The instance's minimums have no pre-release.
	release, _, _ := strings.Cut(version, "+")
	return strings.Contains(release, "-")
}

// appKind is the app's kind, as the instance names it in
// app_min_versions.
const appKind = "desktop"

// key names a client: an API and a workspace (none to find one).
type key struct {
	api       string
	workspace string
}

// tokenKey carries the session's token of a call in its context.
type tokenKey struct{}

// withToken gives a call the session's token.
func withToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenKey{}, token)
}

// client returns the client of an API and a workspace, made (and the
// server's version checked) on first use.
func (c *Clients) client(ctx context.Context, apiURL, workspace string) (*api.ClientWithResponses, error) {
	k := key{api: apiURL, workspace: workspace}
	c.mu.Lock()
	defer c.mu.Unlock()
	if client, ok := c.clients[k]; ok {
		return client, nil
	}
	opts := []api.Option{
		api.WithURL(apiURL),
		api.WithHTTPClient(c.http),
		api.WithClientName(c.name),
		api.WithTokenFunc(func(ctx context.Context) (string, error) {
			token, _ := ctx.Value(tokenKey{}).(string)
			return token, nil
		}),
	}
	if workspace != "" {
		opts = append(opts, api.WithWorkspace(workspace))
	}
	client, err := api.New(ctx, opts...)
	if err != nil {
		return nil, err
	}
	c.clients[k] = client
	return client, nil
}

// classify makes a 426 of the API an [*UpdateRequiredError]; any other
// error stays as it is.
func classify(err error) error {
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUpgradeRequired {
		return err
	}
	out := &UpdateRequiredError{}
	var data struct {
		MinVersion string `json:"min_version"`
	}
	if json.Unmarshal(apiErr.Data, &data) == nil {
		out.MinVersion = data.MinVersion
	}
	return out
}

// parseVersion parses v1.2.3 (v optional, any pre-release or build after
// it ignored).
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != len(out) {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// session is the API's answer as the app's session.
func session(out *api.SessionsPostOutput) (Session, error) {
	if out == nil || out.Session == nil || out.Session.Token == "" {
		// A second factor would be asked here: never for the app, whose
		// session carries the browser's.
		return Session{}, errors.New("the API answered no session")
	}
	s := Session{ID: out.Session.Id.String(), Token: out.Session.Token, Expire: out.Session.Expire}
	if out.User != nil {
		s.User = User{ID: out.User.Id.String(), Email: string(out.User.Email)}
	}
	return s, nil
}
