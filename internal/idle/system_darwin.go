//go:build darwin

package idle

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>

// idleSeconds is the time since the last input of any kind, in the user's
// session.
static double idleSeconds(void) {
	return CGEventSourceSecondsSinceLastEventType(kCGEventSourceStateCombinedSessionState, kCGAnyInputEventType);
}

// screenLocked is 1 while the session's screen is locked, -1 without a
// session (a command run over SSH).
static int screenLocked(void) {
	CFDictionaryRef session = CGSessionCopyCurrentDictionary();
	if (session == NULL) {
		return -1;
	}
	int locked = 0;
	CFTypeRef value = CFDictionaryGetValue(session, CFSTR("CGSSessionScreenIsLocked"));
	if (value != NULL && CFGetTypeID(value) == CFBooleanGetTypeID() && CFBooleanGetValue((CFBooleanRef)value)) {
		locked = 1;
	}
	CFRelease(session);
	return locked;
}
*/
import "C"

import "time"

// System asks macOS: the time since the last input, and whether the screen
// is locked. Neither needs a permission.
func System() (Sample, bool) {
	locked := C.screenLocked()
	if locked < 0 {
		return Sample{}, false
	}
	return Sample{
		Idle:   time.Duration(float64(C.idleSeconds()) * float64(time.Second)),
		Locked: locked == 1,
	}, true
}
