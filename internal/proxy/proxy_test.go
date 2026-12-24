package proxy_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/proxy"
	"github.com/busypeopleapp/desktop/internal/testserver"
)

func target(token string) proxy.Target {
	return proxy.Target{API: "https://" + testserver.APIHost, Workspace: testserver.WorkspaceID, Token: token}
}

func TestProxy_Do(t *testing.T) {
	srv := testserver.New(t)
	p := proxy.New(srv.Client(), "desktop/test")
	ctx := context.Background()
	srv.AddToken("tok")

	t.Run("the page's request goes with the session, and its answer comes without the token", func(t *testing.T) {
		res, err := p.Do(ctx, target("tok"), proxy.Request{
			Method: "GET",
			Path:   "/sessions",
			Headers: map[string]string{
				"Authorization":          "Bearer stolen",
				"X-Busypeople-Client":    "web/1.0.0",
				"X-Busypeople-Workspace": "another",
				"Accept-Language":        "fr",
			},
		})
		require.NoError(t, err)
		assert.Equal(t, 200, res.Status)
		var answer struct {
			Session map[string]any `json:"session"`
			User    map[string]any `json:"user"`
		}
		require.NoError(t, json.Unmarshal(res.Body, &answer))
		assert.NotContains(t, answer.Session, "token")
		assert.Equal(t, testserver.SessionID, answer.Session["id"])
		assert.Equal(t, testserver.Email, answer.User["email"])
		assert.NotContains(t, string(res.Body), "token-")

		last := srv.Requests[len(srv.Requests)-1]
		assert.Equal(t, "Bearer tok", last.Header.Get("Authorization"))
		assert.Equal(t, "desktop/test", last.Header.Get("X-Busypeople-Client"))
		assert.Equal(t, testserver.WorkspaceID, last.Header.Get("X-Busypeople-Workspace"))
		assert.Equal(t, "fr", last.Header.Get("Accept-Language"))
	})

	t.Run("any status is an answer", func(t *testing.T) {
		res, err := p.Do(ctx, target(""), proxy.Request{Method: "GET", Path: "/sessions"})
		require.NoError(t, err)
		assert.Equal(t, 401, res.Status)
	})

	t.Run("only paths of the API", func(t *testing.T) {
		for _, path := range []string{"https://evil.test/x", "//evil.test/x", "sessions", "/a/../b", `/a\b`, "/./x"} {
			_, err := p.Do(ctx, target("tok"), proxy.Request{Method: "GET", Path: path})
			assert.ErrorIs(t, err, proxy.ErrBadPath, path)
		}
	})
}
