package workspaces_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/workspaces"
)

func TestRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "BusyPeople", "workspaces.json")
	r, err := workspaces.Open(path)
	require.NoError(t, err)
	assert.Empty(t, r.List())

	a := workspaces.Entry{ID: "a", Name: "A", Email: "a@x"}
	b := workspaces.Entry{ID: "b", Name: "B"}
	require.NoError(t, r.Put(a))
	require.NoError(t, r.Put(b))
	a.Email = "a2@x"
	require.NoError(t, r.Put(a)) // updated in place

	again, err := workspaces.Open(path)
	require.NoError(t, err)
	assert.Equal(t, []workspaces.Entry{a, b}, again.List())

	got, err := again.Get("b")
	require.NoError(t, err)
	assert.Equal(t, b, got)

	// The user's initials and color stay when a sign-in updates it.
	require.NoError(t, again.Customize("b", "B1", "#AA0000"))
	require.NoError(t, again.Put(b))
	got, err = again.Get("b")
	require.NoError(t, err)
	assert.Equal(t, "B1", got.Initials)
	assert.Equal(t, "#AA0000", got.Color)
	require.ErrorIs(t, again.Customize("x", "", ""), workspaces.ErrNotFound)
	require.NoError(t, again.Customize("b", "", ""))
	b, err = again.Get("b")
	require.NoError(t, err)

	c := workspaces.Entry{ID: "c", Name: "C"}
	require.NoError(t, again.Put(c))
	require.NoError(t, again.Move("c", 0))
	assert.Equal(t, []workspaces.Entry{c, a, b}, again.List())
	require.NoError(t, again.Move("c", 99))
	assert.Equal(t, []workspaces.Entry{a, b, c}, again.List())
	require.NoError(t, again.Move("b", -1))
	moved, err := workspaces.Open(path)
	require.NoError(t, err)
	assert.Equal(t, []workspaces.Entry{b, a, c}, moved.List(), "kept")
	require.ErrorIs(t, again.Move("x", 0), workspaces.ErrNotFound)
	require.NoError(t, again.Remove("c"))

	require.NoError(t, again.Remove("a"))
	require.ErrorIs(t, again.Remove("a"), workspaces.ErrNotFound)
	_, err = again.Get("a")
	require.ErrorIs(t, err, workspaces.ErrNotFound)

	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}
