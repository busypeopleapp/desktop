// Command BusyPeople is BusyPeople's desktop app: a Wails shell (Go) around
// the web app's pages, for any BusyPeople instance.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/busypeopleapp/desktop/frontend"
	"github.com/busypeopleapp/desktop/internal/apiclient"
	"github.com/busypeopleapp/desktop/internal/calls"
	"github.com/busypeopleapp/desktop/internal/device"
	"github.com/busypeopleapp/desktop/internal/downloads"
	"github.com/busypeopleapp/desktop/internal/effects"
	"github.com/busypeopleapp/desktop/internal/idle"
	"github.com/busypeopleapp/desktop/internal/keychain"
	"github.com/busypeopleapp/desktop/internal/links"
	"github.com/busypeopleapp/desktop/internal/media"
	"github.com/busypeopleapp/desktop/internal/native"
	"github.com/busypeopleapp/desktop/internal/proxy"
	"github.com/busypeopleapp/desktop/internal/realtime"
	"github.com/busypeopleapp/desktop/internal/secrets"
	"github.com/busypeopleapp/desktop/internal/shell"
	"github.com/busypeopleapp/desktop/internal/signin"
	"github.com/busypeopleapp/desktop/internal/updates"
	"github.com/busypeopleapp/desktop/internal/workspaces"
)

// goosMacOS is [runtime.GOOS] on macOS.
const goosMacOS = "darwin"

// version is the app's version, set at build time (-X main.version=1.2.3).
var version = "dev"

// updateKey is the public key the updates are signed for, base64 of its DER
// (the middle line of `wails3 updater genkey`'s .pub), set at build time with
// the version (-X main.updateKey=...). Without it, or as dev, the app never
// updates.
var updateKey = ""

// updatesURL is where the build reads its updates' manifests, {{channel}}
// standing for the channel (-X main.updatesURL=...): the release workflow
// sets its own repository's. updates.ManifestURL without it.
var updatesURL = ""

// productName is the app's name, in every text.
const productName = "BusyPeople"

func main() {
	logger := newLogger()

	path, err := workspaces.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	registry, err := workspaces.Open(path)
	if err != nil {
		log.Fatal(err)
	}

	var app *application.App
	var nat *native.Native
	// Every request of this client goes to the API of one of the user's
	// workspaces, naming this computer and its system.
	httpClient := &http.Client{
		Timeout:   60 * time.Second,
		Transport: &device.Transport{UserAgent: device.UserAgent(version), Name: device.Name()},
	}
	clients := apiclient.New(httpClient, "desktop/"+version)
	flows := signin.New(clients, browse)
	follow := linkHandler(&app, flows, registry, &nat, logger)

	emit := func(name string, data any) {
		if app != nil {
			app.Event.Emit(name, data)
		}
		// The menu bar lists the workspaces.
		if nat != nil && (name == shell.EventChanged || name == shell.EventSignedOut) {
			nat.Render()
		}
	}
	sh := shell.New(
		clients,
		proxy.New(httpClient, clients.Name()),
		flows,
		registry,
		keychain.New(),
		redirect(),
		emit,
		logger,
	)

	// Closing the window hides it: the app stays in the menu bar until
	// the user quits it.
	var quitting atomic.Bool
	tray := &trayView{}
	menus := &menusView{app: &app}
	upd := newUpdates(&app, &nat, &quitting, filepath.Join(filepath.Dir(path), "updates.json"), emit, logger)
	nat = newNative(nativeDeps{
		updates:   upd,
		shell:     sh,
		app:       &app,
		tray:      tray,
		menus:     menus,
		quitting:  &quitting,
		prefsPath: filepath.Join(filepath.Dir(path), "preferences.json"),
		emit:      emit,
		log:       logger,
	})
	sockets := realtime.New(registry, emit, logger)
	shareStatus(sh, sockets, nat)
	callsService := newCalls(sockets, &app, emit, logger)

	app = application.New(application.Options{
		Name:        productName,
		Description: "Projects and tasks, documents, chats, calls and calendars for your team, in one place",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(sh),
			application.NewService(nat),
			application.NewService(newSecrets(filepath.Dir(path), logger)),
			// The pages' realtime sockets, which the servers take only from
			// their workspaces' addresses: opened here as those would.
			application.NewService(sockets),
			application.NewService(callsService),                              // the call window's
			application.NewService(media.New(media.Options{Log: logger})),     // screen sharing, privacy settings
			application.NewService(effects.New(effects.Options{Log: logger})), // the camera effects' inference
			application.NewService(upd),
			application.NewService(&lifecycle{shell: sh, idle: newIdle(sockets, logger)}),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(frontend.Dist()),
			Middleware: newDownloads(&app, &nat, logger).Middleware,
		},
		// The sign-in's code comes back at busypeople://, which the system
		// may give to a second launch of the app (Windows, Linux): it hands
		// it to the running one.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "app.busypeople.desktop",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				follow.SecondLaunch(data.Args)
			},
		},
		Mac: application.MacOptions{
			// The app stays in the menu bar with its window closed.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// Quitting (⌘Q, the menus) closes the window for good.
		ShouldQuit: func() bool {
			quitting.Store(true)
			return true
		},
	})
	tray.attach(app.SystemTray.New())
	startUpdates(app, nat, logger)
	newMainWindow(app, nat, &quitting)
	menus.attach(app)
	followLinks(app, follow.Handle)
	followWake(app, httpClient, emit, logger)

	if err = app.Run(); err != nil {
		log.Fatal(err)
	}
}

