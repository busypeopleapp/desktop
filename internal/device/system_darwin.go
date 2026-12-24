//go:build darwin

package device

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// name is the computer's name of the Sharing settings (Julien's MacBook Pro),
// else its host name without .local.
func name() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--get", "ComputerName").Output(); err == nil {
		if n := strings.TrimSpace(string(out)); n != "" {
			return n
		}
	}
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(host, ".local")
}

// system is macOS and its version (Macintosh; Mac OS X 26.7).
func system() string {
	v, err := unix.Sysctl("kern.osproductversion")
	if err != nil || v == "" {
		return "Macintosh; Mac OS X"
	}
	return "Macintosh; Mac OS X " + v
}
