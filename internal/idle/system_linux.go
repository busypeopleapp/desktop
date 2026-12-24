//go:build linux

package idle

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// callTimeout is the longest wait for an answer on D-Bus.
const callTimeout = time.Second

// System asks the desktop over D-Bus: the time since the last input from
// GNOME's idle monitor or, elsewhere (KDE...), the freedesktop screensaver;
// a locked screen from systemd-logind, or the screensaver running. False
// when neither is known: never idle then.
func System() (Sample, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var s Sample
	idleKnown, lockKnown := false, false
	if session, err := dbus.SessionBus(); err == nil {
		s.Idle, idleKnown = idleTime(ctx, session)
		if active, ok := screensaverActive(ctx, session); ok && active {
			s.Locked, lockKnown = true, true
		}
	}
	if !s.Locked {
		if system, err := dbus.SystemBus(); err == nil {
			if locked, ok := lockedHint(ctx, system); ok {
				s.Locked, lockKnown = locked, true
			}
		}
	}
	return s, idleKnown || lockKnown
}

// idleTime is the time since the last input, from GNOME (milliseconds) or
// the freedesktop screensaver (seconds).
func idleTime(ctx context.Context, bus *dbus.Conn) (time.Duration, bool) {
	var ms uint64
	err := bus.Object("org.gnome.Mutter.IdleMonitor", "/org/gnome/Mutter/IdleMonitor/Core").
		CallWithContext(ctx, "org.gnome.Mutter.IdleMonitor.GetIdletime", 0).Store(&ms)
	if err == nil {
		return time.Duration(ms) * time.Millisecond, true
	}
	var seconds uint32
	err = bus.Object("org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver").
		CallWithContext(ctx, "org.freedesktop.ScreenSaver.GetSessionIdleTime", 0).Store(&seconds)
	if err == nil {
		return time.Duration(seconds) * time.Second, true
	}
	return 0, false
}

// screensaverActive tells whether the freedesktop screensaver runs, which
// locks the screen on most desktops.
func screensaverActive(ctx context.Context, bus *dbus.Conn) (bool, bool) {
	var active bool
	err := bus.Object("org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver").
		CallWithContext(ctx, "org.freedesktop.ScreenSaver.GetActive", 0).Store(&active)
	return active, err == nil
}

// lockedHint is systemd-logind's word on the app's session: its screen
// locked, as the desktop told it.
func lockedHint(ctx context.Context, bus *dbus.Conn) (bool, bool) {
	var locked bool
	err := bus.Object("org.freedesktop.login1", "/org/freedesktop/login1/session/auto").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0,
			"org.freedesktop.login1.Session", "LockedHint").Store(&locked)
	return locked, err == nil
}
