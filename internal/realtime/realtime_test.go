package realtime_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/realtime"
	"github.com/busypeopleapp/desktop/internal/workspaces"
)

const origin = "https://acme.example.test"

// list is the workspaces added: one, on the test server.
type list struct{ api string }

func (l list) Get(id string) (workspaces.Entry, error) {
	if id != "ws1" {
		return workspaces.Entry{}, workspaces.ErrNotFound
	}
	return workspaces.Entry{ID: id, URL: origin, API: l.api, UserID: "u1"}, nil
}

// events records what the service sent to the page.
type events struct {
	mu   sync.Mutex
	list []string
}

func (e *events) emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch d := data.(type) {
	case realtime.Opened:
		e.list = append(e.list, name+" "+d.ID)
	case realtime.Message:
		e.list = append(e.list, name+" "+d.ID+" "+d.Data)
	case realtime.Closed:
		e.list = append(
			e.list,
			name+" "+d.ID+" "+strings.TrimSpace(strings.Join([]string{strconv.Itoa(d.Code), d.Reason}, " ")),
		)
	}
}

func (e *events) wait(t *testing.T, want ...string) {
	t.Helper()
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		e.mu.Lock()
		defer e.mu.Unlock()
		assert.Equal(c, want, e.list)
	}, 5*time.Second, 10*time.Millisecond)
}

// server is a realtime server that takes sockets from its workspace's
// address only: it says hello, echoes, and closes with 4401 on "bye".
func server(t *testing.T) *httptest.Server {
	t.Helper()
	return serverAnswering(t, func(data []byte) []byte { return data })
}

// refusedPresence is what a server from before the presence frames
// answers them.
const refusedPresence = `{"type":"error","data":{"code":"unknown_type"}}`

// oldServer is a server from before the presence frames: it refuses them,
// keeping the socket open, and echoes the rest. It counts the frames it
// refused.
func oldServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	refused := &atomic.Int32{}
	return serverAnswering(t, func(data []byte) []byte {
		if strings.Contains(string(data), `"presence.`) {
			refused.Add(1)
			return []byte(refusedPresence)
		}
		return data
	}), refused
}

// serverAnswering is server, answering each frame what answer gives.
func serverAnswering(t *testing.T, answer func([]byte) []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/realtime" || r.URL.Query().Get("ticket") != "t1" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Origin") != origin {
			http.Error(w, "origin is not allowed", http.StatusForbidden)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		ctx := r.Context()
		_ = conn.Write(ctx, websocket.MessageText, []byte("hello"))
		for {
			_, data, rerr := conn.Read(ctx)
			if rerr != nil {
				return
			}
			if string(data) == "bye" {
				_ = conn.Close(4401, "session ended")
				return
			}
			_ = conn.Write(ctx, websocket.MessageText, answer(data))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// replayServer is a server that knows cursors: from the "c1" it is given,
// it replays changes frames, each with its id, then says it is ready and,
// when code isn't 0, closes with it (and no ready) as when a replay fails.
// It gives the query it was opened with.
func replayServer(
	t *testing.T,
	changes int,
	code websocket.StatusCode,
	reason string,
) (*httptest.Server, <-chan url.Values) {
	t.Helper()
	queries := make(chan url.Values, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query()
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		ctx := r.Context()
		for i := range changes {
			if conn.Write(ctx, websocket.MessageText, []byte(change(i))) != nil {
				return
			}
		}
		if code != 0 {
			_ = conn.Close(code, reason)
			return
		}
		_ = conn.Write(ctx, websocket.MessageText, []byte(readyFrame))
		_, _, _ = conn.Read(ctx) // until the page closes it
	}))
	t.Cleanup(srv.Close)
	return srv, queries
}

// readyFrame ends a catch-up.
const readyFrame = `{"type":"realtime.ready","data":{"last_event_id":"c2"}}`

// change is a stored change's frame, one in ten larger than what Wails
// gives the page inline.
func change(i int) string {
	size := 200
	if i%10 == 0 {
		size = 10_000
	}
	return fmt.Sprintf(`{"type":"task.updated","id":"%06d","data":"%s"}`, i, strings.Repeat("x", size))
}

func newSockets(t *testing.T, api string) (*realtime.Sockets, *events) {
	t.Helper()
	ev := &events{}
	s := realtime.New(list{api: api}, ev.emit, slog.New(slog.DiscardHandler))
	t.Cleanup(func() { _ = s.ServiceShutdown() })
	return s, ev
}

