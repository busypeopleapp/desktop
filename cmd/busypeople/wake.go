package main

import (
	"log/slog"
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// eventWoke tells the pages, without data, that the computer woke up.
const eventWoke = "system:woke"

// followWake has the pages check their realtime sockets when the computer
// wakes up: a window left open through the sleep hears nothing by itself, and
// would find a dead socket only by its pings. The connections kept from before
// are dropped first, for the requests that follow not to wait on a dead one.
func followWake(app *application.App, client *http.Client, emit func(string, any), log *slog.Logger) {
	app.Event.OnApplicationEvent(events.Common.SystemDidWake, func(*application.ApplicationEvent) {
		log.Info("the computer woke up")
		client.CloseIdleConnections()
		emit(eventWoke, nil)
	})
}