// newSecrets keeps the pages' encryption secrets, which web keeps in its
// key vault in a browser, in dir's e2ee.json, sealed with a key of the
// keychain.
func newSecrets(dir string, log *slog.Logger) *secrets.Store {
	return secrets.New(
		filepath.Join(dir, "e2ee.json"),
		keychain.New(),
		func(err error) bool { return errors.Is(err, keychain.ErrNotFound) },
		log,
	)
}

// nativeDeps are what the native service is made with.
type nativeDeps struct {
	shell     *shell.Shell
	app       **application.App
	tray      *trayView
	menus     *menusView
	quitting  *atomic.Bool
	updates   *updates.Updates
	prefsPath string
	emit      func(string, any)
	log       *slog.Logger
}

// newNative makes the service of the system around the page: the
// notifications (in the macOS bundle only: they need its identifier), the
// Dock, start at login and the menu bar.
func newNative(d nativeDeps) *native.Native {
	logs, err := logPath()
	if err != nil {
		logs = ""
	}
	var notifier native.Notifier
	var notes *notifications.NotificationService
	if inBundle() {
		notes = notifications.New()
		notifier = notes
	}
	nat, err := native.New(native.Options{
		Version:   version,
		Notifier:  notifier,
		Dock:      dock.New(),
		Autostart: autostart{app: d.app},
		Tray:      d.tray,
		PrefsPath: d.prefsPath,
		Workspaces: func() []native.Workspace {
			list := d.shell.Workspaces()
			out := make([]native.Workspace, len(list))
			for i, ws := range list {
				out[i] = native.Workspace{
					ID: ws.ID, Name: ws.Name, SignedIn: ws.SignedIn, UpdateRequired: ws.UpdateRequired != "",
				}
			}
			return out
		},
		SetStatus: func(ctx context.Context, status native.Status) error {
			return d.shell.SetStatus(ctx, apiclient.Status(status))
		},
		Emit:   d.emit,
		Focus:  func() { showMain(*d.app) },
		Reveal: func(path string) { _ = (*d.app).Env.OpenFileManager(path, true) },
		Menus:  d.menus,
		OpenURL: func(address string) {
			if openErr := (*d.app).Browser.OpenURL(address); openErr != nil {
				d.log.Warn("failed to open the browser", "error", openErr)
			}
		},
		DevTools:      func() { openDevTools(*d.app) },
		Website:       websiteURL,
		ReportProblem: reportURL,
		LogPath:       logs,
		Licenses:      func() { openLicenses(*d.app, d.log) },
		Quit: func() {
			d.quitting.Store(true)
			(*d.app).Quit()
		},
		Updates: d.updates,
		Log:     d.log,
	})
	if err != nil {
		log.Fatal(err)
	}
	if notes != nil {
		// Called on the system's thread: answered on a goroutine.
		notes.OnNotificationResponse(func(r notifications.NotificationResult) { go nat.Opened(r) })
	}
	return nat
}

