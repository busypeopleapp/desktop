package native

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// EventNotificationReply is sent to the page, with a Reply, when the user
// answered a chat's notification in its reply field.
const EventNotificationReply = "notification:reply"

// EventNotificationAction is sent to the page, with an Action, when the
// user chose a button of a notification: a call's Answer or Decline.
const EventNotificationAction = "notification:action"

// The notifications' categories: their buttons, registered with the
// system once the page gave their labels.
const (
	// CategoryMessage is a chat's: a reply field.
	CategoryMessage = "message"
	// CategoryCall is a call ringing: Answer and Decline.
	CategoryCall = "call"
	// CategoryCallDecline is a call that can't be answered now (outside
	// work hours, a read-only workspace): Decline only.
	CategoryCallDecline = "call-decline"
)

// The buttons of CategoryCall, as an Action names them.
const (
	ActionAnswer  = "answer"
	ActionDecline = "decline"
)

// ErrInvalidCall is a call without its workspace, id or key.
var ErrInvalidCall = errors.New("native: a call needs its workspace, id and key")

// NotificationLabels are the notifications' buttons, in the user's
// language.
type NotificationLabels struct {
	// Reply is the reply field's button, ReplyPlaceholder its hint.
	Reply            string `json:"reply"`
	ReplyPlaceholder string `json:"replyPlaceholder"`
	// Answer and Decline are a call's.
	Answer  string `json:"answer"`
	Decline string `json:"decline"`
}

// Reply is what EventNotificationReply carries: the text the user typed
// in a notification's reply field.
type Reply struct {
	// Workspace is the workspace's id, Key the page's name for the
	// notification.
	Workspace string `json:"workspace"`
	Key       string `json:"key"`
	// Path is the page the notification opens, for the page to open it
	// when it can't send the reply any more.
	Path string `json:"path,omitempty"`
	Text string `json:"text"`
}

// Action is what EventNotificationAction carries: the button chosen.
type Action struct {
	// Workspace is the workspace's id, Key the page's name for the
	// notification.
	Workspace string `json:"workspace"`
	Key       string `json:"key"`
	// Path is the page the notification opens, for the page to open it
	// when it can't act any more.
	Path string `json:"path,omitempty"`
	// Action is ActionAnswer or ActionDecline.
	Action string `json:"action"`
}

// IncomingCall is a call ringing for the user in a workspace, as its
// notification shows it.
type IncomingCall struct {
	// Workspace is the workspace's id, Subtitle its name.
	Workspace string `json:"workspace"`
	Subtitle  string `json:"subtitle"`
	// Call is the call's id.
	Call string `json:"call"`
	// Title says who calls, Body what it is.
	Title string `json:"title"`
	Body  string `json:"body"`
	// Path is the page a click opens: the call's chat.
	Path string `json:"path,omitempty"`
	// Key is the page's name for it, which Answer and Decline come back
	// with.
	Key string `json:"key"`
	// Answerable gives it Answer; without, Decline only.
	Answerable bool `json:"answerable"`
}

// Ring shows a call ringing in a workspace: a notification with Answer
// (when it can be answered now) and Decline, in place of the workspace's call shown before. Not while the
// user paused the notifications or chose not to be disturbed: the call
// still rings in the window.
func (n *Native) Ring(call IncomingCall) error {
	if call.Workspace == "" || call.Call == "" || call.Key == "" {
		return ErrInvalidCall
	}
	n.StopRinging(call.Workspace)
	if n.o.Notifier == nil || n.quiet() || !n.allowedToNotify() {
		return nil
	}
	id := fmt.Sprintf("call-%s-%s", call.Workspace, call.Call)
	category := CategoryCallDecline
	if call.Answerable {
		category = CategoryCall
	}
	err := n.o.Notifier.SendNotificationWithActions(notifications.NotificationOptions{
		ID:         id,
		Title:      call.Title,
		Subtitle:   call.Subtitle,
		Body:       call.Body,
		CategoryID: category,
		ThreadID:   n.threadID(call.Workspace, call.Subtitle),
		Data:       map[string]any{"workspace": call.Workspace, "path": call.Path, "key": call.Key},
	})
	if err != nil {
		return err
	}
	n.mu.Lock()
	n.ringing[call.Workspace] = id
	n.mu.Unlock()
	return nil
}

