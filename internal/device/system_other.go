//go:build !darwin && !windows && !linux

package device

import (
	"os"
	"runtime"
)

// name is the computer's host name.
func name() string {
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return host
}

// system is the operating system and the processor.
func system() string {
	return runtime.GOOS + " " + arch()
}