// newMainWindow opens the app's window. Closing it hides it, unless the
// app quits; a click on the Dock's icon brings it back.
func newMainWindow(app *application.App, nat *native.Native, quitting *atomic.Bool) {
	// ⌘1 to ⌘9 open the workspaces, as the menu bar shows. The window
	// takes ⌘ keys before the page sees them: Go handles them.
	keys := map[string]func(application.Window){}
	for i := range native.MaxShortcuts {
		keys["CmdOrCtrl+"+strconv.Itoa(i+1)] = func(application.Window) { nat.OpenNth(i) }
	}
	// Finding a text in the page, which the webview has nothing for.
	keys[native.FindShortcut] = func(application.Window) { nat.Find() }
	keys[native.FindNextShortcut] = func(application.Window) { nat.FindNext() }
	keys[native.FindPreviousShortcut] = func(application.Window) { nat.FindPrevious() }
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     productName,
		Width:     1200,
		Height:    800,
		MinWidth:  480,
		MinHeight: 480,
		Mac: application.MacWindow{
			// The system's own title bar: double-click zooms, and the
			// window's buttons cover nothing of the pages.
			TitleBar: application.MacTitleBarDefault,
		},
		URL:         "/",
		KeyBindings: keys,
		// The developer console (the Window menu), in builds with the
		// devtools tag: Linux asks for it here too.
		DevToolsEnabled: true,
		// Voice messages (calls run in the call window).
		Permissions: mediaPermissions,
	})
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		win.Hide()
		e.Cancel()
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		showMain(app)
	})
}

// lifecycle starts and stops the shell's background work with the app.
type lifecycle struct {
	shell *shell.Shell
	idle  *idle.Watcher
}

// ServiceStartup starts the sessions' refreshes and the idle watcher.
func (l *lifecycle) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	l.idle.Start(ctx)
	return l.shell.Start(ctx)
}

// ServiceShutdown stops them.
func (l *lifecycle) ServiceShutdown() error {
	l.idle.Stop()
	return l.shell.Stop()
}

// newDownloads saves the pages' downloads in the Downloads folder, and
// opens the exports shown with the system's app for them.
func newDownloads(app **application.App, nat **native.Native, log *slog.Logger) *downloads.Downloads {
	dir, err := downloads.DefaultDir()
	if err != nil {
		log.Warn("no Downloads folder: downloads go to the temporary folder", "error", err)
		dir = os.TempDir()
	}
	return downloads.New(downloads.Options{
		Dir:  dir,
		Temp: filepath.Join(os.TempDir(), productName),
		Saved: func(path string) {
			if *nat != nil {
				(*nat).Downloaded(path)
			}
		},
		Open: func(path string) error { return (*app).Browser.OpenFile(path) },
		Log:  log,
	})
}

// newIdle watches whether the user is idle on this computer and tells the
// servers, on the realtime sockets: they show the user away once every
// device of theirs is idle.
func newIdle(sockets *realtime.Sockets, log *slog.Logger) *idle.Watcher {
	return idle.New(idle.Options{Changed: sockets.SetIdle, Log: log})
}

// redirect is how the browser hands the sign-in code back: the app's scheme
// when it runs from its macOS bundle, which declares it; a loopback server
// otherwise (a development build, Windows and Linux until their installers
// register the scheme).
func redirect() signin.Redirect {
	if inBundle() {
		return signin.ViaScheme
	}
	return signin.ViaLoopback
}

// inBundle tells whether the app runs from its macOS bundle.
func inBundle() bool {
	exe, err := os.Executable()
	return err == nil && runtime.GOOS == goosMacOS && strings.Contains(exe, ".app/Contents/MacOS/")
}

// showMain brings the main window to the front.
func showMain(app *application.App) {
	if app == nil {
		return
	}
	if w, ok := app.Window.GetByName("main"); ok {
		w.Show()
		w.Focus()
	}
}

// surfaceMain brings the main window forward when it is hidden or
// minimized (a call ringing in its page); shown, it stays as it is.
func surfaceMain(app *application.App) {
	if app == nil {
		return
	}
	w, ok := app.Window.GetByName("main")
	if !ok || (w.IsVisible() && !w.IsMinimised()) {
		return
	}
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Show()
	w.Focus()
}

// followLinks follows the busypeople:// URLs the app is started with: as
// an event on macOS, as arguments on Windows and Linux (a second launch's
// go to the running app, see SingleInstance).
func followLinks(app *application.App, follow func(string)) {
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		follow(e.Context().URL())
	})
	for _, arg := range os.Args[1:] {
		follow(arg)
	}
}

// linkHandler follows the busypeople:// URLs: the sign-in's code coming
// back, or a workspace's page a browser handed to the app (links).
func linkHandler(
	app **application.App, flows *signin.Flows, registry *workspaces.Registry, nat **native.Native, log *slog.Logger,
) links.Handler {
	return links.Handler{
		SignIn: flows.HandleURL,
		Held:   registry.List,
		Follow: func(t links.Target) {
			if *nat != nil {
				(*nat).Follow(native.Link{Workspace: t.Workspace, Path: t.Path, Address: t.Address})
			}
		},
		Show: func() { showMain(*app) },
		Log:  log,
	}
}

