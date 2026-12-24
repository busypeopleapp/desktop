package shell_test

import (
	"context"
	"log/slog"
	"net/url"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/keychain"
	"github.com/busypeopleapp/desktop/internal/proxy"
	"github.com/busypeopleapp/desktop/internal/shell"
	"github.com/busypeopleapp/desktop/internal/signin"
	"github.com/busypeopleapp/desktop/internal/testserver"
	"github.com/busypeopleapp/desktop/internal/workspaces"
)

// keys is a keychain in memory.
type keys struct {
	mu sync.Mutex
	m  map[string]string
}

func (k *keys) Get(ws string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if t, ok := k.m[ws]; ok {
		return t, nil
	}
	return "", keychain.ErrNotFound
}

func (k *keys) Set(ws, token string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[ws] = token
	return nil
}

func (k *keys) Delete(ws string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, ws)
	return nil
}

type fixture struct {
	srv    *testserver.Server
	shell  *shell.Shell
	keys   *keys
	mu     sync.Mutex
	events []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{srv: testserver.New(t), keys: &keys{m: map[string]string{}}}
	client := apiclient.New(f.srv.Client(), "desktop/1.0.0")
	var flows *signin.Flows
	// The browser: the user signs in and the code comes back at the scheme.
	flows = signin.New(client, func(address string) error {
		u, _ := url.Parse(address)
		q := u.Query()
		if q.Get("intent") == "reauth" {
			f.srv.AddReauthCode("c0de", q.Get("code_challenge"))
		} else {
			f.srv.AddCode("c0de", q.Get("code_challenge"))
		}
		go flows.HandleURL("busypeople://auth/callback?code=c0de&state=" + url.QueryEscape(q.Get("state")))
		return nil
	})
	registry, err := workspaces.Open(filepath.Join(t.TempDir(), "workspaces.json"))
	require.NoError(t, err)
	emit := func(name string, _ any) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.events = append(f.events, name)
	}
	f.shell = shell.New(
		client,
		proxy.New(f.srv.Client(), client.Name()),
		flows,
		registry,
		f.keys,
		signin.ViaScheme,
		emit,
		slog.New(slog.DiscardHandler),
	)
	return f
}

func (f *fixture) emitted(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.events, name)
}

func TestShell(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	ws, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)
	assert.True(t, ws.SignedIn)
	assert.Equal(t, testserver.Email, ws.Email)
	token, err := f.keys.Get(testserver.WorkspaceID)
	require.NoError(t, err)
	assert.True(t, f.emitted(shell.EventChanged))

	list := f.shell.Workspaces()
	require.Len(t, list, 1)
	assert.Equal(t, "Acme", list[0].Name)
	assert.True(t, list[0].SignedIn)

	// The refresh keeps the new token.
	f.shell.RefreshAll(ctx)
	fresh, err := f.keys.Get(testserver.WorkspaceID)
	require.NoError(t, err)
	assert.NotEqual(t, token, fresh)

	// The page's request goes with it, and its answer hides it.
	res, err := f.shell.Request(ctx, testserver.WorkspaceID, proxy.Request{Method: "GET", Path: "/sessions"})
	require.NoError(t, err)
	assert.Equal(t, 200, res.Status)
	assert.NotContains(t, string(res.Body), fresh)

	// Revoked elsewhere: the next request's 401 ends it here too.
	f.srv.RevokeToken(fresh)
	res, err = f.shell.Request(ctx, testserver.WorkspaceID, proxy.Request{Method: "GET", Path: "/sessions"})
	require.NoError(t, err)
	assert.Equal(t, 401, res.Status)
	_, err = f.keys.Get(testserver.WorkspaceID)
	require.ErrorIs(t, err, keychain.ErrNotFound)
	assert.True(t, f.emitted(shell.EventSignedOut))
	assert.False(t, f.shell.Workspaces()[0].SignedIn)

	// Signed in again, then signed out: ended at the server, kept in the list.
	_, err = f.shell.SignIn(ctx, testserver.WorkspaceID)
	require.NoError(t, err)
	token, _ = f.keys.Get(testserver.WorkspaceID)
	require.NoError(t, f.shell.SignOut(ctx, testserver.WorkspaceID))
	_, err = f.keys.Get(testserver.WorkspaceID)
	require.ErrorIs(t, err, keychain.ErrNotFound)
	f.srv.AddToken("probe")
	entry := f.shell.Workspaces()[0]
	_, err = apiclient.New(f.srv.Client(), "desktop/test").Refresh(ctx, entry.API, entry.ID, token)
	require.ErrorIs(t, err, apiclient.ErrUnauthorized, "ended at the server")
	require.Len(t, f.shell.Workspaces(), 1)

	// Removed.
	require.NoError(t, f.shell.Remove(ctx, testserver.WorkspaceID))
	assert.Empty(t, f.shell.Workspaces())
}

