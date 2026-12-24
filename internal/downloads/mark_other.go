//go:build !darwin && !windows

package downloads

// markDownloaded: Linux has no mark that its desktops check.
func markDownloaded(string) {}

// finished: nothing to tell.
func finished(string) {}

func knownDownloads() (string, error) { return "", nil }
