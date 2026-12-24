//go:build !darwin

package effects

// systemFinder is none: Windows and Linux keep web's own effects for now
// (ONNX Runtime later).
func systemFinder() Finder { return nil }
