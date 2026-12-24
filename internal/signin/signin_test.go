package signin_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/instance"
	"github.com/busypeopleapp/desktop/internal/signin"
	"github.com/busypeopleapp/desktop/internal/testserver"
)

func workspace() instance.Workspace {
	return instance.Workspace{
		ID:  testserver.WorkspaceID,
		API: "https://" + testserver.APIHost,
		URL: testserver.WorkspaceURL(),
	}
}

// browser plays the user in the browser: it checks the page's address,
// makes a code for its challenge (POST /sessions/app), and hands it back.
type browser struct {
	t      *testing.T
	srv    *testserver.Server
	opened chan url.Values
}

func newBrowser(t *testing.T, srv *testserver.Server) *browser {
	return &browser{t: t, srv: srv, opened: make(chan url.Values, 1)}
}

func (b *browser) open(address string) error {
	u, err := url.Parse(address)
	require.NoError(b.t, err)
	assert.Equal(b.t, "acme.example.test", u.Host)
	assert.Equal(b.t, "/app/authorize", u.Path)
	q := u.Query()
	assert.Equal(b.t, "S256", q.Get("code_challenge_method"))
	assert.Len(b.t, q.Get("code_challenge"), 43)
	assert.NotEmpty(b.t, q.Get("state"))
	if q.Get("intent") == "reauth" {
		b.srv.AddReauthCode("c0de", q.Get("code_challenge"))
	} else {
		assert.False(b.t, q.Has("intent"), "a sign-in's address is as any server knows it")
		b.srv.AddCode("c0de", q.Get("code_challenge"))
	}
	b.opened <- q
	return nil
}

func TestFlows_ViaScheme(t *testing.T) {
	srv := testserver.New(t)
	b := newBrowser(t, srv)
	flows := signin.New(apiclient.New(srv.Client(), "desktop/test"), b.open)

	done := make(chan error, 1)
	var session apiclient.Session
	go func() {
		var err error
		session, err = flows.SignIn(context.Background(), workspace(), signin.ViaScheme)
		done <- err
	}()
	q := <-b.opened
	assert.Equal(t, signin.SchemeRedirect, q.Get("redirect_uri"))

	assert.False(t, flows.HandleURL("busypeople://auth/callback?code=c0de&state=wrong"), "another state")
	assert.False(t, flows.HandleURL("busypeople://other?code=c0de&state="+q.Get("state")), "another path")
	assert.True(t, flows.HandleURL("busypeople://auth/callback?code=c0de&state="+url.QueryEscape(q.Get("state"))))

	require.NoError(t, <-done)
	assert.Equal(t, testserver.Email, session.User.Email)
	assert.NotEmpty(t, session.Token)
	assert.False(
		t,
		flows.HandleURL("busypeople://auth/callback?code=c0de&state="+url.QueryEscape(q.Get("state"))),
		"the attempt is over",
	)
}

func TestFlows_ViaLoopback(t *testing.T) {
	srv := testserver.New(t)
	b := newBrowser(t, srv)
	flows := signin.New(apiclient.New(srv.Client(), "desktop/test"), b.open)

	done := make(chan error, 1)
	go func() {
		_, err := flows.SignIn(context.Background(), workspace(), signin.ViaLoopback)
		done <- err
	}()
	q := <-b.opened
	redirect, err := url.Parse(q.Get("redirect_uri"))
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", redirect.Hostname())
	assert.Equal(t, "/callback", redirect.Path)

	noFollow := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := noFollow.Get(redirect.String() + "?code=c0de&state=wrong")
	require.NoError(t, err)
	res.Body.Close()
	assert.Equal(t, http.StatusBadRequest, res.StatusCode)

	res, err = noFollow.Get(redirect.String() + "?code=c0de&state=" + url.QueryEscape(q.Get("state")))
	require.NoError(t, err)
	res.Body.Close()
	assert.Equal(t, http.StatusFound, res.StatusCode)
	assert.Equal(t, testserver.WorkspaceURL()+"/app/authorized", res.Header.Get("Location"))

	require.NoError(t, <-done)
	_, err = noFollow.Get(redirect.String())
	assert.Error(t, err, "the loopback server is stopped")
}

