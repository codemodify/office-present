package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/ui/commands"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// pressIn clicks the button of the window's dialog whose words are label.
func pressIn(t *testing.T, w *deckWindow, label string) {
	t.Helper()
	overlay := w.window.Overlay()
	if overlay == nil {
		t.Fatalf("no dialog to press %q in", label)
	}
	var found *widgets.Button
	widget.Walk(overlay, func(c widget.Component) {
		if b, ok := c.(*widgets.Button); ok && b.Text == label {
			found = b
		}
	})
	if found == nil {
		t.Fatalf("no %q button", label)
	}
	w.window.ClickComponent(found)
}

// TestCloseAsks: closing a changed new deck asks; Yes asks for a name,
// saves and closes (a canceled Save As keeps the window), No closes
// without saving, Cancel keeps the window.
func TestCloseAsks(t *testing.T) {
	changed := func(t *testing.T) (*deckWindow, func() int) {
		application, app, s := start(t)
		w := app.order[0]
		w.window.RequestFocus(w.view)
		w.mirror.Editor.Select(0)
		w.window.Type("changed")
		wait(t, application, "the change", func() bool { return w.mirror.Session.Dirty })
		w.requestClose()
		wait(t, application, "the question", func() bool { return w.window.Overlay() != nil })
		open := func() int {
			for range 10 {
				application.PumpOnce()
				time.Sleep(2 * time.Millisecond)
			}
			st, _ := s.State(context.Background())
			return len(st.Sessions)
		}
		return w, open
	}
	t.Run("no", func(t *testing.T) {
		w, open := changed(t)
		pressIn(t, w, "No")
		for i := 0; i < 200 && open() != 0; i++ {
		}
		if open() != 0 {
			t.Fatal("No did not close the deck")
		}
	})
	t.Run("cancel", func(t *testing.T) {
		w, open := changed(t)
		pressIn(t, w, "Cancel")
		if open() != 1 || w.window.Overlay() != nil {
			t.Fatal("Cancel did not keep the window")
		}
	})
	t.Run("yes", func(t *testing.T) {
		w, open := changed(t)
		path := filepath.Join(t.TempDir(), "kept.xdeck")
		w.pick = func(_ widgets.FileDialogOptions, picked func(string)) { picked(path) }
		pressIn(t, w, "Yes")
		for i := 0; i < 200 && open() != 0; i++ {
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal("not saved:", err)
		}
		if open() != 0 {
			t.Fatal("saved but not closed")
		}
	})
	t.Run("yes-canceled", func(t *testing.T) {
		w, open := changed(t)
		w.pick = func(widgets.FileDialogOptions, func(string)) {} // canceled
		pressIn(t, w, "Yes")
		if open() != 1 {
			t.Fatal("closed though Save As was canceled")
		}
	})
}

// TestTabs: presentations open as tabs of one window (the owner,
// 2026-11-13): File > New adds a tab and shows it, Ctrl+Tab and
// Ctrl+Shift+Tab step through them, a change marks its tab, Switch
// Windows lists them, the tab's close asks for a changed one and Cancel
// keeps it, the window's close closes every tab (asking for the changed
// one), the last quits.
func TestTabs(t *testing.T) {
	application, app, s := start(t)
	first := app.order[0]
	app.newDeck("")
	wait(t, application, "the second tab", func() bool { return len(app.order) == 2 && app.order[1].mirror.Ready() })
	second := app.order[1]
	if app.tabs.Len() != 2 || app.current != second || first.window != second.window {
		t.Fatalf("%d tabs, the second shown %v, one window %v", app.tabs.Len(), app.current == second, first.window == second.window)
	}
	app.win.RequestFocus(second.view)
	app.win.Press(platform.KeyTab, platform.ModCtrl)
	wait(t, application, "Ctrl+Tab", func() bool { return app.current == first })
	app.win.Press(platform.KeyTab, platform.ModCtrl|platform.ModShift)
	wait(t, application, "Ctrl+Shift+Tab", func() bool { return app.current == second })
	second.mirror.Do(deckapi.EditInput{Command: deckapi.CommandNewSlide})
	wait(t, application, "the dot", func() bool { return strings.HasPrefix(app.tabs.Tab(1).Title, "• ") })
	shot(t, application, app.win, "gui-tabs")
	if err := second.ui.Registry.Run("view.switchwindows", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the presentations' menu", func() bool { return app.switching != nil && !app.switching.Dead() })
	if n := len(app.switching.AccessibleItems()); n != 2 {
		t.Fatalf("the menu lists %d presentations", n)
	}
	shot(t, application, app.win, "gui-switch-windows")
	app.win.Press(platform.KeyEscape)
	wait(t, application, "the menu gone", func() bool { return app.switching.Dead() })
	app.tabs.CloseTab(1)
	wait(t, application, "the question", func() bool { return app.win.Overlay() != nil })
	pressIn(t, second, "Cancel")
	if app.tabs.Len() != 2 || app.closingAll {
		t.Fatal("Cancel did not keep the tab")
	}
	quit := false
	app.quit = func() { quit = true }
	if app.win.OnCloseRequest()() {
		t.Fatal("the window closed without asking")
	}
	wait(t, application, "the first tab closed, the changed one asked about", func() bool {
		return app.tabs.Len() == 1 && app.current == second && app.win.Overlay() != nil
	})
	pressIn(t, second, "No")
	wait(t, application, "every tab closed", func() bool {
		st, _ := s.State(context.Background())
		return quit && len(st.Sessions) == 0
	})
}
