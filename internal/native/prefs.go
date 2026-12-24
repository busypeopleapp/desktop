package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Status is the status the user chose, in every workspace.
type Status string

// The statuses the user chooses.
const (
	StatusOnline Status = "online"
	StatusAway   Status = "away"
	StatusDND    Status = "dnd"
)

// Prefs are the user's choices about the app around the pages, kept in a
// file (preferences.json beside the workspaces' list). Start at login is
// the system's, never kept here.
type Prefs struct {
	// PausedUntil is when the paused notifications come back; zero when
	// they aren't paused.
	PausedUntil time.Time `json:"pausedUntil,omitzero"`
	// Status is the status the user chose; empty is online.
	Status Status `json:"status,omitempty"`
	// HideDock hides the app's icon in the Dock (macOS): the menu bar's
	// icon stays.
	HideDock bool `json:"hideDock,omitempty"`
	// StartWith is the workspace the window opens at startup; empty is the
	// last one used.
	StartWith string `json:"startWith,omitempty"`
	// LastUsed is the workspace the window showed last.
	LastUsed string `json:"lastUsed,omitempty"`
	// BetaUpdates puts the app on the beta channel of the updates.
	BetaUpdates bool `json:"betaUpdates,omitempty"`
}

// LoadPrefs reads the preferences kept at path; none yet is the defaults.
func LoadPrefs(path string) (Prefs, error) {
	var p Prefs
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return Prefs{}, fmt.Errorf("failed to read the preferences: %w", err)
	}
	return p, nil
}

// save writes the preferences at path, replacing the file at once.
func (p Prefs) save(path string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
