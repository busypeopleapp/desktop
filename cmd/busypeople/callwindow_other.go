//go:build !darwin

package main

import "unsafe"

// lockCallWindow does nothing yet outside macOS.
func lockCallWindow(unsafe.Pointer) {}

// keepAwake does nothing yet outside macOS.
func keepAwake() func() { return func() {} }
