package apiclient_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/testserver"
)

const apiURL = "https://" + testserver.APIHost

func TestClients_WorkspaceBySlug(t *testing.T) {
	srv := testserver.New(t)
	c := apiclient.New(srv.Client(), "desktop/test")

	found, err := c.WorkspaceBySlug(t.Context(), apiURL, testserver.Slug)
	require.NoError(t, err)
	assert.Equal(t, apiclient.Found{ID: testserver.WorkspaceID, Name: testserver.Name}, found)

	_, err = c.WorkspaceBySlug(t.Context(), apiURL, "nobody")
	require.ErrorIs(t, err, apiclient.ErrNotFound)
}

func TestClients_Trade(t *testing.T) {
	srv := testserver.New(t)
	c := apiclient.New(srv.Client(), "desktop/test")
	srv.AddCode("c0de", testserver.Challenge("the-verifier"))

	t.Run("a wrong verifier is refused, and uses the code up", func(t *testing.T) {
		_, err := c.Trade(t.Context(), apiURL, testserver.WorkspaceID, "c0de", "another-verifier")
		require.ErrorIs(t, err, apiclient.ErrUnauthorized)
		_, err = c.Trade(t.Context(), apiURL, testserver.WorkspaceID, "c0de", "the-verifier")
		require.ErrorIs(t, err, apiclient.ErrUnauthorized)
	})

	t.Run("the code and its verifier open a session, as the app", func(t *testing.T) {
		srv.AddCode("c0de2", testserver.Challenge("the-verifier"))
		s, err := c.Trade(t.Context(), apiURL, testserver.WorkspaceID, "c0de2", "the-verifier")
		require.NoError(t, err)
		assert.NotEmpty(t, s.Token)
		assert.Equal(t, testserver.SessionID, s.ID)
		assert.Equal(t, apiclient.User{ID: testserver.UserID, Email: testserver.Email}, s.User)
		last := srv.Requests[len(srv.Requests)-1]
		assert.Equal(t, "desktop/test", last.Header.Get("X-Busypeople-Client"))
		assert.Equal(t, testserver.WorkspaceID, last.Header.Get("X-Busypeople-Workspace"))
		assert.Empty(t, last.Header.Get("Authorization"))
	})
}

func TestClients_RefreshAndSignOut(t *testing.T) {
	srv := testserver.New(t)
	c := apiclient.New(srv.Client(), "desktop/test")
	srv.AddToken("old")

	s, err := c.Refresh(t.Context(), apiURL, testserver.WorkspaceID, "old")
	require.NoError(t, err)
	assert.NotEqual(t, "old", s.Token)

	require.NoError(t, c.SignOut(t.Context(), apiURL, testserver.WorkspaceID, s.Token))
	_, err = c.Refresh(t.Context(), apiURL, testserver.WorkspaceID, s.Token)
	assert.ErrorIs(t, err, apiclient.ErrUnauthorized)
}

func TestClients_Version(t *testing.T) {
	t.Run("checked once per API and workspace, without the token", func(t *testing.T) {
		srv := testserver.New(t)
		c := apiclient.New(srv.Client(), "desktop/test")
		srv.AddToken("tok")
		for range 2 {
			_, err := c.Refresh(t.Context(), apiURL, testserver.WorkspaceID, "tok")
			require.NoError(t, err)
		}
		var checks int
		for _, r := range srv.Requests {
			if r.URL.Path == "/monitoring/version" {
				checks++
				assert.Empty(t, r.Header.Get("Authorization"))
			}
		}
		assert.Equal(t, 1, checks)
	})

	t.Run("a server whose API the app doesn't speak", func(t *testing.T) {
		srv := testserver.New(t)
		srv.SetVersion("v0.9.0")
		_, err := apiclient.New(srv.Client(), "desktop/test").
			Refresh(t.Context(), apiURL, testserver.WorkspaceID, "tok")
		require.ErrorIs(t, err, apiclient.ErrIncompatibleVersion)
	})
}

func TestClients_Reauth(t *testing.T) {
	srv := testserver.New(t)
	c := apiclient.New(srv.Client(), "desktop/test")
	srv.AddToken("tok")
	verifier := "a-verifier-of-forty-three-characters-at-least"
	srv.AddReauthCode("r", testserver.Challenge(verifier))

	err := c.Reauth(t.Context(), apiURL, testserver.WorkspaceID, "tok", "r", "wrong")
	require.ErrorIs(t, err, apiclient.ErrUnauthorized)
	srv.AddReauthCode("r", testserver.Challenge(verifier))
	require.NoError(t, c.Reauth(t.Context(), apiURL, testserver.WorkspaceID, "tok", "r", verifier))
	assert.Equal(t, []string{"tok"}, srv.Reauths())
}

