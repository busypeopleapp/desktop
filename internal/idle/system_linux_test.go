//go:build linux

package idle_test

import (
	"os"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/idle"
)

// mutter is GNOME's idle monitor.
type mutter struct{ ms uint64 }

func (m mutter) GetIdletime() (uint64, *dbus.Error) { return m.ms, nil }

// screensaver is the freedesktop screensaver (KDE...).
type screensaver struct {
	seconds uint32
	active  bool
}

func (s screensaver) GetSessionIdleTime() (uint32, *dbus.Error) { return s.seconds, nil }
func (s screensaver) GetActive() (bool, *dbus.Error)            { return s.active, nil }

// serve puts a desktop's service on the session bus until the test ends.
func serve(t *testing.T, name, path, iface string, v any) {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.Export(v, dbus.ObjectPath(path), iface))
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)
	require.Equal(t, dbus.RequestNameReplyPrimaryOwner, reply)
}

func TestSystem_Linux(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("no session bus: run the tests under dbus-run-session")
	}

	t.Run("GNOME's idle monitor", func(t *testing.T) {
		serve(t, "org.gnome.Mutter.IdleMonitor", "/org/gnome/Mutter/IdleMonitor/Core",
			"org.gnome.Mutter.IdleMonitor", mutter{ms: 90_000})
		s, ok := idle.System()
		require.True(t, ok)
		assert.Equal(t, 90*time.Second, s.Idle)
	})

	t.Run("the freedesktop screensaver, running", func(t *testing.T) {
		serve(t, "org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver",
			"org.freedesktop.ScreenSaver", screensaver{seconds: 120, active: true})
		s, ok := idle.System()
		require.True(t, ok)
		assert.Equal(t, 2*time.Minute, s.Idle)
		assert.True(t, s.Locked)
	})
}
