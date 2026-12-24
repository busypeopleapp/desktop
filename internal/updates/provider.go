package updates

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"
)

// The channels: stable for everyone, beta for those who chose it.
const (
	ChannelStable = "stable"
	ChannelBeta   = "beta"
)

// ManifestURL is where BusyPeople's release pipeline publishes each
// channel's signed manifest: the desktop repository's rolling "updates"
// release. A build made elsewhere sets its own (main.updatesURL).
const ManifestURL = "https://github.com/busypeopleapp/desktop/releases/download/updates/{{channel}}.json"

// Channels reads the manifest of the channel the user is on, asked at each
// check: switching to beta and back needs no restart. It is the updater's
// one provider.
type Channels struct {
	beta      func() bool
	providers map[string]updater.Provider

	mu   sync.Mutex
	from updater.Provider
}

// NewChannels makes the provider: url holds {{channel}}, replaced by the
// channel's name (ManifestURL, or a test server's); beta tells whether the
// user chose the beta channel.
func NewChannels(url string, beta func() bool) (*Channels, error) {
	if !strings.Contains(url, "{{channel}}") {
		return nil, errors.New("updates: the manifest URL needs {{channel}}")
	}
	c := &Channels{beta: beta, providers: map[string]updater.Provider{}}
	for _, ch := range []string{ChannelStable, ChannelBeta} {
		p, err := endpoint.New(endpoint.Config{URL: url, Channel: ch})
		if err != nil {
			return nil, err
		}
		c.providers[ch] = p
	}
	return c, nil
}

// Name names the provider in the updater's logs.
func (c *Channels) Name() string { return "busypeople" }

// Check reads the manifest of the user's channel.
func (c *Channels) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	p := c.providers[c.Channel()]
	c.mu.Lock()
	c.from = p
	c.mu.Unlock()
	return p.Check(ctx, req)
}

// Download downloads from the channel whose manifest gave the release.
func (c *Channels) Download(
	ctx context.Context, r *updater.Release, dst io.Writer, onProgress func(written, total int64),
) error {
	c.mu.Lock()
	p := c.from
	c.mu.Unlock()
	if p == nil {
		return errors.New("updates: download before a check")
	}
	return p.Download(ctx, r, dst, onProgress)
}

// Channel is the channel the user is on.
func (c *Channels) Channel() string {
	if c.beta != nil && c.beta() {
		return ChannelBeta
	}
	return ChannelStable
}
