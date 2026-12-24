package effects_test

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/effects"
)

// finder finds a face in the frames whose first pixel is red, and masks
// with the frame's first green value.
type finder struct{ sessions, closed atomic.Int32 }

func (f *finder) NewSession() (effects.Session, error) {
	f.sessions.Add(1)
	return &session{f: f}, nil
}

type session struct{ f *finder }

func (s *session) Segment(rgba []byte, width, height int) ([]byte, int, int, error) {
	if rgba[2] == 1 {
		return nil, 0, 0, errors.New("segmenter failed")
	}
	mh := effects.MaskWidth * height / width
	return []byte(strings.Repeat(string(rgba[1]), effects.MaskWidth*mh)), effects.MaskWidth, mh, nil
}

func (s *session) Face(rgba []byte, _, _ int) (effects.Face, bool, error) {
	if rgba[0] != 255 {
		return effects.Face{}, false, nil
	}
	return effects.Face{X: 0.25, Y: 0.1, Width: 0.5, Height: 0.6}, true, nil
}

func (s *session) Close() { s.f.closed.Add(1) }

func newEffects(t *testing.T, f effects.Finder) *effects.Effects {
	t.Helper()
	e := effects.New(effects.Options{Finder: f, Log: slog.New(slog.DiscardHandler)})
	t.Cleanup(func() { _ = e.ServiceShutdown() })
	return e
}

// dial opens the socket as the app's page does (macOS and Linux).
func dial(t *testing.T, address string) *websocket.Conn {
	t.Helper()
	return dialFrom(t, address, "wails://localhost")
}

// dialFrom opens the socket from a page at origin.
func dialFrom(t *testing.T, address, origin string) *websocket.Conn {
	t.Helper()
	conn, res, err := websocket.Dial(t.Context(), address, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {origin}},
	})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.CloseNow() })
	conn.SetReadLimit(1 << 20) // a browser's has none
	return conn
}

// request is a request for a width×height frame, its pixels all px.
func request(op byte, id uint32, width, height int, px [4]byte) []byte {
	out := make([]byte, effects.HeaderSize+width*height*4)
	out[0] = op
	binary.LittleEndian.PutUint32(out[1:], id)
	binary.LittleEndian.PutUint16(out[5:], uint16(width))
	binary.LittleEndian.PutUint16(out[7:], uint16(height))
	for i := effects.HeaderSize; i < len(out); i += 4 {
		copy(out[i:], px[:])
	}
	return out
}

func roundTrip(t *testing.T, conn *websocket.Conn, req []byte) []byte {
	t.Helper()
	require.NoError(t, conn.Write(t.Context(), websocket.MessageBinary, req))
	typ, data, err := conn.Read(t.Context())
	require.NoError(t, err)
	require.Equal(t, websocket.MessageBinary, typ)
	return data
}

