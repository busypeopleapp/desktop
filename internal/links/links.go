// Package links reads the links a browser hands to the app: a workspace's
// page, opened in BusyPeople rather than in the browser
// (busypeople://open?url=<the page's address>). Web's pages offer it when
// the app is installed.
package links

import (
	"log/slog"
	"net/url"
	"strings"

	"github.com/busypeopleapp/desktop/internal/workspaces"
)

// Prefix is the start of a link handed to the app; its url parameter is
// the page's address.
const Prefix = "busypeople://open"

// adminLabel is the instance administration's host under the app domain
// (admin.<app domain>): never a workspace.
const adminLabel = "admin"

// Target is where a link goes: a workspace held, at a page of it, or the
// address of a workspace to add, and the page to open once added.
type Target struct {
	// Workspace is the id of the workspace held; empty for one to add.
	Workspace string
	// Path is the page, from /, with its query and fragment; empty for
	// where the workspace was.
	Path string
	// Address is the workspace's address (https://<host>), when not held.
	Address string
}

// Handler follows the busypeople:// URLs the system gives the app, at its
// launch, while it runs, or through a second launch.
type Handler struct {
	// SignIn takes a sign-in's code coming back (busypeople://auth/...),
	// and tells whether it was one.
	SignIn func(raw string) bool
	// Held lists the workspaces added.
	Held func() []workspaces.Entry
	// Follow opens a link's target; Show brings the window to the front.
	Follow func(Target)
	Show   func()
	Log    *slog.Logger
}

// Handle follows one URL: a sign-in's code, or a link to a workspace's
// page. Anything else is ignored.
func (h Handler) Handle(raw string) {
	if h.SignIn(raw) {
		h.Show()
		return
	}
	t, ok := Resolve(raw, h.Held())
	if !ok {
		return
	}
	// Never the page's address: only where it goes.
	h.Log.Info("link followed", "workspace", t.Workspace, "add", t.Address != "")
	h.Follow(t)
}

// SecondLaunch handles a second launch of the app, which the running one
// takes over (Windows and Linux give links to a new process): its window
// comes to the front, and each of the launch's arguments is followed.
func (h Handler) SecondLaunch(args []string) {
	h.Show()
	for _, arg := range args {
		h.Handle(arg)
	}
}

// Resolve reads a link handed to the app against the workspaces held:
// false when it isn't one, its page isn't an https address, or it is the
// app domain of a workspace held, its administration, or deeper than its
// workspaces. A host under no app domain known is a workspace to add:
// adding it checks its configuration (instance.Find).
func Resolve(raw string, held []workspaces.Entry) (Target, bool) {
	link, err := url.Parse(raw)
	if err != nil || link.Scheme+"://"+link.Host != Prefix || strings.Trim(link.Path, "/") != "" {
		return Target{}, false
	}
	page, err := url.Parse(link.Query().Get("url"))
	if err != nil || page.Scheme != "https" || page.Hostname() == "" || page.User != nil {
		return Target{}, false
	}
	host := strings.ToLower(page.Host)
	for _, e := range held {
		if u, errURL := url.Parse(e.URL); errURL == nil && strings.ToLower(u.Host) == host {
			return Target{Workspace: e.ID, Path: path(page)}, true
		}
	}
	if !workspaceHost(strings.ToLower(page.Hostname()), held) {
		return Target{}, false
	}
	return Target{Address: "https://" + host, Path: path(page)}, true
}

// workspaceHost tells whether a host may be a workspace's: a direct
// subdomain of an app domain known, other than its administration, or a
// host under none (its configuration tells, when it is added).
func workspaceHost(host string, held []workspaces.Entry) bool {
	for _, e := range held {
		domain := strings.ToLower(e.AppDomain)
		if domain == "" {
			continue
		}
		if host == domain {
			return false
		}
		if slug, ok := strings.CutSuffix(host, "."+domain); ok {
			return slug != adminLabel && !strings.Contains(slug, ".")
		}
	}
	return true
}

// path is a page's path, with its query and fragment; empty for the
// workspace's home, or a path that could leave it (//host).
func path(page *url.URL) string {
	p := page.EscapedPath()
	if p == "" || p == "/" && page.RawQuery == "" && page.Fragment == "" || strings.HasPrefix(p, "//") {
		return ""
	}
	if page.RawQuery != "" {
		p += "?" + page.RawQuery
	}
	if page.Fragment != "" {
		p += "#" + page.EscapedFragment()
	}
	return p
}