func wsURL(srv *httptest.Server, ticket string) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/realtime?ticket=" + ticket
}

func TestSockets(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")

	require.NoError(t, s.Send("a", "ping"))
	require.NoError(t, s.Send("a", "bye"))
	ev.wait(t,
		realtime.EventOpen+" a",
		realtime.EventMessage+" a hello",
		realtime.EventMessage+" a ping",
		realtime.EventClose+" a 4401 session ended",
	)
	require.ErrorIs(t, s.Send("a", "x"), realtime.ErrUnknownSocket)
}

func TestSockets_OwnStatus(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)
	var (
		mu  sync.Mutex
		got []string
	)
	s.OnOwnStatus(func(workspace, status string) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, workspace+" "+status)
	})

	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")
	frames := []string{
		`{"type":"presence","data":{"user":"u2","status":"away"}}`,             // another member
		`{"type":"presence","data":{"user":"u1","status":"offline"}}`,          // follows the sockets
		`{"type":"presence","data":{"user":"u1","status":"away","auto":true}}`, // idle everywhere
		`{"type":"chat.event","data":{"user":"u1","status":"dnd"}}`,            // not a presence
		`{"type":"presence","data":{"user":"u1","status":"dnd"}}`,              // the user's own
	}
	for _, f := range frames {
		require.NoError(t, s.Send("a", f))
	}
	want := []string{realtime.EventOpen + " a", realtime.EventMessage + " a hello"}
	for _, f := range frames {
		want = append(want, realtime.EventMessage+" a "+f)
	}
	ev.wait(t, want...) // the page still gets them all

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"ws1 dnd"}, got)
}

func TestSockets_Idle(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")

	// The test server echoes: what it got comes back to the page.
	s.SetIdle(true)
	s.SetIdle(true) // said once
	s.SetIdle(false)
	ev.wait(t,
		realtime.EventOpen+" a", realtime.EventMessage+" a hello",
		realtime.EventMessage+" a "+realtime.FrameIdle,
		realtime.EventMessage+" a "+realtime.FrameActive,
	)

	// Idle when a socket opens: it tells at once.
	s.SetIdle(true)
	require.NoError(t, s.Open(context.Background(), "b", "ws1", wsURL(srv, "t1")))
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		ev.mu.Lock()
		defer ev.mu.Unlock()
		assert.Contains(c, ev.list, realtime.EventMessage+" b "+realtime.FrameIdle)
	}, 5*time.Second, 10*time.Millisecond)
}

func TestSockets_IdleOnEverySocket(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")
	require.NoError(t, s.Open(context.Background(), "b", "ws1", wsURL(srv, "t1")))
	ev.wait(t,
		realtime.EventOpen+" a", realtime.EventMessage+" a hello",
		realtime.EventOpen+" b", realtime.EventMessage+" b hello",
	)

	// One frame per socket, once each way.
	s.SetIdle(true)
	s.SetIdle(true)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		ev.mu.Lock()
		defer ev.mu.Unlock()
		assert.ElementsMatch(c, []string{
			realtime.EventOpen + " a", realtime.EventMessage + " a hello",
			realtime.EventOpen + " b", realtime.EventMessage + " b hello",
			realtime.EventMessage + " a " + realtime.FrameIdle,
			realtime.EventMessage + " b " + realtime.FrameIdle,
		}, ev.list)
	}, 5*time.Second, 10*time.Millisecond)

	s.SetIdle(false)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		ev.mu.Lock()
		defer ev.mu.Unlock()
		assert.Len(c, ev.list, 8)
		assert.Contains(c, ev.list, realtime.EventMessage+" a "+realtime.FrameActive)
		assert.Contains(c, ev.list, realtime.EventMessage+" b "+realtime.FrameActive)
	}, 5*time.Second, 10*time.Millisecond)
}

func TestSockets_IdleOnAnOldServer(t *testing.T) {
	srv, refused := oldServer(t)
	s, ev := newSockets(t, srv.URL)

	// Idle as it opens: the server refuses the frame, the page never sees
	// that, and the socket stays open.
	s.SetIdle(true)
	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")

	// None sent any more: the page's own frames still go through.
	s.SetIdle(false)
	require.NoError(t, s.Send("a", "ping"))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello", realtime.EventMessage+" a ping")
	assert.Equal(t, int32(1), refused.Load())

	// The page's own unknown frames are refused to it, as before.
	require.NoError(t, s.Send("a", `{"type":"presence.other"}`))
	ev.wait(t,
		realtime.EventOpen+" a", realtime.EventMessage+" a hello", realtime.EventMessage+" a ping",
		realtime.EventMessage+" a "+refusedPresence,
	)
}

