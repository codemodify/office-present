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
// Ctrl+Z undoes; Ctrl+Alt+A is Advanced, remembered in the daemon's settings.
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
	wait(t, d, "undo", func() bool {
		return !strings.Contains(deckText(t, s, id), "- Salaries") && !app.current.mirror.Syncing()
	})
	d.Press("ctrl+alt+a")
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
		opened, err := formats.Read(pptx, data, nil)
		return err == nil && strings.HasSuffix(opened.Deck.Deck.Slides[0].Title(), " edited") && !app.current.mirror.Session.Dirty
	})
}

// fixtures copies formats' testdata files into a folder of the test's.
func fixtures(t *testing.T, names ...string) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("..", "internal", "formats", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

// TestReadOnlyFormats: a .ppt and a .key open imported: the status line
// says so, the bar says the file opens read only, Ctrl+S asks for a name.
func TestReadOnlyFormats(t *testing.T) {
	paths := fixtures(t, "plain.ppt", "review.key")
	d, app, _ := start(t, 120, nil, false, paths...)
	for _, imported := range []string{"ppt", "key"} {
		wait(t, d, "the ."+imported, func() bool {
			for _, deck := range app.decks {
				if deck.mirror.Session.Imported == imported && deck.mirror.Ready() {
					app.showDeck(deck.mirror.Session)
					return app.current == deck
				}
			}
			return false
		})
		screen := shot(t, d, "tui-open-"+imported)
		if !strings.Contains(screen, "(imported from ."+imported+")") || !strings.Contains(screen, "This ."+imported+" file opens read only") {
			t.Fatalf("the .%s:\n%s", imported, screen)
		}
	}
	d.Press("ctrl+s")
	wait(t, d, "Save As", func() bool { return strings.Contains(d.Screen(), "Save As") })
	d.Press("escape")
}

// TestPassword: an encrypted .odp asks for its password, shown masked; a
// wrong one keeps the dialog up saying so; the right one opens it (no
// path; the bar says the password isn't kept). An encrypted .ppt's
// dialog canceled by Escape opens nothing.
func TestPassword(t *testing.T) {
	paths := fixtures(t, "enc-plain.odp", "enc-hand.ppt")
	d, app, s := start(t, 120, nil, false)
	app.openPath(paths[0])
	wait(t, d, "the password dialog", func() bool { return app.asking != nil && strings.Contains(d.Screen(), "is protected by a password") })
	p := app.asking
	d.Type("wrong")
	screen := shot(t, d, "tui-password")
	if strings.Contains(screen, "wrong") || !strings.Contains(screen, "•••••") {
		t.Fatalf("not masked:\n%s", screen)
	}
	d.Press("enter")
	wait(t, d, "a wrong password said", func() bool { return strings.Contains(d.Screen(), "doesn't open it") && !p.busy })
	if p.done || p.field.Len() != 0 {
		t.Fatal("after a wrong password: closed, or what was typed kept")
	}
	d.Type("secret")
	d.Press("enter")
	wait(t, d, "the deck", func() bool {
		return app.current != nil && app.current.mirror.Session.Format == formats.ODP && app.current.mirror.Ready()
	})
	session := app.current.mirror.Session
	if !p.done || session.Path != "" || session.Compat[0] != formats.Protected {
		t.Fatalf("%v %+v", p.done, session)
	}
	if !strings.Contains(deckText(t, s, session.ID), "A plain deck") {
		t.Fatal("not decrypted")
	}
	shot(t, d, "tui-password-opened")
	app.openPath(paths[1])
	wait(t, d, "the second dialog", func() bool { return app.asking != p && strings.Contains(d.Screen(), "enc-hand.ppt") })
	d.Type("se")
	d.Press("escape")
	wait(t, d, "the dialog gone", func() bool { return app.asking.done && !strings.Contains(d.Screen(), "is protected by a password") })
	if !app.asking.canceled {
		t.Fatal("not canceled")
	}
	if st, _ := s.State(context.Background()); len(st.Sessions) != 2 {
		t.Fatalf("%d sessions after Cancel", len(st.Sessions))
	}
}

// TestCopyPasteShapes: a shape selected, Ctrl+C then Ctrl+V pastes a copy
// (the daemon's deck alike); Ctrl+X cuts it.
func TestCopyPasteShapes(t *testing.T) {
	d, app, s := start(t, 120, nil, false)
	if err := app.ui.Registry.Run("shape.ellipse", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	e := app.current.mirror.Editor
	id := app.current.mirror.Session.ID
	wait(t, d, "the ellipse", func() bool { return len(e.Slide().Shapes) == 3 && len(e.Selected()) == 1 })
	d.Press("ctrl+c")
	d.Press("ctrl+v")
	wait(t, d, "the pasted ellipse", func() bool {
		return !app.current.mirror.Syncing() && strings.Count(deckText(t, s, id), "shape=ellipse") == 2
	})
	shot(t, d, "tui-pasted-shapes")
	d.Press("ctrl+x")
	wait(t, d, "the ellipse cut", func() bool {
		return !app.current.mirror.Syncing() && strings.Count(deckText(t, s, id), "shape=ellipse") == 1
	})
}

// TestTable: Insert > Table, typing and Tab through the cells reach the
// daemon; the cells show in the frame.
func TestTable(t *testing.T) {
	d, app, s := start(t, 120, nil, false)
	if err := app.ui.Registry.Run("table.2x2", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	e := app.current.mirror.Editor
	wait(t, d, "the table", func() bool { return e.Editing() && strings.Contains(e.Text.Caret().C, "/cell:0:0") })
	d.Type("Item")
	d.Press("tab")
	d.Type("Cost")
	d.Press("tab")
	d.Type("Rent")
	id := app.current.mirror.Session.ID
	wait(t, d, "the daemon's table", func() bool {
		return !app.current.mirror.Syncing() && strings.Contains(deckText(t, s, id), "| Item | Cost |") && strings.Contains(deckText(t, s, id), "| Rent | |")
	})
	if screen := shot(t, d, "tui-table"); !strings.Contains(screen, "Cost") {
		t.Fatalf("the cells are not shown:\n%s", screen)
	}
}

// TestChart: Insert > Chart > Bar adds a native chart (9.8), selected;
// Edit Data shows its grid of inputs; a series added, a value, the title
// and the type changed reach the daemon's deck.dj.
func TestChart(t *testing.T) {
	d, app, s := start(t, 160, nil, false)
	reg := app.ui.Registry
	if c := reg.Get("chart.editdata"); c == nil || c.IsEnabled() {
		t.Fatal("Edit Data offered with no chart selected, or not at all")
	}
	if err := reg.Run("chart.bar", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, d, "the chart", func() bool { _, ok := app.selectedChart(); return ok && !app.m().Syncing() })
	if !reg.Get("chart.editdata").IsEnabled() {
		t.Fatal("Edit Data not offered with a chart selected")
	}
	p := app.editChart()
	if p == nil || len(p.cells) != 4 || len(p.cells[0]) != 3 {
		t.Fatal("no Edit Data dialog, or not its grid")
	}
	shot(t, d, "tui-chart-data")
	p.take()
	p.addSeries()
	p.fill()
	p.cells[1][3].SetText("7")
	p.title.SetText("Sales")
	p.kind.SetSelected(2) // line
	p.data.Type = "line"
	p.ok(app)
	id := app.m().Session.ID
	wait(t, d, "the daemon's chart", func() bool {
		got, ok := app.selectedChart()
		text := deckText(t, s, id)
		return ok && got.Type == "line" && got.Title == "Sales" && strings.Contains(text, "type=line title=Sales}\n::: chart\n") &&
			strings.Contains(text, "| Category 1 | 4.3 | 2.4 | 7 |")
	})
}

// TestSorter: View > Slide Sorter shows the slides as cards; Right shows
// the next, Ctrl+Right moves it, Ctrl+D duplicates, Delete deletes, all in
// the daemon's deck; Enter opens the slide in the Normal view.
func TestSorter(t *testing.T) {
	d, app, s := start(t, 120, nil, false)
	id := app.current.mirror.Session.ID
	d.App.Do(func() { app.newDeck("harbour") })
	wait(t, d, "the theme's deck", func() bool {
		return app.current != nil && app.current.mirror.Session.ID != id && app.current.view != nil && app.current.mirror.Ready()
	})
	if err := app.ui.Registry.Run("view.sorter", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	screen := shot(t, d, "tui-sorter")
	if app.current.sorter == nil || !strings.Contains(screen, "Agenda") || !strings.Contains(screen, "Questions") {
		t.Fatalf("the sorter:\n%s", screen)
	}
	e := app.current.mirror.Editor
	id = app.current.mirror.Session.ID
	d.Press("right")
	if e.Index() != 1 {
		t.Fatalf("Right: slide %d", e.Index()+1)
	}
	d.Press("ctrl+right")
	d.Press("ctrl+d")
	d.Press("delete")
	d.Press("ctrl+c")
	d.Press("ctrl+v")
	wait(t, d, "the slide pasted", func() bool { return e.Count() == 5 })
	d.Press("ctrl+x")
	wait(t, d, "the daemon's deck", func() bool {
		text := deckText(t, s, id)
		return !app.current.mirror.Syncing() && strings.Index(text, "## Before and after") < strings.Index(text, "## Agenda") &&
			strings.Count(text, ":::: slide") == 4
	})
	d.Press("enter")
	if app.current.sorter != nil {
		t.Fatal("Enter did not open the Normal view")
	}
}

// TestSwitcher: the presentation switcher (the GUI's tabs): Ctrl+F6 and
// Ctrl+Shift+F6 show the next and the previous deck, View > Switch
// Windows lists them, a changed one with its dot, Enter shows the one
// chosen.
func TestSwitcher(t *testing.T) {
	d, app, _ := start(t, 120, nil, false)
	wait(t, d, "the first deck", func() bool { return app.current != nil && app.current.view != nil })
	first := app.current
	d.App.Do(func() { app.newDeck("") })
	wait(t, d, "the second deck", func() bool { return len(app.decks) == 2 && app.current != first && app.current.view != nil })
	second := app.current
	d.App.Do(func() { second.mirror.Do(deckapi.EditInput{Command: deckapi.CommandNewSlide}) })
	wait(t, d, "the change", func() bool { return len(app.state.Sessions) == 2 && app.state.Sessions[1].Dirty })
	d.Press("ctrl+f6")
	wait(t, d, "Ctrl+F6", func() bool { return app.current == first })
	d.Press("ctrl+shift+f6")
	wait(t, d, "Ctrl+Shift+F6", func() bool { return app.current == second })
	d.App.Do(func() { _ = app.ui.Registry.Run("view.switchwindows", commands.ViaButton) })
	wait(t, d, "the switcher", func() bool { return strings.Contains(d.Screen(), "Switch Windows") })
	if screen := shot(t, d, "tui-switch-windows"); !strings.Contains(screen, "• Presentation 2") || !strings.Contains(screen, "Presentation 1") {
		t.Fatalf("the switcher:\n%s", screen)
	}
	d.Press("up")
	d.Press("enter")
	wait(t, d, "the first shown", func() bool { return app.current == first && !strings.Contains(d.Screen(), "Switch Windows") })
}

// TestDuplicateThenEdit: a slide duplicated (Ctrl+D), Page Up and Page
// Down between it and its original, then the duplicate typed into: no
// error, the daemon's deck the terminal's (the owner, 2026-11-15: going to
// a slide sent the slide shown as the slide left, "one slide of the same
// id").
func TestDuplicateThenEdit(t *testing.T) {
	d, app, s := start(t, 120, nil, false)
	d.Press("tab")
	d.Type("First")
	d.Press("escape")
	d.Press("escape")
	e := app.current.mirror.Editor
	id := app.current.mirror.Session.ID
	wait(t, d, "typed", func() bool { return strings.Contains(deckText(t, s, id), "First") && !app.current.mirror.Syncing() })
	d.Press("ctrl+d")
	wait(t, d, "the duplicate", func() bool { return e.Count() == 2 && e.Index() == 1 && !app.current.mirror.Syncing() })
	d.Press("pageup")
	wait(t, d, "the original", func() bool { return e.Index() == 0 && !app.current.mirror.Syncing() })
	d.Press("pagedown")
	wait(t, d, "the duplicate again", func() bool { return e.Index() == 1 && !app.current.mirror.Syncing() })
	d.Press("tab")
	d.Type("Second")
	wait(t, d, "the daemon has it", func() bool {
		return strings.Contains(deckText(t, s, id), "Second") && !app.current.mirror.Syncing()
	})
	if screen := d.Screen(); strings.Contains(screen, "same id") || strings.Contains(screen, "github.com") {
		t.Fatalf("an error:\n%s", screen)
	}
	if text := deckText(t, s, id); text != string(e.Doc.Deck.Canonical()) {
		t.Fatalf("the daemon and the terminal differ:\n%s\n---\n%s", text, e.Doc.Deck.Canonical())
	}
}

// TestPresenterInTheShow: Slide Show › Set Up Slide Show and Presenter
// View (the GUI's): the toggle is the daemon's setting, a show starts in
// the presenter view with it, V and Alt+F5 switch to the slide and back.
func TestPresenterInTheShow(t *testing.T) {
	d, app, s := start(t, 100, []uitest.Option{uitest.WithGraphics(input.GraphicsOff, 0, 0)}, false)
	wait(t, d, "the first deck", func() bool { return app.current != nil && app.current.mirror.Ready() })
	id := app.current.mirror.Session.ID
	d.App.Do(func() { app.newDeck("harbour") })
	wait(t, d, "the theme's deck", func() bool {
		return app.current != nil && app.current.mirror.Session.ID != id && app.current.view != nil && app.current.mirror.Ready()
	})
	if app.ui.Ribbon.Location("slideshow.setup") == "" || app.ui.Ribbon.Location("slideshow.presenter") == "" {
		t.Fatal("no Set Up Slide Show or Presenter View in the ribbon (the GUI's)")
	}
	_ = app.ui.Registry.Run("slideshow.setup", commands.ViaButton)
	d.Settle()
	if screen := shot(t, d, "tui-setup"); !strings.Contains(screen, "Set Up Slide Show") || !strings.Contains(screen, "Presenter view") {
		t.Fatalf("Set Up Slide Show:\n%s", screen)
	}
	d.Press("escape")
	d.Settle()
	if strings.Contains(d.Screen(), "Set Up Slide Show") {
		t.Fatalf("Set Up Slide Show still open:\n%s", d.Screen())
	}
	_ = app.ui.Registry.Run("slideshow.presenter", commands.ViaButton)
	wait(t, d, "Presenter View on", func() bool {
		st, _ := s.State(context.Background())
		return st.Settings.Presenter && app.state.Settings.Presenter
	})
	d.Press("f5")
	wait(t, d, "the show in the presenter view", func() bool {
		return app.show != nil && app.show.presenter && strings.Contains(d.Screen(), "who you are")
	})
	shot(t, d, "tui-show-presenter")
	d.Press("v")
	wait(t, d, "V: the slide", func() bool { return !app.show.presenter && strings.Contains(d.Screen(), "Presentation title") })
	d.Press("alt+f5")
	wait(t, d, "Alt+F5: the presenter view again", func() bool { return app.show.presenter })
	d.Press("escape")
	wait(t, d, "the show ended", func() bool { st, _ := s.State(context.Background()); return app.show == nil && len(st.Shows) == 0 })
	_ = app.ui.Registry.Run("slideshow.presenter", commands.ViaButton)
	wait(t, d, "Presenter View off", func() bool { return !app.state.Settings.Presenter })
}
