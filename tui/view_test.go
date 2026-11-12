package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/service"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/ui/commands"
	ui "goframework.io/terminal-ui"
	"goframework.io/terminal-ui/uitest"
	"goframework.io/terminal/input"
)

// start runs the terminal UI in a terminal in memory against the
// daemon's service in this process.
func start(t *testing.T, columns int, options []uitest.Option, presenter bool, files ...string) (*uitest.Driver, *tuiApp, *service.Service) {
	t.Helper()
	d := uitest.NewDriver(t, append([]uitest.Option{uitest.Size(columns, 32)}, options...)...)
	app := newTUIApp(d.App, files)
	app.presenterOnly = presenter
	s := service.New(service.Options{Home: t.TempDir(), Publish: func(state deckapi.State) {
		d.App.Do(func() { app.showState(state) })
	}})
	t.Cleanup(s.Shutdown)
	app.api = s
	d.Start(app.build())
	d.App.Do(app.connected)
	s.Connected(+1)
	if !presenter {
		wait(t, d, "the first deck", func() bool { return app.current != nil && app.current.view != nil })
	}
	t.Cleanup(func() {
		for _, deck := range app.decks {
			deck.mirror.Close()
		}
	})
	return d, app, s
}

func wait(t *testing.T, d *uitest.Driver, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come true:\n%s", what, d.Screen())
		}
		d.Settle()
		time.Sleep(5 * time.Millisecond)
	}
	d.Settle()
}

