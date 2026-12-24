// Package effects finds the person and the face in the camera's frames
// natively, for the calls' camera effects (background blur or image, the
// face kept centered): Vision on macOS, its Neural Engine and GPU, instead
// of MediaPipe in the webview. The page keeps the camera, composes the
// frames and sends them: only the inference moves.
//
// The page sends a small copy of each frame, and gets the mask or the face
// back, as binary messages over a WebSocket on 127.0.0.1: through the
// app's own scheme, Wails' shim would turn each frame into base64 text,
// which costs as much as Vision. The socket is the app's only: a random
// token in its address, which only the page is given, and the app's
// origin. Its address is never logged.
//
// # Messages
//
// Little-endian. A request is an operation (1 byte), an id the answer
// repeats (4), the frame's width and height (2 each, at most MaxSide),
// then its pixels, RGBA, row after row from the top.
//
// The answer starts with the same operation and id:
//   - OpSegment: the mask's width and height (2 each), then how sure each
//     of its pixels is background (1 byte each, 255 sure), row after row
//     from the top. The mask is MaskWidth wide, its height follows the
//     frame's.
//   - OpFace: 1 when a face was found (the largest), 0 when not, then its
//     box as fractions of the frame from its top left: x, y, width and
//     height (float32 each).
//   - OpError (with the request's id, its operation lost): the reason, as
//     text. The socket stays open.
package effects

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The operations of a request, and of its answer.
const (
	OpSegment byte = 1
	OpFace    byte = 2
	OpError   byte = 0xff
)

// MaxSide is the largest width or height of a frame sent: the page sends
// a small copy (web's segmenter reads 384 pixels wide).
const MaxSide = 1024

// MaskWidth is the width of a mask sent back.
const MaskWidth = 256

// HeaderSize is the size of a request's header, before its pixels.
const HeaderSize = 9

// Path is the socket's path, under its address.
const Path = "/frames"

// ErrUnsupported is a system where nothing finds the person natively: the
// page keeps web's own effects.
var ErrUnsupported = errors.New("native camera effects are not supported here")

// Face is where a face is, as fractions of the frame from its top left.
type Face struct {
	X, Y, Width, Height float32
}

// Finder finds the person and the face in frames.
type Finder interface {
	// NewSession starts finding them in one socket's frames. A session
	// may keep what it needs between frames (buffers), but not smooth the
	// mask over them: the page's compositor does.
	NewSession() (Session, error)
}

// Session finds the person and the face in one socket's frames. It is
// used by one goroutine at a time.
type Session interface {
	// Segment gives how sure each pixel is background (255 sure), on a mask
	// MaskWidth wide whose height follows the frame's.
	Segment(rgba []byte, width, height int) (mask []byte, maskWidth, maskHeight int, err error)
	// Face finds the largest face; false without one.
	Face(rgba []byte, width, height int) (Face, bool, error)
	// Close frees what the session holds.
	Close()
}

// Options are what the service is made with.
type Options struct {
	// Finder finds the person and the face; the system's when nil (none
	// but on macOS).
	Finder Finder
	Log    *slog.Logger
}

// Effects is the Wails service of the native camera effects. Its methods
// are safe for concurrent use.
type Effects struct {
	finder Finder
	log    *slog.Logger

	mu       sync.Mutex
	address  string
	token    string
	server   *http.Server
	shutdown bool
}

// New makes the service.
func New(o Options) *Effects {
	if o.Finder == nil {
		o.Finder = systemFinder()
	}
	return &Effects{finder: o.Finder, log: o.Log}
}

// Supported tells whether the person and the face can be found natively
// here; when not, the page keeps web's own effects.
func (e *Effects) Supported() bool {
	return e.finder != nil
}

