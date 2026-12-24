package native_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/busypeopleapp/desktop/internal/native"
)

func TestNative_NotifyReply(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.native.Notify(native.Notification{
		Workspace: "ws1", Subtitle: "Acme", Title: "General", Body: "Camille: hi",
		Path: "/chats/c1?message=m1", Key: "k1", Reply: true,
	}))
	require.NoError(t, f.native.Notify(native.Notification{Workspace: "ws1", Title: "Bell", Reply: true}))
	require.Len(t, f.notifier.sent, 2)
	assert.Equal(t, native.CategoryMessage, f.notifier.sent[0].CategoryID)
	assert.Equal(t, "k1", f.notifier.sent[0].Data["key"])
	assert.Empty(t, f.notifier.sent[1].CategoryID, "no reply without a key")
}

func TestNative_Categories(t *testing.T) {
	f := newFixture(t)
	labels := native.EnglishLabels()
	labels.Notifications = native.NotificationLabels{
		Reply: "Répondre", ReplyPlaceholder: "Message", Answer: "Décrocher", Decline: "Refuser",
	}
	f.native.SetLabels(labels)
	f.native.SetLabels(labels) // the same: not again
	require.Len(t, f.notifier.categories, 3)
	msg, call, declineOnly := f.notifier.categories[0], f.notifier.categories[1], f.notifier.categories[2]
	assert.Equal(t, native.CategoryMessage, msg.ID)
	assert.True(t, msg.HasReplyField)
	assert.NotNil(t, msg.Actions, "Wails' macOS code reads null as an error")
	assert.Equal(t, "Répondre", msg.ReplyButtonTitle)
	assert.Equal(t, native.CategoryCall, call.ID)
	assert.Equal(t, []notifications.NotificationAction{
		{ID: native.ActionAnswer, Title: "Décrocher"},
		{ID: native.ActionDecline, Title: "Refuser", Destructive: true},
	}, call.Actions)
	assert.Equal(t, native.CategoryCallDecline, declineOnly.ID)
	assert.Equal(t, []notifications.NotificationAction{
		{ID: native.ActionDecline, Title: "Refuser", Destructive: true},
	}, declineOnly.Actions)
}

func TestNative_Ring(t *testing.T) {
	f := newFixture(t)
	call := native.IncomingCall{
		Workspace: "ws1", Subtitle: "Acme", Call: "call1", Title: "Grace", Body: "Incoming video call",
		Path: "/chats/c1", Key: "k1", Answerable: true,
	}
	require.NoError(t, f.native.Ring(call))
	require.Len(t, f.notifier.sent, 1)
	sent := f.notifier.sent[0]
	assert.Equal(t, native.CategoryCall, sent.CategoryID)
	assert.Equal(t, "Grace", sent.Title)
	assert.Equal(t, "ws1", sent.ThreadID)

	// Another call replaces it, which can't be answered now, then none
	// rings.
	call.Call, call.Key, call.Answerable = "call2", "k2", false
	require.NoError(t, f.native.Ring(call))
	assert.Equal(t, native.CategoryCallDecline, f.notifier.sent[1].CategoryID)
	f.native.StopRinging("ws1")
	f.native.StopRinging("ws1")
	assert.Equal(t, []string{sent.ID, f.notifier.sent[1].ID}, f.notifier.removed)

	assert.ErrorIs(t, f.native.Ring(native.IncomingCall{Workspace: "ws1"}), native.ErrInvalidCall)
}

func TestNative_RingQuiet(t *testing.T) {
	f := newFixture(t)
	item(t, f.native.Menu(), "For an hour").OnClick()
	require.NoError(t, f.native.Ring(native.IncomingCall{Workspace: "ws1", Call: "call1", Key: "k1"}))
	assert.Empty(t, f.notifier.sent, "paused: the window rings")
}

func TestNative_ThreadIDOnWindows(t *testing.T) {
	f := newFixture(t)
	f.os = "windows"
	f.native = f.make(t)
	require.NoError(t, f.native.Notify(native.Notification{Workspace: "ws1", Subtitle: "Acme", Title: "Hi"}))
	require.NoError(t, f.native.Notify(native.Notification{Workspace: "ws1", Title: "Hi"}))
	assert.Equal(t, "Acme", f.notifier.sent[0].ThreadID, "Windows titles the group with it")
	assert.Equal(t, "ws1", f.notifier.sent[1].ThreadID)
}

func TestNative_OpenedActions(t *testing.T) {
	f := newFixture(t)
	f.native.Startup()
	respond := func(action, text string, info map[string]any) {
		f.native.Opened(notifications.NotificationResult{Response: notifications.NotificationResponse{
			ActionIdentifier: action, UserText: text, UserInfo: info,
		}})
	}
	info := map[string]any{"workspace": "ws1", "path": "/chats/c1", "key": "k1"}
	respond("TEXT_REPLY", "On my way", info)
	respond("TEXT_REPLY", "  ", info) // nothing typed
	respond(native.ActionAnswer, "", info)
	respond(native.ActionDecline, "", info)
	respond(notifications.DefaultActionIdentifier, "", info)
	respond(native.ActionAnswer, "", map[string]any{"workspace": "ws1"}) // no key: a click

	assert.Equal(t, []string{
		native.EventNotificationReply + ":ws1/k1:On my way",
		native.EventNotificationAction + ":ws1/k1:answer",
		native.EventNotificationAction + ":ws1/k1:decline",
		native.EventOpenWorkspace + ":ws1/chats/c1",
		native.EventOpenWorkspace + ":ws1",
	}, f.events)
	assert.Equal(t, 2, f.focused, "only the clicks bring the window")
}

func TestNative_OpenedBeforeStartup(t *testing.T) {
	f := newFixture(t)
	f.native.Opened(notifications.NotificationResult{Response: notifications.NotificationResponse{
		UserInfo: map[string]any{"workspace": "ws1", "path": "/chats/c1"},
	}})
	assert.Empty(t, f.events)
	assert.Equal(t, 1, f.focused)
	assert.Equal(t, &native.Link{Workspace: "ws1", Path: "/chats/c1"}, f.native.Startup().Link)
}

func TestNative_OpenedError(t *testing.T) {
	f := newFixture(t)
	f.native.Opened(notifications.NotificationResult{Error: assert.AnError})
	assert.Equal(t, 1, f.focused, "Windows' group header: the window")
}

func TestNative_Show(t *testing.T) {
	f := newFixture(t)
	f.native.Startup()
	f.native.Show(native.Open{Workspace: "ws1", Path: "/chats/c1"})
	f.native.Show(native.Open{Workspace: "ws1", Path: "//elsewhere.example"})
	f.native.Show(native.Open{})
	assert.Equal(t, []string{
		native.EventOpenWorkspace + ":ws1/chats/c1",
		native.EventOpenWorkspace + ":ws1",
	}, f.events)
}
