// Package workspaces keeps the list of workspaces added to the app, in the
// order the user gave them, in a JSON file of the user's configuration
// folder. Their tokens are not there: see package keychain.
package workspaces

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/busypeopleapp/desktop/internal/instance"
)

// ErrNotFound is a workspace not in the list.
var ErrNotFound = errors.New("workspace not added")

// Entry is a workspace added to the app, and who is signed in to it.
type Entry struct {
	instance.Workspace

	// UserID is the signed-in user's id.
	UserID string `json:"userId"`
	// Email is the signed-in user's email.
	Email string `json:"email"`
	// Initials are the user's for it, on the rail; empty for its name's.
	Initials string `json:"initials,omitempty"`
	// Color is the user's for it, on the rail (#RRGGBB); empty for none.
	Color string `json:"color,omitempty"`
}

// Registry is the list of workspaces, kept in a file. Its methods are safe
// for concurrent use.
type Registry struct {
	mu      sync.Mutex
	path    string
	entries []Entry
}

// Open reads the list from a file; a missing file is an empty list.
func Open(path string) (*Registry, error) {
	r := &Registry{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &r.entries); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// DefaultPath is where the list is kept: BusyPeople/workspaces.json in the
// user's configuration folder.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "BusyPeople", "workspaces.json"), nil
}

// List returns the workspaces, in order.
func (r *Registry) List() []Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.entries)
}

// Get returns a workspace by its id.
func (r *Registry) Get(id string) (Entry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return Entry{}, ErrNotFound
	}
	return r.entries[i], nil
}

// Put adds a workspace at the end, or updates it in place when it is
// already there (keeping the user's initials and color: a sign-in knows
// none), and saves the list.
func (r *Registry) Put(e Entry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := slices.Clone(r.entries)
	if i := r.index(e.ID); i >= 0 {
		if e.Initials == "" && e.Color == "" {
			e.Initials, e.Color = next[i].Initials, next[i].Color
		}
		next[i] = e
	} else {
		next = append(next, e)
	}
	return r.save(next)
}

// Remove takes a workspace out of the list and saves it.
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return ErrNotFound
	}
	return r.save(slices.Delete(slices.Clone(r.entries), i, i+1))
}

// Customize sets the user's initials and color for a workspace (empty for
// the defaults), and saves the list.
func (r *Registry) Customize(id, initials, color string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return ErrNotFound
	}
	next := slices.Clone(r.entries)
	next[i].Initials, next[i].Color = initials, color
	return r.save(next)
}

// Move puts a workspace at index to of the list (0 first; past the end,
// last), the others keeping their order, and saves it.
func (r *Registry) Move(id string, to int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.index(id)
	if i < 0 {
		return ErrNotFound
	}
	e := r.entries[i]
	next := slices.Delete(slices.Clone(r.entries), i, i+1)
	to = min(max(to, 0), len(next))
	return r.save(slices.Insert(next, to, e))
}

func (r *Registry) index(id string) int {
	return slices.IndexFunc(r.entries, func(e Entry) bool { return e.ID == id })
}

// save writes the list through a temporary file, so a crash never leaves
// half a file, then keeps it.
func (r *Registry) save(entries []Entry) error {
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(r.path), ".workspaces-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), r.path); err != nil {
		return err
	}
	r.entries = entries
	return nil
}