func TestClients_ServerVersion(t *testing.T) {
	srv := testserver.New(t)
	srv.SetVersion("v1.6.2")
	c := apiclient.New(srv.Client(), "desktop/test")
	for range 2 {
		v, err := c.ServerVersion(t.Context(), apiURL)
		require.NoError(t, err)
		assert.Equal(t, "v1.6.2", v)
	}
	var reads int
	for _, r := range srv.Requests {
		if r.URL.Path == "/monitoring/version" {
			reads++
		}
	}
	assert.Equal(t, 2, reads, "the client's check, then the version read once")
}

func TestAtLeast(t *testing.T) {
	for _, tt := range []struct {
		server string
		want   bool
	}{
		{"v1.6.0", true},
		{"1.6.0", true},
		{"v1.6.1", true},
		{"v1.10.0", true},
		{"v2.0.0", true},
		{"v1.6.0-rc.1", true},
		{"0.0.0", true}, // a development build
		{"v1.5.9", false},
		{"v0.9.0", false},
		{"dev", false},
	} {
		assert.Equal(t, tt.want, apiclient.AtLeast(tt.server, "v1.6.0"), tt.server)
	}
}

func TestClients_UpdateRequired(t *testing.T) {
	srv := testserver.New(t)
	srv.AddToken("tok")
	old := apiclient.New(srv.Client(), "desktop/1.3.0")

	m, err := old.MinVersion(t.Context(), apiURL)
	require.NoError(t, err)
	assert.Empty(t, m, "no minimum")
	require.NoError(t, old.CheckApp(t.Context(), apiURL))

	srv.SetMinVersion("1.4.0")
	t.Run("an older app is told before it calls", func(t *testing.T) {
		checked := old.CheckApp(t.Context(), apiURL)
		require.ErrorIs(t, checked, apiclient.ErrUpdateRequired)
		var update *apiclient.UpdateRequiredError
		require.ErrorAs(t, checked, &update)
		assert.Equal(t, "1.4.0", update.MinVersion)
		assert.EqualError(t, checked, "app update required: 1.4.0 or later")
	})

	t.Run("its calls are refused, but signing out", func(t *testing.T) {
		_, refreshed := old.Refresh(t.Context(), apiURL, testserver.WorkspaceID, "tok")
		var update *apiclient.UpdateRequiredError
		require.ErrorAs(t, refreshed, &update)
		assert.Equal(t, "1.4.0", update.MinVersion)
		assert.True(t, apiclient.Answered(refreshed))
		_, found := old.WorkspaceBySlug(t.Context(), apiURL, testserver.Slug)
		require.ErrorIs(t, found, apiclient.ErrUpdateRequired)
		require.NoError(t, old.SignOut(t.Context(), apiURL, testserver.WorkspaceID, "tok"))
	})

	t.Run("the minimum, a later one and a development build are taken", func(t *testing.T) {
		for _, name := range []string{"desktop/1.4.0", "desktop/1.5.0", "desktop/dev"} {
			require.NoError(t, apiclient.New(srv.Client(), name).CheckApp(t.Context(), apiURL), name)
		}
	})
}

func TestUpdateRequired(t *testing.T) {
	require.NoError(t, apiclient.UpdateRequired(200, nil))
	require.NoError(t, apiclient.UpdateRequired(401, []byte(`{"type":"BadAuthentication"}`)))

	err := apiclient.UpdateRequired(
		426,
		[]byte(`{"type":"AppUpdateRequired","data":{"app_kind":"desktop","min_version":"2.1.0"}}`),
	)
	var update *apiclient.UpdateRequiredError
	require.ErrorAs(t, err, &update)
	assert.Equal(t, "2.1.0", update.MinVersion)

	err = apiclient.UpdateRequired(426, []byte(`not json`))
	require.ErrorAs(t, err, &update)
	assert.Empty(t, update.MinVersion)
	assert.EqualError(t, err, "app update required")
}

func TestAnswered(t *testing.T) {
	assert.False(t, apiclient.Answered(nil))
	assert.False(t, apiclient.Answered(assert.AnError))
	assert.True(t, apiclient.Answered(&apiclient.UpdateRequiredError{}))
}

func TestOlder(t *testing.T) {
	for _, tc := range []struct {
		version, minimum string
		older            bool
	}{
		{"1.3.0", "1.4.0", true},
		{"1.4.0", "1.4.0", false},
		{"v1.4.1", "1.4.0", false},
		{"1.10.0", "1.9.0", false},
		{"0.9.9", "1.0.0", true},
		{"1.4.0-rc.1", "1.4.0", true},
		{"1.4.0+build-7", "1.4.0", false},
		{"1.5.0-rc.1", "1.4.0", false},
		{"dev", "1.4.0", false},
		{"1.3.0", "nonsense", false},
	} {
		assert.Equal(t, tc.older, apiclient.Older(tc.version, tc.minimum), "%s < %s", tc.version, tc.minimum)
	}
}
