package downloads

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DefaultDir is the user's Downloads folder: ~/Downloads, or on Linux
// XDG_DOWNLOAD_DIR when user-dirs.dirs sets it (the folder's name follows
// the language there). Windows has its own (dir_windows.go).
func DefaultDir() (string, error) {
	if runtime.GOOS == "windows" {
		return knownDownloads()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "linux" {
		if dir := xdgDownloads(home); dir != "" {
			return dir, nil
		}
	}
	return filepath.Join(home, "Downloads"), nil
}

// xdgDownloads reads XDG_DOWNLOAD_DIR in ~/.config/user-dirs.dirs.
func xdgDownloads(home string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	f, err := os.Open(filepath.Join(config, "user-dirs.dirs")) //nolint:gosec // the user's own settings

	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		value, ok := strings.CutPrefix(strings.TrimSpace(s.Text()), "XDG_DOWNLOAD_DIR=")
		if !ok {
			continue
		}
		value = strings.Trim(value, `"`)
		value = strings.Replace(value, "$HOME", home, 1)
		if filepath.IsAbs(value) && value != home {
			return value
		}
	}
	return ""
}
