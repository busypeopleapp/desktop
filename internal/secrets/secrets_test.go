package secrets_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/secrets"
)

var errNotFound = errors.New("not found")

// keychain is a fake keychain.
type keychain map[string]string

func (k keychain) Get(account string) (string, error) {
	v, ok := k[account]
	if !ok {
		return "", errNotFound
	}
	return v, nil
}

func (k keychain) Set(account, value string) error {
	k[account] = value
	return nil
}

func newStore(path string, keys keychain) *secrets.Store {
	return secrets.New(
		path,
		keys,
		func(err error) bool { return errors.Is(err, errNotFound) },
		slog.New(slog.DiscardHandler),
	)
}

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "e2ee.json")
	keys := keychain{}
	s := newStore(path, keys)

	got, err := s.Get("device")
	require.NoError(t, err)
	assert.Nil(t, got)

	require.NoError(t, s.Put("device", []byte("secret keys")))
	got, err = s.Get("device")
	require.NoError(t, err)
	assert.Equal(t, []byte("secret keys"), got)
	assert.Contains(t, keys, secrets.KeyAccount)

	// Only ciphertext on the disk.
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "secret keys")

	// Kept: a store opened again reads it.
	got, err = newStore(path, keys).Get("device")
	require.NoError(t, err)
	assert.Equal(t, []byte("secret keys"), got)

	require.NoError(t, s.Remove("device"))
	got, err = s.Get("device")
	require.NoError(t, err)
	assert.Nil(t, got)
	require.NoError(t, s.Remove("device"))
}

func TestStore_BoundToItsName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "e2ee.json")
	keys := keychain{}
	require.NoError(t, newStore(path, keys).Put("a", []byte("one")))

	// A record moved under another name doesn't open.
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	moved := []byte(`{"b":` + string(data[len(`{"a":`):]))
	require.NoError(t, os.WriteFile(path, moved, 0o600))
	got, err := newStore(path, keys).Get("b")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestStore_KeyLost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "e2ee.json")
	require.NoError(t, newStore(path, keychain{}).Put("device", []byte("x")))

	// Another keychain (the key gone): the records are lost, not an error.
	got, err := newStore(path, keychain{}).Get("device")
	require.NoError(t, err)
	assert.Nil(t, got)
}
