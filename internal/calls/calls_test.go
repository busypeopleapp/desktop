package calls_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/busypeopleapp/desktop/internal/calls"
)

// window records what the service asked of the call window.
type window struct{ asked []string }

func (w *window) Show(fresh bool) {
	if fresh {
		w.asked = append(w.asked, "show fresh")
	} else {
		w.asked = append(w.asked, "show")
	}
}

func (w *window) Close() { w.asked = append(w.asked, "close") }

type fixture struct {
	calls  *calls.Calls
	window *window
	pages  []string
	rings  int
}

func newFixture() *fixture {
	f := &fixture{window: &window{}}
	f.calls = calls.New(f.window, func(workspace, path string) {
		f.pages = append(f.pages, workspace+path)
	}, func() { f.rings++ }, slog.New(slog.DiscardHandler))
	return f
}

const chatCall = `{"chat":"c1","kind":"video"}`

func TestCalls(t *testing.T) {
	f := newFixture()
	_, err := f.calls.Request()
	require.ErrorIs(t, err, calls.ErrNoCall)

	require.NoError(t, f.calls.Open("ws1", chatCall))
	req, err := f.calls.Request()
	require.NoError(t, err)
	assert.Equal(t, calls.Request{Workspace: "ws1", Call: chatCall}, req)

	// Asked again, or answered: its window comes to the front, the call
	// goes on.
	require.NoError(t, f.calls.Open("ws1", chatCall))
	require.NoError(t, f.calls.Open("ws1", `{"answer":"k1","chat":"c1","kind":"audio"}`))
	req, err = f.calls.Request()
	require.NoError(t, err)
	assert.JSONEq(t, chatCall, req.Call, "kept")
	// Another one: a new window, the first call ends with its page.
	other := `{"answer":"k2","chat":"c2","kind":"audio"}`
	require.NoError(t, f.calls.Open("ws1", other))
	req, err = f.calls.Request()
	require.NoError(t, err)
	assert.Equal(t, other, req.Call)

	f.calls.Ended()
	assert.Equal(t, []string{"show fresh", "show", "show", "show fresh", "close"}, f.window.asked)
	_, err = f.calls.Request()
	require.ErrorIs(t, err, calls.ErrNoCall)
}

func TestCalls_Invalid(t *testing.T) {
	f := newFixture()
	for _, c := range []struct{ workspace, call string }{
		{"", chatCall},
		{"ws1", ""},
		{"ws1", "null"},
		{"ws1", `["chat"]`},
		{"ws1", "not json"},
		{"ws1", `{"kind":"video"}`},
		{"ws1", `{"event":{},"kind":"video"}`},
	} {
		require.ErrorIs(t, f.calls.Open(c.workspace, c.call), calls.ErrInvalidCall, c)
	}
	assert.Empty(t, f.window.asked)
}

func TestCalls_Event(t *testing.T) {
	f := newFixture()
	series := `{"event":{"event":"e1","occurrence":"2026-12-21T09:00:00Z","title":"Weekly"},"kind":"video"}`
	require.NoError(t, f.calls.Open("ws1", series))
	require.NoError(t, f.calls.Open("ws1", series))
	next := `{"event":{"event":"e1","occurrence":"2026-12-28T09:00:00Z","title":"Weekly"},"kind":"video"}`
	require.NoError(t, f.calls.Open("ws1", next))
	// The same chat in another workspace is another call.
	require.NoError(t, f.calls.Open("ws1", chatCall))
	require.NoError(t, f.calls.Open("ws2", chatCall))
	assert.Equal(t, []string{"show fresh", "show", "show fresh", "show fresh", "show fresh"}, f.window.asked)
}

func TestCalls_OpenPage(t *testing.T) {
	f := newFixture()
	require.ErrorIs(t, f.calls.OpenPage("/chats/c1"), calls.ErrNoCall)

	require.NoError(t, f.calls.Open("ws1", chatCall))
	require.NoError(t, f.calls.OpenPage("/chats/c1?thread=m1"))
	require.ErrorIs(t, f.calls.OpenPage("//elsewhere.example/x"), calls.ErrInvalidCall)
	require.ErrorIs(t, f.calls.OpenPage("https://elsewhere.example/x"), calls.ErrInvalidCall)
	assert.Equal(t, []string{"ws1/chats/c1?thread=m1"}, f.pages)
}

func TestCalls_Closed(t *testing.T) {
	f := newFixture()
	require.NoError(t, f.calls.Open("ws1", chatCall))
	f.calls.Closed()
	_, err := f.calls.Request()
	require.ErrorIs(t, err, calls.ErrNoCall)
	// Asked again after: a new window.
	require.NoError(t, f.calls.Open("ws1", chatCall))
	assert.Equal(t, []string{"show fresh", "show fresh"}, f.window.asked)
}

func TestCalls_Ring(t *testing.T) {
	f := newFixture()
	require.NoError(t, f.calls.Ring("ws1", "c1", "k1"))
	assert.Equal(t, 1, f.rings)
	for _, args := range [][3]string{{"", "c1", "k1"}, {"ws1", "", "k1"}, {"ws1", "c1", ""}} {
		require.ErrorIs(t, f.calls.Ring(args[0], args[1], args[2]), calls.ErrInvalidCall)
	}
	assert.Equal(t, 1, f.rings, "nothing more")
	assert.Empty(t, f.window.asked, "the call window untouched")
}
