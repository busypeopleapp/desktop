package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
)

// maxLogSize is the size past which the log file starts again at launch.
const maxLogSize = 5 << 20

// newLogger logs to the standard error and to the app's log file, which
// the user can send (Console.app shows it on macOS). Never a token: see
// the wails-services skill.
func newLogger() *slog.Logger {
	out := io.Writer(os.Stderr)
	if f, err := openLogFile(); err == nil {
		out = io.MultiWriter(os.Stderr, f)
	}
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// logPath is the log file: ~/Library/Logs/BusyPeople/BusyPeople.log on
// macOS, BusyPeople/logs/BusyPeople.log in the user's cache folder
// elsewhere.
func logPath() (string, error) {
	if runtime.GOOS == goosMacOS {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Logs", "BusyPeople", "BusyPeople.log"), nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "BusyPeople", "logs", "BusyPeople.log"), nil
}

// openLogFile opens the log file (logPath). Past maxLogSize, it starts
// again.
func openLogFile() (*os.File, error) {
	path, err := logPath()
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, statErr := os.Stat(path); statErr == nil && info.Size() > maxLogSize {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	return os.OpenFile(path, flags, 0o600)
}