// Address gives the socket's address, with its token, listening from the
// first call on.
func (e *Effects) Address(ctx context.Context) (string, error) {
	if e.finder == nil {
		return "", ErrUnsupported
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.shutdown {
		return "", http.ErrServerClosed
	}
	if e.address != "" {
		return e.address, nil
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		e.log.WarnContext(ctx, "failed to listen for the camera effects", "error", err)
		return "", err
	}
	token := make([]byte, 32)
	_, _ = rand.Read(token)
	e.token = hex.EncodeToString(token)
	e.address = fmt.Sprintf("ws://%s%s?token=%s", ln.Addr(), Path, e.token)
	e.server = &http.Server{Handler: http.HandlerFunc(e.serve), ReadHeaderTimeout: 10 * time.Second}
	go func(srv *http.Server) { _ = srv.Serve(ln) }(e.server)
	e.log.InfoContext(ctx, "camera effects listening", "address", ln.Addr().String())
	return e.address, nil
}

// ServiceShutdown closes the socket and its connections.
//
//wails:ignore
func (e *Effects) ServiceShutdown() error {
	e.mu.Lock()
	srv := e.server
	e.shutdown = true
	e.mu.Unlock()
	if srv != nil {
		return srv.Close()
	}
	return nil
}

// originPatterns are the app's page's origins: wails://localhost (macOS,
// Linux) and http://wails.localhost (Windows).
var originPatterns = []string{"localhost", "wails.localhost"}

// serve answers one connection, a request at a time.
func (e *Effects) serve(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	token := e.token
	e.mu.Unlock()
	given := r.URL.Query().Get("token")
	if r.URL.Path != Path || subtle.ConstantTimeCompare([]byte(given), []byte(token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: originPatterns})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(HeaderSize + MaxSide*MaxSide*4)

	ctx := r.Context()
	session, err := e.finder.NewSession()
	if err != nil {
		e.log.WarnContext(ctx, "failed to start the camera effects", "error", err)
		_ = conn.Close(websocket.StatusInternalError, "unavailable")
		return
	}
	defer session.Close()

	// How it went, logged at the end: masks a second and Vision's time
	// tell a slow mask from a late one.
	var st stats
	st.start = time.Now()
	defer func() { st.log(ctx, e.log) }()

	for {
		typ, data, rerr := conn.Read(ctx)
		if rerr != nil {
			return
		}
		if typ != websocket.MessageBinary {
			_ = conn.Close(websocket.StatusUnsupportedData, "binary messages only")
			return
		}
		started := time.Now()
		out := answer(session, data)
		st.add(out[0], time.Since(started))
		if werr := conn.Write(ctx, websocket.MessageBinary, out); werr != nil {
			return
		}
	}
}

// stats are a socket's requests: how many of each, and their time.
type stats struct {
	start              time.Time
	masks, faces, errs int
	maskTime, faceTime time.Duration
}

func (s *stats) add(op byte, took time.Duration) {
	switch op {
	case OpSegment:
		s.masks++
		s.maskTime += took
	case OpFace:
		s.faces++
		s.faceTime += took
	default:
		s.errs++
	}
}

func (s *stats) log(ctx context.Context, log *slog.Logger) {
	seconds := time.Since(s.start).Seconds()
	mean := func(total time.Duration, n int) float64 {
		if n == 0 {
			return 0
		}
		return float64(total.Microseconds()) / 1000 / float64(n)
	}
	log.InfoContext(ctx, "camera effects socket closed",
		"seconds", int(seconds),
		"masks", s.masks,
		"masks_per_s", float64(int(float64(s.masks)/max(seconds, 1)*10))/10,
		"mask_ms", float64(int(mean(s.maskTime, s.masks)*10))/10,
		"faces", s.faces,
		"face_ms", float64(int(mean(s.faceTime, s.faces)*10))/10,
		"errors", s.errs,
	)
}

// answer runs a request.
func answer(session Session, data []byte) []byte {
	if len(data) < HeaderSize {
		return failure(0, "request too short")
	}
	op := data[0]
	id := binary.LittleEndian.Uint32(data[1:])
	width := int(binary.LittleEndian.Uint16(data[5:]))
	height := int(binary.LittleEndian.Uint16(data[7:]))
	pixels := data[HeaderSize:]
	if width == 0 || height == 0 || width > MaxSide || height > MaxSide || len(pixels) != width*height*4 {
		return failure(id, "frame size does not match")
	}
	switch op {
	case OpSegment:
		mask, mw, mh, err := session.Segment(pixels, width, height)
		if err != nil {
			return failure(id, err.Error())
		}
		out := make([]byte, 9+len(mask))
		out[0] = OpSegment
		binary.LittleEndian.PutUint32(out[1:], id)
		binary.LittleEndian.PutUint16(out[5:], uint16(mw))
		binary.LittleEndian.PutUint16(out[7:], uint16(mh))
		copy(out[9:], mask)
		return out
	case OpFace:
		face, found, err := session.Face(pixels, width, height)
		if err != nil {
			return failure(id, err.Error())
		}
		out := make([]byte, 22)
		out[0] = OpFace
		binary.LittleEndian.PutUint32(out[1:], id)
		if found {
			out[5] = 1
			for i, v := range []float32{face.X, face.Y, face.Width, face.Height} {
				binary.LittleEndian.PutUint32(out[6+4*i:], math.Float32bits(v))
			}
		}
		return out
	default:
		return failure(id, "unknown operation")
	}
}

// failure is an OpError answer.
func failure(id uint32, reason string) []byte {
	out := make([]byte, 5+len(reason))
	out[0] = OpError
	binary.LittleEndian.PutUint32(out[1:], id)
	copy(out[5:], reason)
	return out
}
