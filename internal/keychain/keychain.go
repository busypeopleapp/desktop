// Package keychain keeps the workspaces' session tokens in the system's
// keychain (macOS Keychain, Windows Credential Manager, the Secret Service
// on Linux), never in a file or in the webview.
package keychain

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// ErrNotFound is a workspace with no token kept.
var ErrNotFound = errors.New("no token kept")

// service names the app's items in the keychain.
const service = "BusyPeople"

// Keychain keeps one token per workspace, by its id.
type Keychain struct{}

// New returns the system's keychain.
func New() *Keychain {
	return &Keychain{}
}

// Get returns a workspace's token, or ErrNotFound.
func (*Keychain) Get(workspace string) (string, error) {
	token, err := keyring.Get(service, workspace)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return token, err
}

// Set keeps a workspace's token, replacing the one before.
func (*Keychain) Set(workspace, token string) error {
	return keyring.Set(service, workspace, token)
}

// Delete forgets a workspace's token; none kept is not an error.
func (*Keychain) Delete(workspace string) error {
	err := keyring.Delete(service, workspace)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
