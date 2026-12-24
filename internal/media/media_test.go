package media_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/busypeopleapp/desktop/internal/media"
)

// system is a fake system: what it lets the app capture, the settings it
// opened.
type system struct {
	access   map[media.Kind]media.Access
	opened   []media.Kind
	openErr  error
	answers  bool
	answered int
}

func (s *system) Access(kind media.Kind) media.Access { return s.access[kind] }

func (s *system) OpenSettings(kind media.Kind) error {
	s.opened = append(s.opened, kind)
	return s.openErr
}

func (s *system) AnswerScreenCapture() bool {
	s.answered++
	return s.answers
}

func TestMedia_Access(t *testing.T) {
	sys := &system{access: map[media.Kind]media.Access{
		media.KindCamera:     media.AccessDenied,
		media.KindMicrophone: media.AccessGranted,
		media.KindScreen:     media.AccessDenied,
	}}
	m := media.New(media.Options{System: sys, Log: slog.New(slog.DiscardHandler)})

	assert.Equal(t, media.AccessDenied, m.Access(media.KindCamera))
	assert.Equal(t, media.AccessGranted, m.Access(media.KindMicrophone))
	assert.Equal(t, media.AccessDenied, m.Access(media.KindScreen))
	assert.Equal(t, media.AccessUnknown, m.Access("location"))
}

func TestMedia_OpenSettings(t *testing.T) {
	var logs bytes.Buffer
	sys := &system{}
	m := media.New(media.Options{System: sys, Log: slog.New(slog.NewTextHandler(&logs, nil))})

	require.NoError(t, m.OpenSettings(media.KindScreen))
	assert.Equal(t, []media.Kind{media.KindScreen}, sys.opened)

	require.ErrorIs(t, m.OpenSettings("location"), media.ErrInvalidKind)
	assert.Len(t, sys.opened, 1, "nothing opened for a kind that isn't one")

	sys.openErr = errors.New("no settings")
	require.Error(t, m.OpenSettings(media.KindCamera))
	assert.Contains(t, logs.String(), "failed to open the privacy settings")
}

func TestMedia_ServiceStartup(t *testing.T) {
	var logs bytes.Buffer
	sys := &system{answers: true}
	m := media.New(media.Options{System: sys, Log: slog.New(slog.NewTextHandler(&logs, nil))})

	require.NoError(t, m.ServiceStartup(context.Background(), application.ServiceOptions{}))
	assert.Equal(t, 1, sys.answered)
	assert.Empty(t, logs.String())

	sys.answers = false
	require.NoError(t, m.ServiceStartup(context.Background(), application.ServiceOptions{}))
	assert.Contains(t, logs.String(), "screen sharing can't be offered")
}

func TestMedia_System(t *testing.T) {
	// The running system: never a panic, an answer for each kind.
	m := media.New(media.Options{Log: slog.New(slog.DiscardHandler)})
	for _, kind := range []media.Kind{media.KindCamera, media.KindMicrophone, media.KindScreen} {
		access := m.Access(kind)
		assert.Contains(t, []media.Access{
			media.AccessGranted, media.AccessDenied, media.AccessRestricted,
			media.AccessNotDetermined, media.AccessUnknown,
		}, access, kind)
		t.Logf("%s: %s", kind, access)
	}
}
