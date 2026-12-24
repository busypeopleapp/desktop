package device_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/device"
	"github.com/busypeopleapp/desktop/internal/proxy"
	"github.com/busypeopleapp/desktop/internal/testserver"
)

const apiURL = "https://" + testserver.APIHost

// client is the fake instance's client, through a device.Transport.
func client(srv *testserver.Server, name string) *http.Client {
	c := srv.Client()
	c.Transport = &device.Transport{
		Base:      c.Transport,
		UserAgent: "BusyPeople/1.4.2 (Macintosh; Mac OS X 26.7)",
		Name:      name,
	}
	return c
}

func TestTransport(t *testing.T) {
	t.Run("the sign-in and the refresh name the device, percent-encoded", func(t *testing.T) {
		srv := testserver.New(t)
		c := apiclient.New(client(srv, "Julien’s MacBook Pro"), "desktop/1.4.2")
		srv.AddCode("c0de", testserver.Challenge("the-verifier"))

		s, err := c.Trade(t.Context(), apiURL, testserver.WorkspaceID, "c0de", "the-verifier")
		require.NoError(t, err)
		_, err = c.Refresh(t.Context(), apiURL, testserver.WorkspaceID, s.Token)
		require.NoError(t, err)

		require.NotEmpty(t, srv.Requests)
		for _, r := range srv.Requests {
			assert.Equal(t, "Julien%E2%80%99s%20MacBook%20Pro", r.Header.Get(device.Header), r.URL.Path)
			assert.Equal(t, "BusyPeople/1.4.2 (Macintosh; Mac OS X 26.7)", r.Header.Get("User-Agent"), r.URL.Path)
		}
	})

	t.Run("the page's requests carry them, never the page's own", func(t *testing.T) {
		srv := testserver.New(t)
		srv.AddToken("tok")
		p := proxy.New(client(srv, "Mac"), "desktop/1.4.2")

		_, err := p.Do(
			t.Context(),
			proxy.Target{API: apiURL, Workspace: testserver.WorkspaceID, Token: "tok"},
			proxy.Request{
				Method:  "GET",
				Path:    "/sessions",
				Headers: map[string]string{device.Header: "Someone else", "User-Agent": "Mozilla/5.0"},
			},
		)
		require.NoError(t, err)
		last := srv.Requests[len(srv.Requests)-1]
		assert.Equal(t, "Mac", last.Header.Get(device.Header))
		assert.Equal(t, "BusyPeople/1.4.2 (Macintosh; Mac OS X 26.7)", last.Header.Get("User-Agent"))
	})

	t.Run("a name cleaned to nothing sends no header", func(t *testing.T) {
		srv := testserver.New(t)
		c := apiclient.New(client(srv, " \t\x00\n "), "desktop/1.4.2")
		_, err := c.WorkspaceBySlug(t.Context(), apiURL, testserver.Slug)
		require.NoError(t, err)
		for _, r := range srv.Requests {
			assert.NotContains(t, r.Header, device.Header)
		}
	})

	t.Run("control characters are dropped", func(t *testing.T) {
		srv := testserver.New(t)
		c := apiclient.New(client(srv, " Mac\x07Book\n"), "desktop/1.4.2")
		_, err := c.WorkspaceBySlug(t.Context(), apiURL, testserver.Slug)
		require.NoError(t, err)
		assert.Equal(t, "MacBook", srv.Requests[0].Header.Get(device.Header))
	})
}

func TestTransport_CloseIdleConnections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	c := &http.Client{Transport: &device.Transport{Base: &http.Transport{}}}

	// get tells whether a request went on a connection kept from before.
	get := func() bool {
		var reused bool
		ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) { reused = info.Reused },
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, http.NoBody)
		require.NoError(t, err)
		res, err := c.Do(req)
		require.NoError(t, err)
		_, err = io.Copy(io.Discard, res.Body)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		return reused
	}

	assert.False(t, get())
	assert.True(t, get(), "the connection is kept")
	c.CloseIdleConnections()
	assert.False(t, get(), "the connection kept was closed")
}

func TestUserAgent(t *testing.T) {
	ua := device.UserAgent("1.4.2")
	assert.Regexp(t, `^BusyPeople/1\.4\.2 \(.+\)$`, ua)
	// The markers the server reads the system from.
	switch runtime.GOOS {
	case "darwin":
		assert.Contains(t, ua, "Macintosh; Mac OS X")
	case "windows":
		assert.Contains(t, ua, "Windows NT ")
	case "linux":
		assert.Contains(t, ua, "Linux")
	}
}

func TestName(t *testing.T) {
	name := device.Name()
	assert.NotRegexp(t, `[\x00-\x1f\x7f]`, name)
	assert.Equal(t, strings.TrimSpace(name), name)
}
