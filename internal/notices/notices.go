// Package notices gives the licenses of the third-party software the app
// ships as a file a person can open, without signing in: the page holds it
// (frontend/scripts/licenses.ts writes it), as do the installers.
package notices

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// File is the text's name, at the root of the built page.
	File = "THIRD_PARTY_LICENSES.txt"
	// systemLibraries is, in an AppImage, the text of the system's
	// libraries it brings (build/linux/appimage/system-licenses.sh).
	systemLibraries = "usr/share/doc/BusyPeople/SYSTEM_LIBRARIES.txt"
)

// Write writes the text in dir and returns its path. page is the built
// page; appDir is where the AppImage running is mounted (APPDIR), empty
// elsewhere.
func Write(page fs.FS, appDir, dir string) (string, error) {
	text, err := fs.ReadFile(page, File)
	if err != nil {
		return "", fmt.Errorf("read the licenses: %w", err)
	}
	if appDir != "" {
		libraries, readErr := os.ReadFile(filepath.Join(appDir, filepath.FromSlash(systemLibraries)))
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			return "", fmt.Errorf("read the system libraries' licenses: %w", readErr)
		}
		text = append(text, libraries...)
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("make the licenses' folder: %w", err)
	}
	path := filepath.Join(dir, File)
	//nolint:gosec // dir is the caller's own folder, the name is ours.
	if err = os.WriteFile(path, text, 0o600); err != nil {
		return "", fmt.Errorf("write the licenses: %w", err)
	}
	return path, nil
}