// updatesOn tells whether this build updates itself: a release's, with
// its version and the updates' key. On Linux, only the AppImage does (the
// system sets APPIMAGE when it runs one): the .deb and .rpm are installed
// in /usr, which the app can't write, and update through APT or DNF.
func updatesOn() bool {
	if runtime.GOOS == "linux" && os.Getenv("APPIMAGE") == "" {
		return false
	}
	return version != "dev" && updateKey != ""
}

// newUpdates makes the updates' service, off unless updatesOn. Its menu
// is the menu bar's; restarting closes the windows for good.
func newUpdates(
	app **application.App, nat **native.Native, quitting *atomic.Bool, statePath string,
	emit func(string, any), log *slog.Logger,
) *updates.Updates {
	o := updates.Options{
		Emit: emit,
		Changed: func() {
			if *nat != nil {
				(*nat).Render()
			}
		},
		Quitting:  quitting.Store,
		Version:   version,
		StatePath: statePath,
		Log:       log,
	}
	if updatesOn() {
		o.Engine = appUpdater{app: app}
	}
	return updates.New(o)
}

// startUpdates sets Wails' updater up: the user's channel's manifest, at
// updatesURL (BUSYPEOPLE_UPDATES_URL in its place, to try a release: the signature
// is checked all the same), the key the releases must be signed for, no
// window of its own (the menu bar and the page tell).
func startUpdates(app *application.App, nat *native.Native, log *slog.Logger) {
	if !updatesOn() {
		return
	}
	key, err := base64.StdEncoding.DecodeString(updateKey)
	if err != nil {
		log.Error("the updates' key is not base64: no updates", "error", err)
		return
	}
	url := updates.ManifestURL
	if updatesURL != "" {
		url = updatesURL
	}
	if v := os.Getenv("BUSYPEOPLE_UPDATES_URL"); v != "" {
		url = v
	}
	channels, err := updates.NewChannels(url, nat.BetaUpdates)
	if err == nil {
		err = app.Updater.Init(updater.Config{
			CurrentVersion: version,
			Providers:      []updater.Provider{channels},
			PublicKey:      key,
			Window:         updater.WindowNone,
		})
	}
	if err != nil {
		log.Error("failed to set the updates up", "error", err)
		return
	}
	log.Info("updates on", "version", version, "manifests", url)
}

// appUpdater is Wails' updater, once the app is made.
type appUpdater struct {
	app **application.App
}

func (a appUpdater) Check(ctx context.Context) (*updater.Release, error) {
	return (*a.app).Updater.Check(ctx)
}

func (a appUpdater) DownloadAndInstall(ctx context.Context) error {
	return (*a.app).Updater.DownloadAndInstall(ctx)
}

func (a appUpdater) Restart(ctx context.Context) error {
	return (*a.app).Updater.Restart(ctx)
}

// browse opens an address in the default browser.
func browse(address string) error {
	switch runtime.GOOS {
	case goosMacOS:
		return exec.CommandContext(context.Background(), "open", address).Run()
	case "windows":
		return exec.CommandContext(context.Background(), "rundll32", "url.dll,FileProtocolHandler", address).Run()
	default:
		return exec.CommandContext(context.Background(), "xdg-open", address).Run()
	}
}

// shareStatus makes the status the same everywhere. One chosen in a page is
// the app's: every workspace gets it, and the menu bar shows it. One chosen
// elsewhere (the browser, the phone), which a server says, is followed the
// same way, other servers included.
func shareStatus(sh *shell.Shell, sockets *realtime.Sockets, nat *native.Native) {
	sh.OnStatusChosen(func(ctx context.Context, status apiclient.Status) error {
		return nat.ChooseStatus(ctx, native.Status(status))
	})
	sockets.OnOwnStatus(func(_, status string) {
		go func() { _ = nat.FollowStatus(context.Background(), native.Status(status)) }()
	})
}

// newCalls makes the call window and its service. A link followed in the
// call window opens in the main window.
func newCalls(
	sockets *realtime.Sockets, app **application.App, emit func(string, any), log *slog.Logger,
) *calls.Calls {
	win := &callWindow{app: app, gone: sockets.CloseWindow}
	service := calls.New(win, func(workspace, path string) {
		emit(native.EventOpenWorkspace, native.Open{Workspace: workspace, Path: path})
		showMain(*app)
	}, func() { surfaceMain(*app) }, log)
	win.closed = service.Closed
	return service
}