func TestEffects(t *testing.T) {
	f := &finder{}
	e := newEffects(t, f)
	require.True(t, e.Supported())
	address, err := e.Address(t.Context())
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(address, "ws://127.0.0.1:"), address)
	again, err := e.Address(t.Context())
	require.NoError(t, err)
	assert.Equal(t, address, again, "one socket")

	conn := dial(t, address)

	t.Run("segment", func(t *testing.T) {
		got := roundTrip(t, conn, request(effects.OpSegment, 7, 384, 216, [4]byte{0, 42, 0, 255}))
		require.Len(t, got, 9+256*144)
		assert.Equal(t, effects.OpSegment, got[0])
		assert.Equal(t, uint32(7), binary.LittleEndian.Uint32(got[1:]))
		assert.Equal(t, uint16(256), binary.LittleEndian.Uint16(got[5:]))
		assert.Equal(t, uint16(144), binary.LittleEndian.Uint16(got[7:]))
		assert.Equal(t, byte(42), got[9])
	})

	t.Run("a face", func(t *testing.T) {
		got := roundTrip(t, conn, request(effects.OpFace, 8, 384, 216, [4]byte{255, 0, 0, 255}))
		require.Len(t, got, 22)
		assert.Equal(t, effects.OpFace, got[0])
		assert.Equal(t, uint32(8), binary.LittleEndian.Uint32(got[1:]))
		assert.Equal(t, byte(1), got[5])
		box := make([]float32, 4)
		for i := range box {
			box[i] = math.Float32frombits(binary.LittleEndian.Uint32(got[6+4*i:]))
		}
		assert.Equal(t, []float32{0.25, 0.1, 0.5, 0.6}, box)
	})

	t.Run("no face", func(t *testing.T) {
		got := roundTrip(t, conn, request(effects.OpFace, 9, 384, 216, [4]byte{}))
		require.Len(t, got, 22)
		assert.Equal(t, byte(0), got[5])
	})

	t.Run("errors keep the socket open", func(t *testing.T) {
		bad := request(effects.OpSegment, 10, 384, 216, [4]byte{})
		got := roundTrip(t, conn, bad[:len(bad)-4])
		assert.Equal(t, effects.OpError, got[0])
		assert.Equal(t, uint32(10), binary.LittleEndian.Uint32(got[1:]))
		assert.Equal(t, "frame size does not match", string(got[5:]))

		got = roundTrip(t, conn, request(effects.OpSegment, 11, 4, 4, [4]byte{0, 0, 1, 0}))
		assert.Equal(t, effects.OpError, got[0])
		assert.Equal(t, "segmenter failed", string(got[5:]))

		got = roundTrip(t, conn, request(9, 12, 4, 4, [4]byte{}))
		assert.Equal(t, "unknown operation", string(got[5:]))

		got = roundTrip(t, conn, request(effects.OpSegment, 13, effects.MaxSide+1, 1, [4]byte{}))
		assert.Equal(t, "frame size does not match", string(got[5:]))

		got = roundTrip(t, conn, request(effects.OpFace, 14, 4, 4, [4]byte{255}))
		assert.Equal(t, byte(1), got[5])
	})

	// One session per socket, closed with it.
	_ = conn.Close(websocket.StatusNormalClosure, "")
	assert.Eventually(t, func() bool { return f.closed.Load() == 1 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, int32(1), f.sessions.Load())
}

func TestEffects_OnlyThePage(t *testing.T) {
	e := newEffects(t, &finder{})
	address, err := e.Address(t.Context())
	require.NoError(t, err)
	base, _, _ := strings.Cut(address, "?")

	for name, tc := range map[string]struct{ address, origin string }{
		"no token":     {base, "wails://localhost"},
		"wrong token":  {base + "?token=00", "wails://localhost"},
		"another path": {strings.Replace(address, effects.Path, "/other", 1), "wails://localhost"},
		"a website":    {address, "https://evil.example"},
	} {
		t.Run(name, func(t *testing.T) {
			_, res, derr := websocket.Dial(t.Context(), tc.address, &websocket.DialOptions{
				HTTPHeader: http.Header{"Origin": {tc.origin}},
			})
			require.Error(t, derr)
			require.NotNil(t, res)
			_ = res.Body.Close()
			assert.Equal(t, http.StatusForbidden, res.StatusCode)
		})
	}

	// Windows' page.
	_ = dialFrom(t, address, "http://wails.localhost")
}

func TestEffects_Unsupported(t *testing.T) {
	e := effects.New(effects.Options{Log: slog.New(slog.DiscardHandler)})
	if e.Supported() {
		t.Skip("this system finds the person natively")
	}
	_, err := e.Address(t.Context())
	require.ErrorIs(t, err, effects.ErrUnsupported)
}

func TestEffects_Shutdown(t *testing.T) {
	e := newEffects(t, &finder{})
	address, err := e.Address(t.Context())
	require.NoError(t, err)
	require.NoError(t, e.ServiceShutdown())
	_, _, err = websocket.Dial(t.Context(), address, nil)
	require.Error(t, err)
	_, err = e.Address(t.Context())
	require.Error(t, err)
}
