// Package instance finds, from a workspace's address, the BusyPeople
// instance that serves it: its API, its app domain, and the workspace
// itself.
package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/busypeopleapp/desktop/internal/apiclient"
)

// ErrNotWorkspace is an address that is not a workspace of a BusyPeople
// instance: no configuration of the web app there, or not one of its
// workspaces' subdomains.
var ErrNotWorkspace = errors.New("not a BusyPeople workspace")

// scheme is the only scheme of a workspace's address.
const scheme = "https"

// ErrNoSuchWorkspace is a workspace the instance doesn't know.
var ErrNoSuchWorkspace = errors.New("no such workspace")

// Workspace is a workspace and the instance that serves it.
type Workspace struct {
	// ID is the workspace's id.
	ID string `json:"id"`
	// Slug is the workspace's subdomain.
	Slug string `json:"slug"`
	// Name is the workspace's name.
	Name string `json:"name"`
	// URL is the workspace's address (https://<slug>.<app domain>).
	URL string `json:"url"`
	// API is the instance's API address, without a trailing slash.
	API string `json:"api"`
	// AppDomain is the domain the instance's workspaces are subdomains of.
	AppDomain string `json:"appDomain"`
}

// Find reads the instance's configuration at a workspace's address
// (ConfigPath, which says where the API is and the app domain), then asks
// the API for the workspace. The address may lack its scheme (https is assumed)
// and may carry a path. An instance whose API this version of the app
// doesn't speak is an apiclient.ErrIncompatibleVersion.
func Find(ctx context.Context, clients *apiclient.Clients, address string) (Workspace, error) {
	origin, err := Origin(address)
	if err != nil {
		return Workspace{}, err
	}
	cfg, err := readConfig(ctx, clients.HTTP(), origin)
	if err != nil {
		return Workspace{}, err
	}
	host := origin.Hostname()
	slug, ok := strings.CutSuffix(host, "."+cfg.AppDomain)
	// admin.<app domain> is the instance's administration, never a
	// workspace.
	if !ok || slug == "" || slug == "admin" || strings.Contains(slug, ".") {
		return Workspace{}, fmt.Errorf("%w: %s is not a subdomain of %s", ErrNotWorkspace, host, cfg.AppDomain)
	}
	api := strings.TrimRight(cfg.API, "/")
	found, err := clients.WorkspaceBySlug(ctx, api, slug)
	if errors.Is(err, apiclient.ErrNotFound) {
		return Workspace{}, fmt.Errorf("%w: %s", ErrNoSuchWorkspace, slug)
	}
	if err != nil {
		return Workspace{}, err
	}
	return Workspace{
		ID:        found.ID,
		Slug:      slug,
		Name:      found.Name,
		URL:       origin.String(),
		API:       api,
		AppDomain: cfg.AppDomain,
	}, nil
}

// Origin is the https origin of an address typed by the user
// (acme.busypeople.app, https://acme.busypeople.app/tasks...).
func Origin(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = scheme + "://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return nil, fmt.Errorf("%w: %q is not an address", ErrNotWorkspace, address)
	}
	if u.Scheme != scheme {
		return nil, fmt.Errorf("%w: %s is not https", ErrNotWorkspace, u.Host)
	}
	return &url.URL{Scheme: scheme, Host: strings.ToLower(u.Host)}, nil
}

// ConfigPath is where every host of a BusyPeople web app (its app domain,
// its workspaces) serves the instance's configuration, as JSON.
const ConfigPath = "/.well-known/busypeople.json"

// config is the configuration a web app serves at ConfigPath. Its version,
// optional, is left out: nothing here may depend on it.
type config struct {
	// API is the API's origin (https://api.example.com), no path.
	API string `json:"api_url"`
	// AppDomain is the domain the workspaces are subdomains of.
	AppDomain string `json:"app_domain"`
}

// readConfig reads the configuration at a workspace's origin: missing,
// unreadable or incomplete, it is not a workspace.
func readConfig(ctx context.Context, client *http.Client, origin *url.URL) (config, error) {
	raw, err := get(ctx, client, origin.JoinPath(ConfigPath).String())
	if err != nil {
		return config{}, fmt.Errorf("%w: no BusyPeople configuration at %s: %w", ErrNotWorkspace, origin.Host, err)
	}
	var cfg config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return config{}, fmt.Errorf("%w: no BusyPeople configuration at %s: %w", ErrNotWorkspace, origin.Host, err)
	}
	cfg.AppDomain = strings.ToLower(cfg.AppDomain)
	api, err := url.Parse(cfg.API)
	if err != nil || api.Scheme != scheme || api.Host == "" || cfg.AppDomain == "" {
		return config{}, fmt.Errorf("%w: incomplete BusyPeople configuration at %s", ErrNotWorkspace, origin.Host)
	}
	return cfg, nil
}

// maxBody is the most read of the configuration, a few fields.
const maxBody = 64 << 10

// get reads an answer, which must be a 200.
func get(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", address, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, maxBody))
}
