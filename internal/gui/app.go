//go:build !nogui

package gui

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The window's sizes. The page is laid out for a desktop window and nothing
// narrower: every page is checked at the minimum, and the default opens at a
// size that shows the problem list without a line of it wrapping.
const (
	WindowWidth     = 1360
	WindowHeight    = 860
	WindowMinWidth  = 1120
	WindowMinHeight = 700
)

// HasGUI is false in a `-tags nogui` build.
const HasGUI = true

// Run starts the desktop app: one window showing the page in-process, and
// the Browser access the user turned on in Settings. Quitting the app stops
// the browser page with it.
func Run(version string) error {
	// `wails3 dev` always points the app at a frontend dev server (Vite's).
	// ALGOX has none: the page is embedded and served by Handler, so a change
	// to it is picked up by dev mode's rebuild instead.
	os.Unsetenv("FRONTEND_DEVSERVER_URL")

	data := OpenData()
	defer data.Close()
	page := NewAppPage(NewHandler(version, true, nil, data))
	window := NewHandler(version, false, page, data)

	app := application.New(application.Options{
		Name:        "ALGOX",
		Description: "ALGOX",
		Assets:      application.AssetOptions{Handler: window},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: page.Stop,
	})
	// The page's links to an OJ open in the user's browser: the window is a
	// WebKit view, and a link asking for a new window has none to open in.
	window.OpenURL = app.Browser.OpenURL
	page.Start()

	// Below WindowMinWidth the window can't be dragged, so a layout that breaks
	// there can't be reached.
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "ALGOX",
		Width:            WindowWidth,
		Height:           WindowHeight,
		MinWidth:         WindowMinWidth,
		MinHeight:        WindowMinHeight,
		Mac:              macWindow(),
		BackgroundColour: application.NewRGB(244, 244, 246),
		URL:              "/",
	})
	// macOS restyles the window after it is created — the hidden title bar is
	// a change to its style mask — and a restyle can drop the minimum those
	// options set, leaving a window that drags smaller than any page is laid
	// out for. So the minimum is set again once the window is on screen.
	w.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		w.SetMinSize(WindowMinWidth, WindowMinHeight)
	})
	return app.Run()
}

// macWindow is the desktop window's Mac chrome. No InvisibleTitleBarHeight:
// that strip drags on the first click of a double-click, so the window never
// zooms. The sidebar's top and the header are the drag region instead
// (--wails-draggable on the page), and Wails zooms on a double-click there.
func macWindow() application.MacWindow {
	return application.MacWindow{
		Backdrop: application.MacBackdropNormal,
		TitleBar: application.MacTitleBarHiddenInset,
	}
}
