//go:build darwin

package downloads

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>

// downloadFinished bounces the Dock's Downloads stack, as browsers do
// (com.apple.DownloadFileFinished).
static void downloadFinished(const char *path) {
	@autoreleasepool {
		NSString *p = [NSString stringWithUTF8String:path];
		[[NSDistributedNotificationCenter defaultCenter]
			postNotificationName:@"com.apple.DownloadFileFinished" object:p];
	}
}

// The C functions above are called from Go below.
*/
import "C"

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// markDownloaded marks a file as downloaded from the internet by the app,
// as browsers do, so Gatekeeper checks it before it runs.
func markDownloaded(path string) {
	value := fmt.Sprintf("0083;%x;BusyPeople;", time.Now().Unix())
	_ = unix.Setxattr(path, "com.apple.quarantine", []byte(value), 0)
}

// finished tells the system a download finished.
func finished(path string) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.downloadFinished(p)
}

func knownDownloads() (string, error) { return "", nil }
