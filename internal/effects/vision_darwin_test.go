//go:build darwin

package effects_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/effects"
)

// Vision, on a frame with nobody in it: a mask of the right size, mostly
// background, and no face.
func TestVision(t *testing.T) {
	e := effects.New(effects.Options{Log: slog.New(slog.DiscardHandler)})
	require.True(t, e.Supported())
	address, err := e.Address(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.ServiceShutdown() })
	conn := dial(t, address)

	for range 3 { // the same session, frame after frame
		got := roundTrip(t, conn, request(effects.OpSegment, 1, 384, 216, [4]byte{90, 120, 160, 255}))
		require.Equal(t, effects.OpSegment, got[0], string(got[5:]))
		require.Len(t, got, 9+256*144)
		sum := 0
		for _, v := range got[9:] {
			sum += int(v)
		}
		assert.Greater(t, sum/(256*144), 128, "a plain frame is background")
	}

	got := roundTrip(t, conn, request(effects.OpFace, 2, 384, 216, [4]byte{90, 120, 160, 255}))
	require.Equal(t, effects.OpFace, got[0], string(got[5:]))
	assert.Equal(t, byte(0), got[5])
}