// shot writes the screen as text into OFFICE_PRESENT_SHOTS, when set.
func shot(t *testing.T, d *uitest.Driver, name string) string {
	t.Helper()
	d.Settle()
	screen := d.Screen()
	if dir := os.Getenv("OFFICE_PRESENT_SHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(screen), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return screen
}

func deckText(t *testing.T, s *service.Service, id string) string {
	t.Helper()
	snap, err := s.Snapshot(context.Background(), deckapi.SessionRef{Session: id})
	if err != nil {
		t.Fatal(err)
	}
	d, err := formats.FromBundle(snap.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	return string(d.Deck.Canonical())
}

// TestTypeSlidesUndo: a blank deck at launch; the title typed, a new
// slide (Ctrl+M) with its body typed and bulleted reach the daemon;
// Ctrl+Z undoes; Alt+A is Advanced, remembered in the daemon's settings.
func TestTypeSlidesUndo(t *testing.T) {
	d, app, s := start(t, 120, nil, false)
	screen := shot(t, d, "tui-blank-basic")
	if !strings.Contains(d.Lines()[0], "File") || !strings.Contains(screen, "Presentation 1") {
		t.Fatalf("the screen:\n%s", screen)
	}
	d.Press("tab") // the title placeholder
	d.Type("Quarterly review")
	d.Press("escape")
	d.Press("ctrl+m")
	e := app.current.mirror.Editor
	wait(t, d, "the new slide", func() bool { return e.Count() == 2 && e.Index() == 1 })
	d.Press("tab")
	d.Type("Where the money went")
	d.Press("tab") // the body
	d.Type("Rent flat")
	d.Press("enter")
	d.Type("Salaries up")
	d.Press("ctrl+shift+l")
	id := app.current.mirror.Session.ID
	wait(t, d, "the daemon has the text", func() bool {
		text := deckText(t, s, id)
		return strings.Contains(text, "# Quarterly review") && strings.Contains(text, "## Where the money went") &&
			strings.Contains(text, "- Salaries up") && !app.current.mirror.Syncing()
	})
	shot(t, d, "tui-typed")
	d.Press("ctrl+z")
	wait(t, d, "undo", func() bool { return !strings.Contains(deckText(t, s, id), "- Salaries") && !app.current.mirror.Syncing() })
	d.Press("alt+a")
	wait(t, d, "advanced", func() bool {
		st, _ := s.State(context.Background())
		return st.Settings.Advanced && app.ui.Ribbon.Layer() == commands.Advanced
	})
	shot(t, d, "tui-advanced")
}

// TestShowAsTextAndPresenter: F5 shows the slides' text where the
// terminal shows no pictures; a second terminal with --presenter shows
// the notes and steps the show for both.
func TestShowAsTextAndPresenter(t *testing.T) {
	d, app, s := start(t, 100, []uitest.Option{uitest.WithGraphics(input.GraphicsOff, 0, 0)}, false)
	_ = app.ui.Registry.Run("theme.plain", commands.ViaButton)
	wait(t, d, "the theme", func() bool { return templates.Of(app.current.mirror.Editor.Doc.Styles) == "plain" })
	id := app.current.mirror.Session.ID
	// the presenter's terminal, on the same service
	p := uitest.NewDriver(t, uitest.Size(80, 24))
	presenter := newTUIApp(p.App, nil)
	presenter.presenterOnly = true
	presenter.api = s
	p.Start(presenter.build())
	st, _ := s.State(context.Background())
	p.App.Do(func() { presenter.showState(st) })
	wait(t, p, "waiting", func() bool { return strings.Contains(p.Screen(), "Waiting for a slide show") })
	// a deck with notes, shown from the beginning
	d.App.Do(func() { app.newDeck("harbour") })
	wait(t, d, "the theme's deck", func() bool {
		return app.current != nil && app.current.mirror.Session.ID != id && app.current.view != nil && app.current.mirror.Ready()
	})
	d.Press("f5")
	wait(t, d, "the show", func() bool { return app.show != nil && app.show.show.Number == 1 })
	screen := shot(t, d, "tui-show-text")
	if !strings.Contains(screen, "Presentation title") || !strings.Contains(screen, "Slide 1/4") {
		t.Fatalf("the show:\n%s", screen)
	}
	st, _ = s.State(context.Background())
	p.App.Do(func() { presenter.showState(st) })
	wait(t, p, "the presenter's notes", func() bool { return strings.Contains(p.Screen(), "who you are") })
	shot(t, p, "tui-presenter")
	p.Press("space")
	wait(t, d, "slide 2 in the show", func() bool {
		st, _ := s.State(context.Background())
		d.App.Do(func() { app.showState(st) })
		return app.show != nil && app.show.show.Number == 2
	})
	if !strings.Contains(shot(t, d, "tui-show-2"), "Agenda") {
		t.Fatalf("slide 2:\n%s", d.Screen())
	}
	d.Press("escape")
	wait(t, d, "the show ended", func() bool { st, _ := s.State(context.Background()); return app.show == nil && len(st.Shows) == 0 })
}

// TestShowAsPicture: where the terminal shows pictures (kitty's
// protocol), the show draws the slide as one.
func TestShowAsPicture(t *testing.T) {
	d, app, _ := start(t, 100, []uitest.Option{uitest.WithGraphics(input.GraphicsKitty, 10, 20)}, false)
	d.Press("f5")
	wait(t, d, "the show", func() bool { return app.show != nil && app.show.picture != nil })
	if size := app.show.picture.Size(); size.Width < 40 || size.Height < 10 {
		t.Fatalf("the picture's cells: %+v", size)
	}
	var _ ui.Size
	d.Press("b")
	wait(t, d, "black", func() bool { return app.show != nil && app.show.show.Screen == "black" })
	d.Press("escape")
}

// TestForeignFile: a .pptx opens; Ctrl+S keeps .pptx (Q1).
func TestForeignFile(t *testing.T) {
	dir := t.TempDir()
	deck, err := templates.New("meadow")
	if err != nil {
		t.Fatal(err)
	}
	pptx := filepath.Join(dir, "talk.pptx")
	if err := formats.WriteFile(deck, formats.PPTX, pptx); err != nil {
		t.Fatal(err)
	}
	d, app, _ := start(t, 110, nil, false, pptx)
	wait(t, d, "the pptx", func() bool { return app.current.mirror.Session.Format == "pptx" })
	shot(t, d, "tui-pptx")
	d.Press("tab")
	d.Type(" edited")
	d.Press("ctrl+s")
	wait(t, d, "saved as pptx", func() bool {
		data, err := os.ReadFile(pptx)
		if err != nil {
			return false
		}
		opened, err := formats.Read(pptx, data)
		return err == nil && strings.HasSuffix(opened.Deck.Deck.Slides[0].Title(), " edited") && !app.current.mirror.Session.Dirty
	})
}
