//go:build !nogui

package gui

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A native invisible title bar drags on the first click, so a double-click
// on the window's top never zooms. The page's header is the drag region.
func TestMacWindowLeavesDoubleClickToThePage(t *testing.T) {
	m := macWindow()
	if m.InvisibleTitleBarHeight != 0 {
		t.Fatalf("invisible title bar height %d starts a native drag and a double-click does not zoom", m.InvisibleTitleBarHeight)
	}
	if m.TitleBar != application.MacTitleBarHiddenInset {
		t.Fatalf("title bar %+v, want hidden inset", m.TitleBar)
	}
}
