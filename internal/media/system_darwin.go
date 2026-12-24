//go:build darwin

package media

/*
#cgo CFLAGS: -x objective-c -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework Foundation -framework AppKit -framework AVFoundation -framework CoreGraphics -framework WebKit

#import <Foundation/Foundation.h>
#import <AppKit/AppKit.h>
#import <AVFoundation/AVFoundation.h>
#import <CoreGraphics/CoreGraphics.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdlib.h>

// avStatus is AVFoundation's authorization for the camera (video) or the
// microphone: 0 not determined, 1 restricted, 2 denied, 3 authorized.
static int avStatus(int video) {
	return (int)[AVCaptureDevice authorizationStatusForMediaType:video ? AVMediaTypeVideo : AVMediaTypeAudio];
}

// screenAllowed tells whether the app may record the screen.
static int screenAllowed(void) {
	return CGPreflightScreenCaptureAccess() ? 1 : 0;
}

// openURL opens an address with the system, from the main thread.
static void openURL(const char *address) {
	NSURL *url = [NSURL URLWithString:[NSString stringWithUTF8String:address]];
	dispatch_async(dispatch_get_main_queue(), ^{
		[[NSWorkspace sharedWorkspace] openURL:url];
	});
}

// answerScreenCapture adds to Wails' delegate of the webviews the private
// method WebKit asks before a page captures the screen
// (getDisplayMedia), answering 1 (WKDisplayCapturePermissionDecision
// ScreenPrompt): WebKit lets the user pick a screen. Without it, WebKit
// refuses.
static int answerScreenCapture(void) {
	Class delegate = objc_getClass("WebviewWindowDelegate");
	if (delegate == nil) {
		return 0;
	}
	SEL sel = sel_registerName("_webView:requestDisplayCapturePermissionForOrigin:initiatedByFrame:withSystemAudio:decisionHandler:");
	if (class_getInstanceMethod(delegate, sel) != NULL) {
		return 1;
	}
	IMP imp = imp_implementationWithBlock(^(id self, WKWebView *webView, id origin, id frame, BOOL systemAudio, void (^decisionHandler)(NSInteger)) {
		decisionHandler(1);
	});
	return class_addMethod(delegate, sel, imp, "v52@0:8@16@24@32B40@?44") ? 1 : 0;
}
*/
import "C"

import "unsafe"

// settingsURLs are the panes of Privacy & Security in System Settings.
var settingsURLs = map[Kind]string{
	KindCamera:     "x-apple.systempreferences:com.apple.preference.security?Privacy_Camera",
	KindMicrophone: "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone",
	KindScreen:     "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture",
}

// platform is macOS: AVFoundation for the camera and the microphone,
// CoreGraphics for the screen. macOS only tells whether the screen may be
// recorded: not yet asked counts as denied.
type platform struct{}

func (platform) Access(kind Kind) Access {
	if kind == KindScreen {
		if C.screenAllowed() == 1 {
			return AccessGranted
		}
		return AccessDenied
	}
	video := C.int(0)
	if kind == KindCamera {
		video = 1
	}
	switch C.avStatus(video) {
	case 0:
		return AccessNotDetermined
	case 1:
		return AccessRestricted
	case 2:
		return AccessDenied
	case 3:
		return AccessGranted
	default:
		return AccessUnknown
	}
}

func (platform) OpenSettings(kind Kind) error {
	address := C.CString(settingsURLs[kind])
	defer C.free(unsafe.Pointer(address))
	C.openURL(address)
	return nil
}

func (platform) AnswerScreenCapture() bool {
	return C.answerScreenCapture() == 1
}