func TestSockets_CloseWindow(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")
	s.CloseWindow("another")
	s.CloseWindow("")
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello", realtime.EventClose+" a 1001")
}

func TestSockets_ClosedByThePage(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello")
	require.NoError(t, s.Close("a", 4000, "silent"))
	ev.wait(t, realtime.EventOpen+" a", realtime.EventMessage+" a hello", realtime.EventClose+" a 4000 silent")
}

func TestSockets_Refused(t *testing.T) {
	srv := server(t)
	s, ev := newSockets(t, srv.URL)

	// The server refuses it: closed as a browser says it.
	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "wrong")))
	ev.wait(t, realtime.EventClose+" a 1006")
}

// The most changes a server replays, as many frames at once: the page gets
// them all, in order, then the ready.
func TestSockets_Replay(t *testing.T) {
	const changes = 2000
	srv, queries := replayServer(t, changes, 0, "")
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(t.Context(), "a", "ws1", wsURL(srv, "t1")+"&last_event_id=c1"))
	last := realtime.EventMessage + " a " + readyFrame
	require.Eventually(t, func() bool {
		ev.mu.Lock()
		defer ev.mu.Unlock()
		return len(ev.list) > 0 && ev.list[len(ev.list)-1] == last
	}, 30*time.Second, 10*time.Millisecond)

	ev.mu.Lock()
	defer ev.mu.Unlock()
	require.Len(t, ev.list, changes+2) // the opening, the changes, the ready
	for i := range changes {
		require.Equal(t, realtime.EventMessage+" a "+change(i), ev.list[i+1])
	}
	assert.Equal(t, url.Values{"ticket": {"t1"}, "last_event_id": {"c1"}}, <-queries)
}

// A replay that failed: the page gets the server's code, to try again from
// the same cursor.
func TestSockets_ReplayFailed(t *testing.T) {
	srv, _ := replayServer(t, 1, websocket.StatusInternalError, "catch-up failed")
	s, ev := newSockets(t, srv.URL)

	require.NoError(t, s.Open(t.Context(), "a", "ws1", wsURL(srv, "t1")+"&last_event_id=c1"))
	ev.wait(t,
		realtime.EventOpen+" a",
		realtime.EventMessage+" a "+change(0),
		realtime.EventClose+" a 1011 catch-up failed",
	)
}

func TestSockets_TicketNeverLogged(t *testing.T) {
	for _, query := range []string{
		"ticket=secret-ticket",
		"ticket=secret-ticket&last_event_id=c1",
		"last_event_id=c1&ticket=secret-ticket",
	} {
		t.Run(query, func(t *testing.T) {
			var logs strings.Builder
			ev := &events{}
			s := realtime.New(list{api: "http://127.0.0.1:1"}, ev.emit, slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { _ = s.ServiceShutdown() })

			require.NoError(t, s.Open(t.Context(), "a", "ws1", "ws://127.0.0.1:1/realtime?"+query))
			ev.wait(t, realtime.EventClose+" a 1006")
			assert.Contains(t, logs.String(), "failed to open a realtime socket")
			assert.NotContains(t, logs.String(), "secret-ticket")
		})
	}
}

func TestSockets_OnlyTheWorkspacesSocket(t *testing.T) {
	srv := server(t)
	s, _ := newSockets(t, srv.URL)

	for _, address := range []string{
		"ws://elsewhere.example.test/realtime?ticket=t1",
		wsURL(srv, "t1")[:len("ws")] + "s" + wsURL(srv, "t1")[len("ws"):], // wss on an http API
		strings.Replace(wsURL(srv, "t1"), "/realtime", "/other", 1),
		"not a url\x7f",
	} {
		require.ErrorIs(t, s.Open(context.Background(), "a", "ws1", address), realtime.ErrNotRealtime, address)
	}
	require.ErrorIs(t, s.Open(context.Background(), "a", "unknown", wsURL(srv, "t1")), workspaces.ErrNotFound)
	require.NoError(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")))
	require.Error(t, s.Open(context.Background(), "a", "ws1", wsURL(srv, "t1")), "id taken")
}
