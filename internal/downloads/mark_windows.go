//go:build windows

package downloads

import (
	"os"

	"golang.org/x/sys/windows"
)

// markDownloaded marks a file as downloaded from the internet (its Mark of
// the Web), as browsers do, so SmartScreen and Office check it.
func markDownloaded(path string) {
	_ = os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}

// finished: nothing to tell on Windows.
func finished(string) {}

// knownDownloads is the user's Downloads folder, wherever they moved it.
func knownDownloads() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
}
