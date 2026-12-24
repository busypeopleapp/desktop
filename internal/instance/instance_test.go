package instance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/instance"
	"github.com/busypeopleapp/desktop/internal/testserver"
)

func TestFind(t *testing.T) {
	srv := testserver.New(t)
	clients := apiclient.New(srv.Client(), "desktop/test")
	ctx := context.Background()

	t.Run("an address as typed finds the workspace and its API", func(t *testing.T) {
		for _, address := range []string{"acme.example.test", "https://ACME.example.test/tasks?x=1", " acme.example.test "} {
			ws, err := instance.Find(ctx, clients, address)
			require.NoError(t, err, address)
			assert.Equal(t, instance.Workspace{
				ID:        testserver.WorkspaceID,
				Slug:      "acme",
				Name:      "Acme",
				URL:       "https://acme.example.test",
				API:       "https://api.example.test",
				AppDomain: "example.test",
			}, ws)
		}
	})

	t.Run("an unknown workspace", func(t *testing.T) {
		_, err := instance.Find(ctx, clients, "nobody.example.test")
		assert.ErrorIs(t, err, instance.ErrNoSuchWorkspace)
	})

	t.Run("not a workspace", func(t *testing.T) {
		for _, address := range []string{"example.org", "a.b.example.test", "admin.example.test", "example.test", "http://acme.example.test", "https://user@acme.example.test", ""} {
			_, err := instance.Find(ctx, clients, address)
			assert.ErrorIs(t, err, instance.ErrNotWorkspace, address)
		}
	})

	t.Run("the instance's configuration", func(t *testing.T) {
		for _, c := range []struct {
			name string
			doc  string
			err  error
		}{
			{"without version", `{"api_url":"https://api.example.test","app_domain":"example.test"}`, nil},
			{"app domain in capitals", `{"api_url":"https://api.example.test","app_domain":"Example.TEST"}`, nil},
			{"api_url with a trailing slash", `{"api_url":"https://api.example.test/","app_domain":"example.test"}`, nil},
			{"missing", "", instance.ErrNotWorkspace},
			{"not JSON", `window.__BUSYPEOPLE_CONFIG__ = {}`, instance.ErrNotWorkspace},
			{"no api_url", `{"app_domain":"example.test"}`, instance.ErrNotWorkspace},
			{"no app_domain", `{"api_url":"https://api.example.test"}`, instance.ErrNotWorkspace},
			{"api_url not https", `{"api_url":"http://api.example.test","app_domain":"example.test"}`, instance.ErrNotWorkspace},
			{"api_url without a host", `{"api_url":"https://","app_domain":"example.test"}`, instance.ErrNotWorkspace},
			{"the address outside app_domain", `{"api_url":"https://api.example.test","app_domain":"example.org"}`, instance.ErrNotWorkspace},
		} {
			t.Run(c.name, func(t *testing.T) {
				other := testserver.New(t)
				other.SetConfig(c.doc)
				ws, err := instance.Find(ctx, apiclient.New(other.Client(), "desktop/test"), "acme.example.test")
				if c.err != nil {
					assert.ErrorIs(t, err, c.err)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, "https://api.example.test", ws.API)
				assert.Equal(t, "example.test", ws.AppDomain)
			})
		}
	})

	t.Run("a server whose API the app doesn't speak", func(t *testing.T) {
		old := testserver.New(t)
		old.SetVersion("v0.9.0")
		_, err := instance.Find(ctx, apiclient.New(old.Client(), "desktop/test"), "acme.example.test")
		assert.ErrorIs(t, err, apiclient.ErrIncompatibleVersion)
	})
}
