package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	widgets "goframework.io/desktop-ui-widgets"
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
