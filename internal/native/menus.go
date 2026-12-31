package native

import (
	"fmt"
	"maps"
	"strconv"
)

// Role is one of the system's own menu items: the system runs it, in the
// window in front (copy and paste in the page, minimize...).
type Role string

// The system's items the app's menus use.
const (
	RoleAbout              Role = "about"
	RoleServices           Role = "services"
	RoleHide               Role = "hide"
	RoleHideOthers         Role = "hideOthers"
	RoleShowAll            Role = "showAll"
	RoleCloseWindow        Role = "closeWindow"
	RoleUndo               Role = "undo"
	RoleRedo               Role = "redo"
	RoleCut                Role = "cut"
	RoleCopy               Role = "copy"
	RolePaste              Role = "paste"
	RolePasteAndMatchStyle Role = "pasteAndMatchStyle"
	RoleDelete             Role = "delete"
	RoleSelectAll          Role = "selectAll"
	RoleReload             Role = "reload"
	RoleActualSize         Role = "actualSize"
	RoleZoomIn             Role = "zoomIn"
	RoleZoomOut            Role = "zoomOut"
	RoleFullScreen         Role = "fullScreen"
	RoleMinimize           Role = "minimize"
	RoleZoom               Role = "zoom"
	RoleBringAllToFront    Role = "bringAllToFront"
)

// DevToolsShortcut opens the developer console, as in browsers.
const DevToolsShortcut = "CmdOrCtrl+Alt+I"

// The shortcuts of finding a text in the page, as in browsers.
const (
	FindShortcut         = "CmdOrCtrl+F"
	FindNextShortcut     = "CmdOrCtrl+G"
	FindPreviousShortcut = "CmdOrCtrl+Shift+G"
)

// licensesPath is the Licenses page of a workspace, in its settings.
const licensesPath = "/licences"

// QuitShortcut quits the app.
const QuitShortcut = "CmdOrCtrl+Q"

// MenuLabels are the texts of the app's menus, in the user's language.
type MenuLabels struct {
	About              string `json:"about"`
	Services           string `json:"services"`
	Hide               string `json:"hide"`
	HideOthers         string `json:"hideOthers"`
	ShowAll            string `json:"showAll"`
	File               string `json:"file"`
	CloseWindow        string `json:"closeWindow"`
	Edit               string `json:"edit"`
	Undo               string `json:"undo"`
	Redo               string `json:"redo"`
	Cut                string `json:"cut"`
	Copy               string `json:"copy"`
	Paste              string `json:"paste"`
	PasteAndMatchStyle string `json:"pasteAndMatchStyle"`
	Delete             string `json:"delete"`
	SelectAll          string `json:"selectAll"`
	Find               string `json:"find"`
	FindNext           string `json:"findNext"`
	FindPrevious       string `json:"findPrevious"`
	View               string `json:"view"`
	Reload             string `json:"reload"`
	ActualSize         string `json:"actualSize"`
	ZoomIn             string `json:"zoomIn"`
	ZoomOut            string `json:"zoomOut"`
	FullScreen         string `json:"fullScreen"`
	Window             string `json:"window"`
	Minimize           string `json:"minimize"`
	Zoom               string `json:"zoom"`
	DevTools           string `json:"devTools"`
	BringAllToFront    string `json:"bringAllToFront"`
	Help               string `json:"help"`
	Website            string `json:"website"`
	ReportProblem      string `json:"reportProblem"`
	Licenses           string `json:"licenses"`
	ShowLogs           string `json:"showLogs"`
}

// AppMenus is the app's menus, as they are now: on macOS the menu bar's
// (BusyPeople, File, Edit, View, Window, Help), elsewhere the windows'
// (File, View, Window, Help). The Window menu lists the workspaces, with
// ⌘1 to ⌘9.
//
// Linux has no Edit menu: Wails' items there do nothing, and their
// shortcuts would take Ctrl+C and Ctrl+V from the page.
//
//wails:ignore
func (n *Native) AppMenus() []Item {
	n.mu.Lock()
	l := n.labels
	counts := maps.Clone(n.counts)
	current := n.current
	n.mu.Unlock()
	m := l.Menus
	mac := n.o.OS == "darwin"

	var menus []Item
	if mac {
		menus = append(menus, Item{Label: "BusyPeople", Children: []Item{
			{Label: m.About, Role: RoleAbout},
			{Separator: true},
			{Label: m.Services, Role: RoleServices},
			{Separator: true},
			{Label: m.Hide, Role: RoleHide},
			{Label: m.HideOthers, Role: RoleHideOthers},
			{Label: m.ShowAll, Role: RoleShowAll},
			{Separator: true},
			{Label: l.Quit, Accelerator: QuitShortcut, OnClick: n.o.Quit},
		}})
		menus = append(menus, Item{Label: m.File, Children: []Item{
			{Label: m.CloseWindow, Role: RoleCloseWindow},
		}})
		menus = append(menus, Item{Label: m.Edit, Children: []Item{
			{Label: m.Undo, Role: RoleUndo},
			{Label: m.Redo, Role: RoleRedo},
			{Separator: true},
			{Label: m.Cut, Role: RoleCut},
			{Label: m.Copy, Role: RoleCopy},
			{Label: m.Paste, Role: RolePaste},
			{Label: m.PasteAndMatchStyle, Role: RolePasteAndMatchStyle},
			{Label: m.Delete, Role: RoleDelete},
			{Label: m.SelectAll, Role: RoleSelectAll},
			{Separator: true},
			{Label: m.Find, Accelerator: FindShortcut, OnClick: n.Find},
			{Label: m.FindNext, Accelerator: FindNextShortcut, OnClick: n.FindNext},
			{Label: m.FindPrevious, Accelerator: FindPreviousShortcut, OnClick: n.FindPrevious},
		}})
	} else {
		menus = append(menus, Item{Label: m.File, Children: []Item{
			{Label: l.Quit, Accelerator: QuitShortcut, OnClick: n.o.Quit},
		}})
	}
	menus = append(menus, Item{Label: m.View, Children: []Item{
		{Label: m.Reload, Role: RoleReload},
		{Separator: true},
		{Label: m.ActualSize, Role: RoleActualSize},
		{Label: m.ZoomIn, Role: RoleZoomIn},
		{Label: m.ZoomOut, Role: RoleZoomOut},
		{Separator: true},
		{Label: m.FullScreen, Role: RoleFullScreen},
	}})

	window := []Item{
		{Label: m.Minimize, Role: RoleMinimize},
		{Label: m.Zoom, Role: RoleZoom},
	}
	if workspaces := n.workspaceItems(l, counts, current); len(workspaces) > 0 {
		window = append(append(window, Item{Separator: true}), workspaces...)
	}
	if n.o.DevTools != nil {
		window = append(window,
			Item{Separator: true},
			Item{Label: m.DevTools, Accelerator: DevToolsShortcut, OnClick: n.o.DevTools},
		)
	}
	if mac {
		window = append(window, Item{Separator: true}, Item{Label: m.BringAllToFront, Role: RoleBringAllToFront})
	}
	menus = append(menus, Item{Label: m.Window, Children: window})

	if help := n.helpItems(m); len(help) > 0 {
		menus = append(menus, Item{Label: m.Help, Children: help})
	}
	return menus
}

