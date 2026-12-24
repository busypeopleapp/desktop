package links_test

import (
	"log/slog"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/busypeopleapp/desktop/internal/links"
	"github.com/busypeopleapp/desktop/internal/workspaces"
)

func link(page string) string {
	return links.Prefix + "?url=" + url.QueryEscape(page)
}

func TestResolve(t *testing.T) {
	held := []workspaces.Entry{
		{ID: "w1", URL: "https://acme.example.test", AppDomain: "example.test"},
		{ID: "w2", URL: "https://team.example.org:8443"},
	}

	t.Run("a page of a workspace held", func(t *testing.T) {
		for page, want := range map[string]links.Target{
			"https://acme.example.test/projects/web/tasks/12": {Workspace: "w1", Path: "/projects/web/tasks/12"},
			"https://ACME.example.test/chats/c1?thread=t2#m3": {Workspace: "w1", Path: "/chats/c1?thread=t2#m3"},
			"https://acme.example.test":                       {Workspace: "w1"},
			"https://acme.example.test/":                      {Workspace: "w1"},
			"https://acme.example.test/?tab=mine":             {Workspace: "w1", Path: "/?tab=mine"},
			"https://acme.example.test/documents/a%20b":       {Workspace: "w1", Path: "/documents/a%20b"},
			"https://acme.example.test//evil.example.org/x":   {Workspace: "w1"},
			"https://team.example.org:8443/calendar":          {Workspace: "w2", Path: "/calendar"},
		} {
			got, ok := links.Resolve(link(page), held)
			assert.True(t, ok, page)
			assert.Equal(t, want, got, page)
		}
	})

	t.Run("a workspace not held: its address, to add it, and its page", func(t *testing.T) {
		for page, want := range map[string]links.Target{
			"https://other.example.test/projects/web/tasks/12?tab=a#c": {
				Address: "https://other.example.test", Path: "/projects/web/tasks/12?tab=a#c",
			},
			"https://team.example.org/calendar": {Address: "https://team.example.org", Path: "/calendar"}, // another port
			// Under no app domain known: its configuration tells, once added.
			"https://acme.elsewhere.test": {Address: "https://acme.elsewhere.test"},
		} {
			got, ok := links.Resolve(link(page), held)
			assert.True(t, ok, page)
			assert.Equal(t, want, got, page)
		}
	})

	t.Run("not a workspace of an app domain known", func(t *testing.T) {
		for _, page := range []string{
			"https://example.test/tasks",           // the app domain itself
			"https://EXAMPLE.test",                 // in capitals
			"https://admin.example.test/instance",  // its administration
			"https://a.b.example.test/x",           // deeper than its workspaces
			"https://admin.example.test:443/users", // with a port
		} {
			_, ok := links.Resolve(link(page), held)
			assert.False(t, ok, page)
		}
	})

	t.Run("not a link to open", func(t *testing.T) {
		for _, raw := range []string{
			"busypeople://auth/callback?code=x",
			"busypeople://open/more?url=" + url.QueryEscape("https://acme.example.test"),
			"https://acme.example.test/x",
			links.Prefix,
			link("http://acme.example.test/x"),
			link("javascript:alert(1)"),
			link("https://user:pass@acme.example.test/x"),
			link("https:///x"),
			"busypeople://open?url=%zz",
		} {
			_, ok := links.Resolve(raw, held)
			assert.False(t, ok, raw)
		}
	})
}

// handler is a links.Handler on fakes: what it did.
type handler struct {
	links.Handler

	signedIn []string
	followed []links.Target
	shown    int
}

func newHandler() *handler {
	h := &handler{}
	h.Handler = links.Handler{
		SignIn: func(raw string) bool {
			if raw == "busypeople://auth/callback?code=x" {
				h.signedIn = append(h.signedIn, raw)
				return true
			}
			return false
		},
		Held: func() []workspaces.Entry {
			return []workspaces.Entry{{ID: "w1", URL: "https://acme.example.test", AppDomain: "example.test"}}
		},
		Follow: func(t links.Target) { h.followed = append(h.followed, t) },
		Show:   func() { h.shown++ },
		Log:    slog.New(slog.DiscardHandler),
	}
	return h
}

func TestHandler_Handle(t *testing.T) {
	t.Run("a sign-in's code", func(t *testing.T) {
		h := newHandler()
		h.Handle("busypeople://auth/callback?code=x")
		assert.Equal(t, []string{"busypeople://auth/callback?code=x"}, h.signedIn)
		assert.Equal(t, 1, h.shown)
		assert.Empty(t, h.followed)
	})

	t.Run("a page of a workspace held", func(t *testing.T) {
		h := newHandler()
		h.Handle(link("https://acme.example.test/chats/c1"))
		assert.Equal(t, []links.Target{{Workspace: "w1", Path: "/chats/c1"}}, h.followed)
	})

	t.Run("a workspace to add", func(t *testing.T) {
		h := newHandler()
		h.Handle(link("https://globex.example.test/tasks/3"))
		assert.Equal(t, []links.Target{{Address: "https://globex.example.test", Path: "/tasks/3"}}, h.followed)
	})

	t.Run("anything else", func(t *testing.T) {
		h := newHandler()
		h.Handle("https://acme.example.test/x")
		h.Handle(link("https://admin.example.test"))
		assert.Empty(t, h.followed)
		assert.Zero(t, h.shown)
	})
}

func TestHandler_SecondLaunch(t *testing.T) {
	h := newHandler()

	// Windows and Linux start the app again with the link: the running
	// one takes it, its window in front.
	h.SecondLaunch([]string{"/opt/BusyPeople/BusyPeople", link("https://acme.example.test/calendar")})

	assert.Equal(t, 1, h.shown)
	assert.Equal(t, []links.Target{{Workspace: "w1", Path: "/calendar"}}, h.followed)
}
