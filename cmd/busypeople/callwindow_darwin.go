//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework IOKit

#import <Cocoa/Cocoa.h>
#import <IOKit/pwr_mgt/IOPMLib.h>

// A minimized or hidden window's page nearly stops in WebKit: the call
// window's Minimize button is greyed (⌘M is the window's key binding, and a
// minimize that still comes is undone), and ⌘H hides the app but not it.
// Its style stays: changed once shown, macOS lays its title bar out wrong.
static void lockCallWindow(void *window) {
	if (window == NULL) return;
	NSWindow *win = (__bridge NSWindow *)window;
	[[win standardWindowButton:NSWindowMiniaturizeButton] setEnabled:NO];
	[win setCanHide:NO];
}

// Keeps the display on while a call runs; 0 when the system refused.
static unsigned int preventSleep(void) {
	IOPMAssertionID id = 0;
	if (IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleDisplaySleep,
			kIOPMAssertionLevelOn, CFSTR("A BusyPeople call"), &id) != kIOReturnSuccess) {
		return 0;
	}
	return id;
}

static void allowSleep(unsigned int id) {
	if (id != 0) IOPMAssertionRelease(id);
}

// The macOS part of the call window.
*/
import "C"

import (
	"sync"
	"unsafe"
)

// lockCallWindow makes a window impossible to minimize or hide; on the main
// thread.
func lockCallWindow(window unsafe.Pointer) {
	C.lockCallWindow(window)
}

// keepAwake keeps the display on until the function it returns is called.
func keepAwake() func() {
	id := C.preventSleep()
	var once sync.Once
	return func() { once.Do(func() { C.allowSleep(id) }) }
}