// helpItems is the Help menu: the website, reporting a problem, the
// third-party licenses, the logs.
func (n *Native) helpItems(m MenuLabels) []Item {
	var items []Item
	if n.o.OpenURL != nil {
		if address := n.o.Website; address != "" {
			items = append(items, Item{Label: m.Website, OnClick: func() { n.o.OpenURL(address) }})
		}
		if address := n.o.ReportProblem; address != "" {
			items = append(items, Item{Label: m.ReportProblem, OnClick: func() { n.o.OpenURL(address) }})
		}
	}
	if n.o.Licenses != nil {
		items = append(items, Item{Label: m.Licenses, OnClick: n.openLicenses})
	}
	if path := n.o.LogPath; path != "" && n.o.Reveal != nil {
		if len(items) > 0 {
			items = append(items, Item{Separator: true})
		}
		items = append(items, Item{Label: m.ShowLogs, OnClick: func() { n.o.Reveal(path) }})
	}
	return items
}

// openLicenses shows the Licenses page of the workspace shown, or the text
// when its pages aren't there: signing in, the list of workspaces.
func (n *Native) openLicenses() {
	n.mu.Lock()
	current := n.current
	n.mu.Unlock()
	if current != "" && n.o.Workspaces != nil {
		for _, ws := range n.o.Workspaces() {
			if ws.ID == current && ws.SignedIn && !ws.UpdateRequired {
				n.open(EventOpenWorkspace, Open{Workspace: current, Path: licensesPath})
				return
			}
		}
	}
	n.o.Licenses()
}

// workspaceItems lists the workspaces, the one shown checked, each with
// its unread count and its shortcut (⌘1 to ⌘9, which the window takes
// too).
func (n *Native) workspaceItems(l Labels, counts map[string]int, current string) []Item {
	if n.o.Workspaces == nil {
		return nil
	}
	var items []Item
	for i, ws := range n.o.Workspaces() {
		label := ws.Name
		switch {
		case !ws.SignedIn:
			label = fmt.Sprintf(l.SignedOut, ws.Name)
		case counts[ws.ID] > 0:
			label = fmt.Sprintf("%s (%s)", ws.Name, badgeLabel(counts[ws.ID]))
		}
		id := ws.ID
		item := Item{
			Label:     label,
			Checkable: true,
			Checked:   id == current,
			OnClick:   func() { n.open(EventOpenWorkspace, Open{Workspace: id}) },
		}
		if i < MaxShortcuts {
			item.Accelerator = "CmdOrCtrl+" + strconv.Itoa(i+1)
		}
		items = append(items, item)
	}
	return items
}

// englishMenuLabels are the app's menus' texts until the page gives them.
func englishMenuLabels() MenuLabels {
	return MenuLabels{
		About:              "About BusyPeople",
		Services:           "Services",
		Hide:               "Hide BusyPeople",
		HideOthers:         "Hide others",
		ShowAll:            "Show all",
		File:               "File",
		CloseWindow:        "Close window",
		Edit:               "Edit",
		Undo:               "Undo",
		Redo:               "Redo",
		Cut:                "Cut",
		Copy:               "Copy",
		Paste:              "Paste",
		PasteAndMatchStyle: "Paste and match style",
		Delete:             "Delete",
		SelectAll:          "Select all",
		Find:               "Find…",
		FindNext:           "Find next",
		FindPrevious:       "Find previous",
		View:               "View",
		Reload:             "Reload",
		ActualSize:         "Actual size",
		ZoomIn:             "Zoom in",
		ZoomOut:            "Zoom out",
		FullScreen:         "Full screen",
		Window:             "Window",
		Minimize:           "Minimize",
		Zoom:               "Zoom",
		DevTools:           "Developer console",
		BringAllToFront:    "Bring all to front",
		Help:               "Help",
		Website:            "BusyPeople website",
		ReportProblem:      "Report a problem…",
		Licenses:           "Third-party licenses",
		ShowLogs:           "Show the logs",
	}
}
