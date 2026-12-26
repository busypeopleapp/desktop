package licences_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/licences"
)

const wails = "github.com/wailsapp/wails/v3"

func TestList(t *testing.T) {
	root := filepath.Join("..", "..")
	only := map[string]string{
		"darwin":  "github.com/zalando/go-keyring/internal/shellescape",
		"linux":   "github.com/godbus/dbus/v5",
		"windows": "github.com/danieljoos/wincred",
	}
	for system, own := range only {
		t.Run(system, func(t *testing.T) {
			list, err := licences.List(t.Context(), root, system)
			require.NoError(t, err)
			checkList(t, list)

			names := names(list)
			assert.True(t, slices.IsSorted(names))
			assert.Contains(t, names, "Go")
			assert.Contains(t, names, wails)
			for _, name := range names {
				assert.False(t, strings.HasPrefix(name, "github.com/busypeopleapp/"), name)
				assert.False(t, strings.HasPrefix(name, "busypeople.tech/"), name)
			}
			for other, name := range only {
				assert.Equal(t, other == system, slices.Contains(names, name), name)
			}
			assert.Contains(t, names, own)

			again, err := licences.List(t.Context(), root, system)
			require.NoError(t, err)
			assert.Equal(t, list, again)
		})
	}
}

func TestListUnknownSystem(t *testing.T) {
	_, err := licences.List(t.Context(), filepath.Join("..", ".."), "plan9")
	require.ErrorIs(t, err, licences.ErrUnknownSystem)
}

// TestGenerated checks the whole list the page shows (npm, Go, installers),
// written by make generate.
func TestGenerated(t *testing.T) {
	file := filepath.Join("..", "..", "frontend", "src", "generated", "licences.json")
	data, err := os.ReadFile(file)
	require.NoError(t, err, "run make generate first")
	var list []licences.Licence
	require.NoError(t, json.Unmarshal(data, &list))
	checkList(t, list)

	names := names(list)
	assert.Contains(t, names, "react")
	assert.Contains(t, names, "@mediapipe/tasks-vision")
	for _, name := range []string{wails, "@wailsio/runtime"} {
		i := slices.Index(names, name)
		require.GreaterOrEqual(t, i, 0, name)
		assert.Contains(t, list[i].Text, "Lea Anthony", name)
		assert.Contains(t, list[i].Text, "Andrey Sitnik", name)
	}
	for _, name := range names {
		assert.False(t, strings.HasPrefix(name, "@busypeople/"), name)
	}
}

// checkList checks that every entry is complete, and there once.
func checkList(t *testing.T, list []licences.Licence) {
	t.Helper()
	seen := map[string]bool{}
	for _, entry := range list {
		id := entry.Name + "@" + entry.Version
		assert.NotEmpty(t, entry.Name)
		assert.NotEmpty(t, entry.Licence, id)
		assert.NotEmpty(t, strings.TrimSpace(entry.Text), id)
		assert.False(t, seen[id], "%s is there twice", id)
		seen[id] = true
	}
}

func names(list []licences.Licence) []string {
	names := make([]string, 0, len(list))
	for _, entry := range list {
		names = append(names, entry.Name)
	}
	return names
}