func TestShell_RefreshRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)
	token, _ := f.keys.Get(testserver.WorkspaceID)
	f.srv.RevokeToken(token)

	f.shell.RefreshAll(ctx)
	_, err = f.keys.Get(testserver.WorkspaceID)
	require.ErrorIs(t, err, keychain.ErrNotFound)
	assert.True(t, f.emitted(shell.EventSignedOut))
}

func TestShell_RefreshAndExpire(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)
	assert.True(t, f.emitted(shell.EventSession))
	before, _ := f.keys.Get(testserver.WorkspaceID)

	require.NoError(t, f.shell.Refresh(ctx, testserver.WorkspaceID))
	after, err := f.keys.Get(testserver.WorkspaceID)
	require.NoError(t, err)
	assert.NotEqual(t, before, after)

	f.shell.Expire(ctx, testserver.WorkspaceID)
	_, err = f.keys.Get(testserver.WorkspaceID)
	require.ErrorIs(t, err, keychain.ErrNotFound)
	assert.True(t, f.emitted(shell.EventSignedOut))
	assert.False(t, f.shell.Workspaces()[0].SignedIn)

	require.ErrorIs(t, f.shell.Refresh(ctx, testserver.WorkspaceID), keychain.ErrNotFound)
}

func TestShell_Reauth(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	require.ErrorIs(t, f.shell.Reauth(ctx, testserver.WorkspaceID), workspaces.ErrNotFound)
	_, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)
	token, _ := f.keys.Get(testserver.WorkspaceID)

	require.NoError(t, f.shell.Reauth(ctx, testserver.WorkspaceID))
	assert.Equal(t, []string{token}, f.srv.Reauths(), "the app's session is confirmed")
	kept, err := f.keys.Get(testserver.WorkspaceID)
	require.NoError(t, err)
	assert.Equal(t, token, kept, "the same session")

	// Signed out: nothing to confirm.
	require.NoError(t, f.shell.SignOut(ctx, testserver.WorkspaceID))
	require.ErrorIs(t, f.shell.Reauth(ctx, testserver.WorkspaceID), keychain.ErrNotFound)
}

func TestShell_Move(t *testing.T) {
	f := newFixture(t)
	_, err := f.shell.Add(context.Background(), "acme.example.test")
	require.NoError(t, err)
	f.events = nil

	require.NoError(t, f.shell.Move(f.shell.Workspaces()[0].ID, 0))
	assert.True(t, f.emitted(shell.EventChanged))
	require.ErrorIs(t, f.shell.Move("unknown", 0), workspaces.ErrNotFound)
}

