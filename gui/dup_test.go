package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-shared/ui/commands"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// TestDuplicateThenEdit: a slide duplicated, the thumbnails clicked
// between it and its original, then the duplicate's shapes clicked and
// typed into: no error, the daemon's deck the window's, every id once;
// saved and opened again, the duplicate keeps its text (the owner,
// 2026-11-15: a click on the duplicate toasted "the slide's text must be
// one slide of the same id": a thumbnail's click sent the slide it showed
// as the slide it left).
func TestDuplicateThenEdit(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	var toasts []string
	w.toasted = func(text string) { toasts = append(toasts, text) }
	w.window.RequestFocus(w.view)
	e := w.mirror.Editor
	id := w.mirror.Session.ID
	e.Select(0)
	w.window.Type("First")
	w.window.Press(platform.KeyEscape)
	wait(t, application, "typed", func() bool { return !w.mirror.Syncing() && strings.Contains(deckText(t, s, id), "First") })
	if err := w.ui.Registry.Run("home.duplicate", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the duplicate", func() bool { return e.Count() == 2 && e.Index() == 1 && !w.mirror.Syncing() })
	click := func(r paint2d.Rect) {
		t.Helper()
		drag(application, w.window, w.view, paint2d.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2), 0, 0)
		wait(t, application, "settled", func() bool { return !w.mirror.Syncing() })
	}
	click(w.view.ThumbRect(0))
	click(w.view.ThumbRect(1))
	click(w.view.ShapeRect(1)) // the duplicate's body
	w.window.Type("Body")
	click(w.view.ThumbRect(0))
	click(w.view.ThumbRect(1))
	click(w.view.ShapeRect(0)) // its title
	w.window.Type(" copy")
	wait(t, application, "the daemon has the typing", func() bool {
		text := deckText(t, s, id)
		return !w.mirror.Syncing() && strings.Contains(text, "# First copy") && strings.Contains(text, "Body")
	})
	for i := 0; i < 10; i++ {
		application.PumpOnce()
	}
	if len(toasts) > 0 {
		t.Fatalf("toasts: %q", toasts)
	}
	text := deckText(t, s, id)
	if text != string(e.Doc.Deck.Canonical()) {
		t.Fatalf("the daemon and the window differ:\n%s\n---\n%s", text, e.Doc.Deck.Canonical())
	}
	// saved, opened again: two slides, ids of their own, the copy's text
	path := filepath.Join(t.TempDir(), "dup.xdeck")
	if _, err := s.SaveAs(context.Background(), deckapi.SaveAsInput{Session: id, Path: path}); err != nil {
		t.Fatal(err)
	}
	again, err := s.Open(context.Background(), deckapi.OpenInput{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(context.Background(), deckapi.SessionRef{Session: again.ID})
	if err != nil {
		t.Fatal(err)
	}
	d, err := formats.FromBundle(snap.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	slides := d.Deck.Slides
	if len(slides) != 2 || slides[0].ID() == "" || slides[0].ID() == slides[1].ID() ||
		slides[0].Title() != "First" || slides[1].Title() != "First copy" || !strings.Contains(string(d.Deck.Canonical())[strings.Index(string(d.Deck.Canonical()), "{#"+slides[1].ID()):], "Body") {
		t.Fatalf("reopened:\n%s", d.Deck.Canonical())
	}
}

// TestSlideWheel: a wheel event over the slide, as the window gets one,
// shows the next slide, the wheel up the previous (the owner, 2026-11-15).
func TestSlideWheel(t *testing.T) {
	application, app, _ := start(t)
	w := app.order[0]
	e := w.mirror.Editor
	if err := w.ui.Registry.Run("home.newslide", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "two slides", func() bool { return e.Count() == 2 && !w.mirror.Syncing() })
	e.Go(0)
	application.PumpOnce()
	r := w.view.ShapeRect(0)
	p := widget.ToWindow(w.view, paint2d.XYWH((r.Min.X+r.Max.X)/2, r.Max.Y+20, 0, 0)).Min
	w.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: p})
	w.window.Inject(platform.Event{Kind: platform.EventScroll, Pos: p, Scroll: paint2d.Pt(0, 1)})
	wait(t, application, "the next slide", func() bool { return e.Index() == 1 })
	w.window.Inject(platform.Event{Kind: platform.EventScroll, Pos: p, Scroll: paint2d.Pt(0, -1)})
	wait(t, application, "the previous slide", func() bool { return e.Index() == 0 })
}
