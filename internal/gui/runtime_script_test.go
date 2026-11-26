package gui

import (
	"io/fs"
	"strings"
	"testing"
)

// The bars at the window's top only declare a drag region in CSS
// (--wails-draggable). Wails' runtime script is what reads it: it starts the
// drag and turns a double-click there into the window's zoom. Leave the script
// out and both bars are drawn but inert - the window can be neither dragged nor
// zoomed by them.
func TestThePageLoadsTheWailsRuntimeInTheWindow(t *testing.T) {
	js, err := fs.ReadFile(Assets(), "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	if !strings.Contains(src, `"/wails/runtime.js"`) {
		t.Fatal(`app.js does not load "/wails/runtime.js": the drag region would do nothing`)
	}
	if !strings.Contains(src, "!App.state.web") || !strings.Contains(src, "loadRuntime();") {
		t.Fatal("app.js must load the runtime only in the window: a browser has no /wails/runtime.js")
	}
}