func TestShell_StatusChosenInAPage(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)
	var chosen []apiclient.Status
	f.shell.OnStatusChosen(func(_ context.Context, s apiclient.Status) error {
		chosen = append(chosen, s)
		return nil
	})
	put := func(body string) proxy.Response {
		res, rerr := f.shell.Request(ctx, testserver.WorkspaceID, proxy.Request{
			Method: "PUT", Path: "/realtime/presence", Body: []byte(body),
		})
		require.NoError(t, rerr)
		return res
	}

	// The app's, for every workspace: not sent as the page's request.
	assert.Equal(t, 204, put(`{"status":"dnd"}`).Status)
	assert.Equal(t, []apiclient.Status{apiclient.StatusDND}, chosen)
	assert.Empty(t, f.srv.Status())

	// Not one the app knows: the server judges it.
	put(`{"status":"offline"}`)
	assert.Len(t, chosen, 1)
}

func TestShell_Customize(t *testing.T) {
	f := newFixture(t)
	_, err := f.shell.Add(context.Background(), "acme.example.test")
	require.NoError(t, err)
	id := f.shell.Workspaces()[0].ID
	f.events = nil

	require.NoError(t, f.shell.Customize(id, " B1 ", "#a0b1c2"))
	got := f.shell.Workspaces()[0]
	assert.Equal(t, "B1", got.Initials)
	assert.Equal(t, "#A0B1C2", got.Color)
	assert.True(t, f.emitted(shell.EventChanged))

	require.NoError(t, f.shell.Customize(id, "Été", ""), "three characters, not bytes")
	require.ErrorIs(t, f.shell.Customize(id, "ABCD", ""), shell.ErrInvalidLook)
	require.ErrorIs(t, f.shell.Customize(id, "", "red"), shell.ErrInvalidLook)
	require.ErrorIs(t, f.shell.Customize(id, "", "#12345"), shell.ErrInvalidLook)
	require.ErrorIs(t, f.shell.Customize("unknown", "", ""), workspaces.ErrNotFound)
}

func TestShell_SetStatus(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)

	require.NoError(t, f.shell.SetStatus(ctx, apiclient.StatusDND))
	assert.Equal(t, "dnd", f.srv.Status())
}

func TestShell_UpdateRequired(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, err := f.shell.Add(ctx, "acme.example.test")
	require.NoError(t, err)
	token, _ := f.keys.Get(testserver.WorkspaceID)
	assert.Empty(t, f.shell.Workspaces()[0].UpdateRequired)

	// The instance now wants 2.0.0: the page's request tells it.
	f.srv.SetMinVersion("2.0.0")
	f.events = nil
	res, err := f.shell.Request(ctx, testserver.WorkspaceID, proxy.Request{Method: "GET", Path: "/sessions"})
	require.NoError(t, err)
	assert.Equal(t, 426, res.Status)
	got := f.shell.Workspaces()[0]
	assert.Equal(t, "2.0.0", got.UpdateRequired)
	assert.True(t, got.SignedIn, "the session stays: the app only needs an update")
	assert.True(t, f.emitted(shell.EventChanged))

	// The refreshes and the status are refused too, the session kept.
	f.shell.RefreshAll(ctx)
	require.NoError(t, f.shell.SetStatus(ctx, apiclient.StatusAway))
	kept, err := f.keys.Get(testserver.WorkspaceID)
	require.NoError(t, err)
	assert.Equal(t, token, kept)
	assert.Equal(t, "2.0.0", f.shell.Workspaces()[0].UpdateRequired)

	// Signing in again is refused before the browser opens.
	require.NoError(t, f.shell.SignOut(ctx, testserver.WorkspaceID))
	_, err = f.shell.SignIn(ctx, testserver.WorkspaceID)
	require.ErrorIs(t, err, apiclient.ErrUpdateRequired)
	require.ErrorContains(t, err, "2.0.0 or later")

	// The minimum lowered: the next answer clears it.
	f.srv.SetMinVersion("1.0.0")
	_, err = f.shell.SignIn(ctx, testserver.WorkspaceID)
	require.NoError(t, err)
	f.events = nil
	require.NoError(t, f.shell.Refresh(ctx, testserver.WorkspaceID))
	assert.Empty(t, f.shell.Workspaces()[0].UpdateRequired)
	assert.True(t, f.emitted(shell.EventChanged))
}
