//go:build windows

package device

import (
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/windows"
)

// name is the computer's name (its physical DNS host name, as Settings
// shows it).
func name() string {
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return host
}

// system is Windows, its version and processor (Windows NT 10.0; Win64; x64),
// Windows 11 still telling 10.0 as browsers do.
func system() string {
	v := windows.RtlGetVersion()
	cpu := "Win64; x64"
	if runtime.GOARCH == "arm64" {
		cpu = "ARM64"
	}
	return fmt.Sprintf("Windows NT %d.%d; %s", v.MajorVersion, v.MinorVersion, cpu)
}