func TestFlows_Cancel(t *testing.T) {
	srv := testserver.New(t)
	b := newBrowser(t, srv)
	flows := signin.New(apiclient.New(srv.Client(), "desktop/test"), b.open)

	done := make(chan error, 1)
	go func() {
		_, err := flows.SignIn(context.Background(), workspace(), signin.ViaScheme)
		done <- err
	}()
	<-b.opened
	flows.Cancel(testserver.WorkspaceID)
	select {
	case err := <-done:
		require.ErrorIs(t, err, signin.ErrCanceled)
	case <-time.After(5 * time.Second):
		t.Fatal("not canceled")
	}
}

func TestFlows_RefusedCode(t *testing.T) {
	srv := testserver.New(t)
	b := newBrowser(t, srv)
	flows := signin.New(apiclient.New(srv.Client(), "desktop/test"), b.open)

	done := make(chan error, 1)
	go func() {
		_, err := flows.SignIn(context.Background(), workspace(), signin.ViaScheme)
		done <- err
	}()
	q := <-b.opened
	flows.HandleURL("busypeople://auth/callback?code=unknown&state=" + url.QueryEscape(q.Get("state")))
	assert.ErrorIs(t, <-done, signin.ErrRefused)
}

func TestFlows_Reauth(t *testing.T) {
	srv := testserver.New(t)
	srv.SetVersion(signin.ReauthSince)
	srv.AddToken("app-token")
	b := newBrowser(t, srv)
	flows := signin.New(apiclient.New(srv.Client(), "desktop/test"), b.open)

	done := make(chan error, 1)
	go func() { done <- flows.Reauth(context.Background(), workspace(), signin.ViaScheme, "app-token") }()
	q := <-b.opened
	assert.Equal(t, "reauth", q.Get("intent"))
	assert.True(t, flows.HandleURL("busypeople://auth/callback?code=c0de&state="+url.QueryEscape(q.Get("state"))))

	require.NoError(t, <-done)
	assert.Equal(t, []string{"app-token"}, srv.Reauths(), "the app's own session is confirmed")
}

func TestFlows_ReauthOldServer(t *testing.T) {
	srv := testserver.New(t)
	srv.SetVersion("v1.5.0")
	flows := signin.New(apiclient.New(srv.Client(), "desktop/test"), func(string) error {
		t.Error("the browser opened for a server that can't do it")
		return nil
	})

	err := flows.Reauth(context.Background(), workspace(), signin.ViaScheme, "app-token")
	require.ErrorIs(t, err, signin.ErrUnsupported)
}

func TestFlows_UpdateRequired(t *testing.T) {
	srv := testserver.New(t)
	srv.SetMinVersion("1.4.0")
	flows := signin.New(apiclient.New(srv.Client(), "desktop/1.3.0"), func(string) error {
		t.Error("the browser opened for an instance that won't take the app")
		return nil
	})

	_, err := flows.SignIn(context.Background(), workspace(), signin.ViaScheme)
	require.ErrorIs(t, err, apiclient.ErrUpdateRequired)
	err = flows.Reauth(context.Background(), workspace(), signin.ViaScheme, "app-token")
	require.ErrorIs(t, err, apiclient.ErrUpdateRequired)
}

// TestFlows_IntentsDontMix hands each flow a code of the other intent: the
// server refuses both.
func TestFlows_IntentsDontMix(t *testing.T) {
	srv := testserver.New(t)
	srv.AddToken("app-token")
	var flows *signin.Flows
	flows = signin.New(apiclient.New(srv.Client(), "desktop/test"), func(address string) error {
		u, err := url.Parse(address)
		require.NoError(t, err)
		q := u.Query()
		if q.Get("intent") == "reauth" {
			srv.AddCode("other", q.Get("code_challenge"))
		} else {
			srv.AddReauthCode("other", q.Get("code_challenge"))
		}
		go flows.HandleURL("busypeople://auth/callback?code=other&state=" + url.QueryEscape(q.Get("state")))
		return nil
	})

	_, err := flows.SignIn(context.Background(), workspace(), signin.ViaScheme)
	require.ErrorIs(t, err, signin.ErrRefused, "a reauth code opens no session")
	err = flows.Reauth(context.Background(), workspace(), signin.ViaScheme, "app-token")
	require.ErrorIs(t, err, signin.ErrRefused, "a sign-in code confirms nothing")
	assert.Empty(t, srv.Reauths())
}
