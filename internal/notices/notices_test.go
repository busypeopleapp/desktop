package notices_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/notices"
)

func TestWrite(t *testing.T) {
	page := fstest.MapFS{notices.File: {Data: []byte("packages\n")}}
	appImage := t.TempDir()
	doc := filepath.Join(appImage, "usr", "share", "doc", "BusyPeople")
	require.NoError(t, os.MkdirAll(doc, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(doc, "SYSTEM_LIBRARIES.txt"), []byte("libraries\n"), 0o600))

	for name, tc := range map[string]struct{ appDir, want string }{
		"installed":                  {"", "packages\n"},
		"AppImage":                   {appImage, "packages\nlibraries\n"},
		"AppImage without libraries": {t.TempDir(), "packages\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "BusyPeople")
			for range 2 { // opened again: written over
				path, err := notices.Write(page, tc.appDir, dir)
				require.NoError(t, err)
				assert.Equal(t, filepath.Join(dir, notices.File), path)
				got, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, tc.want, string(got))
			}
		})
	}
}

func TestWriteWithoutText(t *testing.T) {
	_, err := notices.Write(fstest.MapFS{}, "", t.TempDir())
	require.ErrorIs(t, err, fs.ErrNotExist)
}
