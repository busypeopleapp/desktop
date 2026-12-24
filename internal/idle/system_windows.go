//go:build windows

package idle

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	getLastInputInfo = user32.NewProc("GetLastInputInfo")
	openInputDesktop = user32.NewProc("OpenInputDesktop")
	switchDesktop    = user32.NewProc("SwitchDesktop")
	closeDesktop     = user32.NewProc("CloseDesktop")
	getTickCount     = kernel32.NewProc("GetTickCount")
)

// desktopSwitchDesktop is DESKTOP_SWITCHDESKTOP, the right to switch to a
// desktop.
const desktopSwitchDesktop = 0x0100

// lastInputInfo is Windows' LASTINPUTINFO.
type lastInputInfo struct {
	size uint32
	time uint32
}

// System asks Windows the time since the last input in the session, and
// whether its screen is locked.
func System() (Sample, bool) {
	info := lastInputInfo{size: uint32(unsafe.Sizeof(lastInputInfo{}))}
	if ok, _, _ := getLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return Sample{}, false
	}
	now, _, _ := getTickCount.Call()
	// Both are milliseconds since boot, wrapping every 49.7 days: the
	// difference of the uint32 is right across a wrap.
	return Sample{Idle: time.Duration(uint32(now)-info.time) * time.Millisecond, Locked: locked()}, true
}

// locked tells a locked screen: the desktop taking input is then the
// sign-in screen's, which the session's apps can't open nor switch to.
// Switching to the desktop that already takes input changes nothing.
func locked() bool {
	desk, _, _ := openInputDesktop.Call(0, 0, desktopSwitchDesktop)
	if desk == 0 {
		return true
	}
	defer func() { _, _, _ = closeDesktop.Call(desk) }()
	ok, _, _ := switchDesktop.Call(desk)
	return ok == 0
}
