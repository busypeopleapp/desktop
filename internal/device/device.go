// Package device names this computer to the API: its name, as the user set it
// in their system (Julien's MacBook Pro), and its system, in the User-Agent.
// The server shows them in the user's sessions list, so the user can tell the
// sessions of their computers apart. Transport sets both on the app's calls to
// the API and on the page's requests the app sends.
//
// The name often carries the user's real name: it goes only to the user's own
// instances, and is never logged.
package device

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// Header names the device (X-BusyPeople-Device, in its canonical form),
// percent-encoded: servers after v1.7.0 read it, older ones ignore it.
const Header = "X-Busypeople-Device"

// Transport sets the User-Agent and the device's name on every request.
type Transport struct {
	// Base sends the requests; http.DefaultTransport when nil.
	Base http.RoundTripper
	// UserAgent replaces the request's User-Agent.
	UserAgent string
	// Name is the device's name: cleaned, and no header when empty.
	Name string
}

// RoundTrip sends a copy of the request with the headers.
func (t *Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if t.UserAgent != "" {
		r.Header.Set("User-Agent", t.UserAgent)
	}
	if name := clean(t.Name); name != "" {
		r.Header.Set(Header, url.PathEscape(name))
	} else {
		r.Header.Del(Header)
	}
	return t.base().RoundTrip(r)
}

// CloseIdleConnections closes the base's connections kept open but not in
// use: [http.Client.CloseIdleConnections] calls it.
func (t *Transport) CloseIdleConnections() {
	if c, ok := t.base().(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// Name returns the device's name as the user set it in their system; empty
// when there is none.
func Name() string {
	return clean(name())
}

// UserAgent returns the app's User-Agent for a version: its name and version,
// then its system as browsers tell theirs, from which the server reads it
// (BusyPeople/1.4.2 (Macintosh; Mac OS X 26.7)).
func UserAgent(version string) string {
	return "BusyPeople/" + version + " (" + system() + ")"
}

// base is what sends the requests.
func (t *Transport) base() http.RoundTripper {
	if t.Base == nil {
		return http.DefaultTransport
	}
	return t.Base
}

// clean trims a name and drops its control characters.
func clean(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
}
