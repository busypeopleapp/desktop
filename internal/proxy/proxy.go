// Package proxy sends the page's requests to a workspace's API with the
// session's token, which the page never sees: the token is added to the
// requests and removed from the answers.
package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"busypeople.tech/server/pkg/api"

	"github.com/busypeopleapp/desktop/internal/device"
)

// ErrBadPath is a request of the page for something else than a path of
// the workspace's API.
var ErrBadPath = errors.New("not a path of the API")

// Request is a request of the page to the API.
type Request struct {
	// Method is the HTTP method.
	Method string `json:"method"`
	// Path is the path from the API's root, with its query (/tasks?x=1).
	Path string `json:"path"`
	// Headers are the request's headers; the session's, the client's and
	// the workspace's are set by the app.
	Headers map[string]string `json:"headers"`
	// Body is the request's body.
	Body []byte `json:"body"`
}

// Response is the API's answer to a request of the page.
type Response struct {
	// Status is the HTTP status.
	Status int `json:"status"`
	// Headers are the answer's headers, each with its first value.
	Headers map[string]string `json:"headers"`
	// Body is the answer's body, without any session token.
	Body []byte `json:"body"`
}

// Target is where a request goes: a workspace of an API, with the session.
type Target struct {
	// API is the API's address, without a trailing slash.
	API string
	// Workspace is the workspace's id.
	Workspace string
	// Token is the session's token; none when signed out.
	Token string
}

// Proxy sends the page's requests.
type Proxy struct {
	http *http.Client
	name string
}

// New makes a proxy over an HTTP client, naming the app to the API as name
// (desktop/<version>).
func New(httpClient *http.Client, name string) *Proxy {
	return &Proxy{http: httpClient, name: name}
}

// Do sends a request of the page to the workspace's API with the session's
// token, and returns the answer without any session token in it. Any status
// is an answer; only a request that can't be sent is an error.
func (p *Proxy) Do(ctx context.Context, to Target, req Request) (Response, error) {
	if !apiPath(req.Path) {
		return Response{}, fmt.Errorf("%w: %q", ErrBadPath, req.Path)
	}
	var reader io.Reader
	if req.Body != nil {
		reader = bytes.NewReader(req.Body)
	}
	r, err := http.NewRequestWithContext(ctx, req.Method, to.API+req.Path, reader)
	if err != nil {
		return Response{}, err
	}
	for k, v := range req.Headers {
		if !reserved(k) {
			r.Header.Set(k, v)
		}
	}
	r.Header.Set(api.HeaderClient, p.name)
	r.Header.Set(api.HeaderWorkspace, to.Workspace)
	if to.Token != "" {
		r.Header.Set("Authorization", "Bearer "+to.Token)
	}
	res, err := p.http.Do(r)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return Response{}, err
	}
	out := Response{Status: res.StatusCode, Headers: map[string]string{}, Body: withoutToken(body)}
	for k, v := range res.Header {
		out.Headers[strings.ToLower(k)] = v[0]
	}
	if len(out.Body) != len(body) {
		delete(out.Headers, "content-length")
	}
	return out, nil
}

// reserved tells the headers the app sets, never the page.
func reserved(header string) bool {
	switch strings.ToLower(header) {
	case "authorization",
		"cookie",
		"host",
		"content-length",
		"user-agent",
		strings.ToLower(device.Header),
		strings.ToLower(api.HeaderClient),
		strings.ToLower(api.HeaderWorkspace):
		return true
	default:
		return false
	}
}

// apiPath tells whether a path is one of the API's: from its root, with no
// host, no scheme and no way up.
func apiPath(p string) bool {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(p, `\`) {
		return false
	}
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return false
	}
	for seg := range strings.SplitSeq(u.Path, "/") {
		if seg == ".." || seg == "." {
			return false
		}
	}
	return true
}

// withoutToken removes the session's token from a JSON answer that carries
// one (the answers of /sessions: {"session": {"token": ...}}). Any other
// body is returned as it is.
func withoutToken(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"token"`)) {
		return body
	}
	var answer map[string]json.RawMessage
	if json.Unmarshal(body, &answer) != nil {
		return body
	}
	raw, ok := answer["session"]
	if !ok {
		return body
	}
	var session map[string]json.RawMessage
	if json.Unmarshal(raw, &session) != nil {
		return body
	}
	if _, ok = session["token"]; !ok {
		return body
	}
	delete(session, "token")
	answer["session"], _ = json.Marshal(session)
	out, err := json.Marshal(answer)
	if err != nil {
		return body
	}
	return out
}
