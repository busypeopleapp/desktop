//go:build !darwin && !windows

package device

import "runtime"

// arch is the processor, as browsers tell it.
func arch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	default:
		return runtime.GOARCH
	}
}