// StopRinging takes a workspace's call notification away: its call rings
// no more. Windows can't: its notification goes away by itself.
func (n *Native) StopRinging(workspace string) {
	n.mu.Lock()
	id := n.ringing[workspace]
	delete(n.ringing, workspace)
	n.mu.Unlock()
	if id == "" || n.o.Notifier == nil {
		return
	}
	if err := n.o.Notifier.RemoveDeliveredNotification(id); err != nil {
		n.o.Log.Warn("failed to remove a call's notification", "error", err)
	}
}

// Show brings the window to the front at a page of a workspace, as a
// click on its notification does: the page asks when it can't act on a
// notification's button any more. Before the page started, it waits for
// it (Startup). Only a page of the workspace (one "/").
func (n *Native) Show(open Open) {
	if open.Workspace == "" {
		return
	}
	if !strings.HasPrefix(open.Path, "/") || strings.HasPrefix(open.Path, "//") {
		open.Path = ""
	}
	n.mu.Lock()
	if !n.started {
		n.link = &Link{Workspace: open.Workspace, Path: open.Path}
		n.mu.Unlock()
		n.o.Focus()
		return
	}
	n.mu.Unlock()
	n.open(EventOpenWorkspace, open)
}

// replyAction is the action of a reply field, as Wails names it on macOS
// and Windows (Linux has none).
const replyAction = "TEXT_REPLY"

// act sends a notification's reply or button to the page; false for a
// click, or a button of a notification the page didn't name.
func (n *Native) act(workspace, path string, response notifications.NotificationResponse) bool {
	key, _ := response.UserInfo["key"].(string)
	if key == "" {
		return false
	}
	switch response.ActionIdentifier {
	case replyAction:
		if text := strings.TrimSpace(response.UserText); text != "" {
			n.o.Emit(EventNotificationReply, Reply{Workspace: workspace, Key: key, Path: path, Text: response.UserText})
		}
		return true
	case ActionAnswer, ActionDecline:
		n.o.Emit(
			EventNotificationAction,
			Action{Workspace: workspace, Key: key, Path: path, Action: response.ActionIdentifier},
		)
		return true
	default:
		return false
	}
}

// registerCategories registers the notifications' categories with the
// system, again when their labels changed.
func (n *Native) registerCategories(labels NotificationLabels) {
	if n.o.Notifier == nil {
		return
	}
	n.mu.Lock()
	same := n.categories != nil && *n.categories == labels
	n.mu.Unlock()
	if same {
		return
	}
	categories := []notifications.NotificationCategory{
		{
			ID: CategoryMessage,
			// No buttons but an empty list: Wails' macOS code can't
			// read null (a nil slice).
			Actions:          []notifications.NotificationAction{},
			HasReplyField:    true,
			ReplyPlaceholder: labels.ReplyPlaceholder,
			ReplyButtonTitle: labels.Reply,
		},
		{
			ID: CategoryCall,
			Actions: []notifications.NotificationAction{
				{ID: ActionAnswer, Title: labels.Answer},
				{ID: ActionDecline, Title: labels.Decline, Destructive: true},
			},
		},
		{
			ID: CategoryCallDecline,
			Actions: []notifications.NotificationAction{
				{ID: ActionDecline, Title: labels.Decline, Destructive: true},
			},
		},
	}
	for _, c := range categories {
		if err := n.o.Notifier.RegisterNotificationCategory(c); err != nil {
			n.o.Log.Warn("failed to register a notifications' category", "category", c.ID, "error", err)
			return
		}
	}
	n.mu.Lock()
	n.categories = &labels
	n.mu.Unlock()
}

// threadID groups a workspace's notifications: its id, or on Windows,
// which titles the group with it, its name.
func (n *Native) threadID(workspace, name string) string {
	if n.o.OS == "windows" && name != "" {
		return name
	}
	return workspace
}

// englishNotificationLabels are the notifications' buttons until the page
// gives them.
func englishNotificationLabels() NotificationLabels {
	return NotificationLabels{
		Reply:            "Reply",
		ReplyPlaceholder: "Message",
		Answer:           "Answer",
		Decline:          "Decline",
	}
}
