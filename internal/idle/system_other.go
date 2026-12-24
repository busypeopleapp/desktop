//go:build !darwin && !windows && !linux

package idle

// System can't tell on this system yet: the user is never idle here.
func System() (Sample, bool) {
	return Sample{}, false
}
