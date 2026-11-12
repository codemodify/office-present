package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/service"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/ui/commands"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

func TestMain(m *testing.M) {
	os.Setenv(style.SystemFontsEnv, "0")
	os.Setenv(style.AnimationsEnv, "0")
	os.Exit(m.Run())
}

// start runs the desktop UI offscreen against the daemon's service in
// this process, as a renderer connected to it.
func start(t *testing.T, files ...string) (*ui.Application, *guiApp, *service.Service) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	application := ui.New(ui.Options{Headless: true, Scale: 1, DisableLookWatch: true, Theme: style.ThemeOverride{Pack: "fluent"}})
	first, err := application.NewWindow(windowOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	app := newGUIApp(application, first, files, true)
	app.quit = func() {}
	s := service.New(service.Options{Home: t.TempDir(), Publish: func(state deckapi.State) {
		application.Post(func() { app.show(state) })
	}})
	t.Cleanup(s.Shutdown)
	app.api = s
	app.connected()
	s.Connected(+1)
	wait(t, application, "the first deck", func() bool { return len(app.order) == 1 && app.order[0].mirror.Ready() })
	t.Cleanup(func() {
		for _, w := range app.order {
			w.closeShow()
			w.mirror.Close()
			w.window.Close()
		}
	})
	return application, app, s
}

func wait(t *testing.T, application *ui.Application, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come true", what)
		}
		application.PumpOnce()
		time.Sleep(5 * time.Millisecond)
	}
	for i := 0; i < 3; i++ {
		application.PumpOnce()
	}
}

// shot writes a window as PNG into OFFICE_PRESENT_SHOTS, when set.
func shot(t *testing.T, application *ui.Application, window *ui.Window, name string) {
	t.Helper()
	dir := os.Getenv("OFFICE_PRESENT_SHOTS")
	if dir == "" {
		return
	}
	for i := 0; i < 5; i++ {
		application.PumpOnce()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := window.WritePNG(filepath.Join(dir, name+".png")); err != nil {
		t.Fatal(err)
	}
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

// drag drags the left button from a point of a widget by dx, dy.
func drag(application *ui.Application, w *ui.Window, c widget.Component, at paint2d.Point, dx, dy float32) {
	p := widget.ToWindow(c, paint2d.XYWH(at.X, at.Y, 0, 0)).Min
	w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: p})
	w.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: p, Button: platform.ButtonLeft})
	for i := float32(1); i <= 4; i++ {
		w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: paint2d.Pt(p.X+dx*i/4, p.Y+dy*i/4)})
		application.PumpOnce()
	}
	w.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: paint2d.Pt(p.X+dx, p.Y+dy), Button: platform.ButtonLeft})
	application.PumpOnce()
}

// TestLaunchTypeUndo: a blank deck at launch (Q6); a title typed into
// the selected placeholder, Ctrl+B, a new slide (Ctrl+M) with its body
// typed into reach the daemon; Ctrl+Z undoes from its history; the layer
// is remembered (Q2).
func TestLaunchTypeUndo(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	if !strings.HasPrefix(w.mirror.Session.Title, "Presentation ") {
		t.Fatalf("launched into %q", w.mirror.Session.Title)
	}
	shot(t, application, w.window, "gui-blank-basic")
	w.window.RequestFocus(w.view)
	e := w.mirror.Editor
	e.Select(0) // the title placeholder: typing goes into it
	w.window.Type("Quarterly review")
	w.window.Press(platform.KeyM, platform.ModCtrl)
	wait(t, application, "the new slide", func() bool { return e.Count() == 2 && e.Index() == 1 })
	w.window.Press(platform.KeyTab) // the title
	w.window.Type("Where the money went")
	w.window.Press(platform.KeyEscape)
	w.window.Press(platform.KeyTab) // the body
	w.window.Type("Rent flat")
	w.window.Press(platform.KeyReturn)
	w.window.Type("Salaries up")
	id := w.mirror.Session.ID
	wait(t, application, "the daemon has the text", func() bool {
		text := deckText(t, s, id)
		return strings.Contains(text, "# Quarterly review") && strings.Contains(text, "## Where the money went") &&
			strings.Contains(text, "Rent flat\n\nSalaries up")
	})
	if !w.mirror.Session.Dirty || w.mirror.Syncing() {
		t.Fatal("not dirty after typing")
	}
	shot(t, application, w.window, "gui-typed")
	w.window.Press(platform.KeyZ, platform.ModCtrl)
	wait(t, application, "undo", func() bool {
		return !strings.Contains(deckText(t, s, id), "Salaries up") && !w.mirror.Syncing()
	})
	if strings.Contains(string(w.mirror.Editor.Doc.Deck.Canonical()), "Salaries up") {
		t.Fatal("the window still shows the undone text")
	}
	// Advanced: Ctrl+Alt+A, remembered in the daemon's settings (Q2, Q3)
	w.window.Press(platform.KeyA, platform.ModCtrl|platform.ModAlt)
	wait(t, application, "advanced", func() bool {
		state, _ := s.State(context.Background())
		return state.Settings.Advanced && w.ui.Ribbon.Layer() == commands.Advanced
	})
	shot(t, application, w.window, "gui-advanced")
	w.shell.ShowBackstage(false)
	application.PumpOnce()
	shot(t, application, w.window, "gui-backstage")
	w.shell.HideBackstage()
}

// TestDragSendsGeometry: a text box dragged on the canvas reaches the
// daemon as its new place, and both stay alike.
func TestDragSendsGeometry(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	_ = w.ui.Registry.Run("insert.textbox", commands.ViaButton)
	w.window.RequestFocus(w.view)
	w.window.Type("Drag me")
	w.window.Press(platform.KeyEscape)
	e := w.mirror.Editor
	wait(t, application, "the box", func() bool { return len(e.Selected()) == 1 && !w.mirror.Syncing() })
	i := e.Selected()[0]
	before := e.Result.Shapes[i].Rect
	r := w.view.ShapeRect(i)
	from := paint2d.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
	drag(application, w.window, w.view, from, 80, 40)
	id := w.mirror.Session.ID
	wait(t, application, "the daemon has the new place", func() bool {
		after := e.Result.Shapes[i].Rect
		snap, _ := s.Snapshot(context.Background(), deckapi.SessionRef{Session: id})
		return after.X > before.X+20 && strings.Contains(deckText(t, s, id), "Drag me") && snap.Session.Rev == w.mirror.Rev() && !w.mirror.Syncing()
	})
	snap, _ := s.Snapshot(context.Background(), deckapi.SessionRef{Session: id})
	daemon, _ := formats.FromBundle(snap.Bundle)
	if edits.Hash(daemon) != edits.Hash(e.Doc) || !strings.Contains(deckText(t, s, id), "x=") {
		t.Fatalf("the daemon and the window differ:\n%s\n---\n%s", deckText(t, s, id), e.Doc.Deck.Canonical())
	}
	// nudged by the arrows: a command
	w.window.Press(platform.KeyRight)
	wait(t, application, "nudged", func() bool { return e.Result.Shapes[i].Rect.X > before.X+20 && !w.mirror.Syncing() })
	shot(t, application, w.window, "gui-box")
}

// TestThemeLayoutAndShow: a theme from the gallery, a slide from the
// layout gallery, then F5: the show's window follows the daemon's show
// (next, the presenter view, Escape ends it).
func TestThemeLayoutAndShow(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	reg := w.ui.Registry
	if err := reg.Run("theme.harbour", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	if err := reg.Run("newslide.title-content", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	e := w.mirror.Editor
	wait(t, application, "the theme and the slide", func() bool {
		return templates.Of(e.Doc.Styles) == "harbour" && e.Count() == 2 && !w.mirror.Syncing()
	})
	shot(t, application, w.window, "gui-theme")
	w.window.RequestFocus(w.view)
	w.window.Press(platform.FunctionKey(5))
	wait(t, application, "the show's window", func() bool { return w.show != nil && w.running != nil && w.running.Number == 1 })
	shot(t, application, w.show.window, "gui-show")
	w.show.window.Press(platform.KeySpace)
	wait(t, application, "slide 2", func() bool { return w.running != nil && w.running.Number == 2 })
	w.show.window.Press(platform.KeyV)
	shot(t, application, w.show.window, "gui-presenter")
	if !w.show.view.presenter {
		t.Fatal("no presenter view")
	}
	w.show.window.Press(platform.KeyB)
	wait(t, application, "black", func() bool { return w.running != nil && w.running.Screen == "black" })
	w.show.window.Press(platform.KeyEscape)
	wait(t, application, "the show ended", func() bool {
		st, _ := s.State(context.Background())
		return w.show == nil && len(st.Shows) == 0
	})
}

// TestForeignFile: a .pptx opens with Ctrl+S keeping .pptx (Q1); a
// theme opens in a window of its own.
func TestForeignFile(t *testing.T) {
	dir := t.TempDir()
	d, err := templates.New("paper")
	if err != nil {
		t.Fatal(err)
	}
	pptx := filepath.Join(dir, "talk.pptx")
	if err := formats.WriteFile(d, formats.PPTX, pptx); err != nil {
		t.Fatal(err)
	}
	application, app, s := start(t, pptx)
	w := app.order[0]
	if w.mirror.Session.Format != "pptx" {
		t.Fatalf("%+v", w.mirror.Session)
	}
	shot(t, application, w.window, "gui-pptx")
	w.window.RequestFocus(w.view)
	w.mirror.Editor.Select(0)
	w.window.Type(" edited")
	w.window.Press(platform.KeyS, platform.ModCtrl)
	wait(t, application, "saved as pptx", func() bool {
		data, err := os.ReadFile(pptx)
		if err != nil {
			return false
		}
		opened, err := formats.Read(pptx, data, nil)
		return err == nil && strings.HasPrefix(opened.Deck.Deck.Slides[0].Title(), "Presentation title") &&
			strings.HasSuffix(opened.Deck.Deck.Slides[0].Title(), " edited") && !w.mirror.Session.Dirty
	})
	app.newDeck("slate")
	wait(t, application, "the theme's window", func() bool { return len(app.order) == 2 && app.order[1].mirror.Ready() })
	shot(t, application, app.order[1].window, "gui-theme-slate")
	state, _ := s.State(context.Background())
	if len(state.Sessions) != 2 {
		t.Fatalf("%d sessions", len(state.Sessions))
	}
	app.order[1].requestClose()
	wait(t, application, "closed", func() bool {
		st, _ := s.State(context.Background())
		return len(st.Sessions) == 1 && len(app.order) == 1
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

// TestReadOnlyFormats: a .ppt (LibreOffice's) and a .key open imported
// in windows of their own: the title says so, the compatibility bar says
// the file opens read only, Ctrl+S asks for a name (Save As), the
// original is untouched.
func TestReadOnlyFormats(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // the dialog lists the home folder: this test's
	paths := fixtures(t, "plain.ppt", "review.key")
	before, _ := os.ReadFile(paths[0])
	application, app, _ := start(t, paths[0])
	app.openPath(paths[1])
	wait(t, application, "both windows", func() bool {
		return len(app.order) == 2 && app.order[0].mirror.Ready() && app.order[1].mirror.Ready()
	})
	for _, w := range app.order {
		s := w.mirror.Session
		if s.Imported != strings.TrimPrefix(filepath.Ext(s.Title), ".") || s.Path != "" {
			t.Fatalf("%+v", s)
		}
		if !strings.Contains(w.window.Title(), "(imported from ."+s.Imported+")") {
			t.Errorf("title %q", w.window.Title())
		}
		if len(w.bars.Children()) == 0 || !strings.HasPrefix(compatText(s.Compat, s.Imported), "This ."+s.Imported+" file opens read only") {
			t.Errorf("%s: the bar %q", s.Title, compatText(s.Compat, s.Imported))
		}
		shot(t, application, w.window, "gui-open-"+s.Imported)
	}
	w := app.order[0]
	w.window.RequestFocus(w.view)
	w.window.Press(platform.KeyS, platform.ModCtrl)
	wait(t, application, "the Save As dialog", func() bool { return w.window.Overlay() != nil })
	w.window.Press(platform.KeyEscape)
	if after, _ := os.ReadFile(paths[0]); !bytes.Equal(before, after) {
		t.Fatal("the .ppt changed")
	}
}

// TestPassword: an encrypted .odp asks for its password in a dialog with
// a masked field; a wrong one keeps the dialog up saying so; the right
// one opens it (no path: Save asks for a name; the bar says the password
// isn't kept) and the field is wiped. An encrypted .ppt's dialog
// canceled (Escape) opens nothing.
func TestPassword(t *testing.T) {
	paths := fixtures(t, "enc-plain.odp", "enc-hand.ppt")
	application, app, s := start(t)
	app.openPath(paths[0])
	wait(t, application, "the password dialog", func() bool { return app.prompt != nil && app.order[0].window.Overlay() != nil })
	p, w := app.prompt, app.order[0]
	shot(t, application, w.window, "gui-password")
	w.window.Type("wrong")
	if p.field.Len() != 5 {
		t.Fatalf("typed %d characters", p.field.Len())
	}
	w.window.Press(platform.KeyReturn)
	wait(t, application, "a wrong password said", func() bool { return p.problem.Visible() && !p.busy })
	if p.done || p.field.Len() != 0 {
		t.Fatalf("after a wrong password: done %v, %d characters kept", p.done, p.field.Len())
	}
	shot(t, application, w.window, "gui-password-wrong")
	w.window.Type("secret")
	w.window.Press(platform.KeyReturn)
	wait(t, application, "the deck's window", func() bool { return len(app.order) == 2 && app.order[1].mirror.Ready() })
	if !p.done || p.field.Len() != 0 || w.window.Overlay() != nil {
		t.Fatalf("the dialog: done %v, %d characters", p.done, p.field.Len())
	}
	session := app.order[1].mirror.Session
	if session.Path != "" || session.Format != formats.ODP || session.Compat[len(session.Compat)-1] != formats.Protected {
		t.Fatalf("%+v", session)
	}
	if !strings.Contains(deckText(t, s, session.ID), "A plain deck") {
		t.Fatal("not decrypted")
	}
	app.openPath(paths[1])
	wait(t, application, "the second dialog", func() bool { return app.prompt != p && app.order[1].window.Overlay() != nil })
	app.order[1].window.Type("se")
	app.order[1].window.Press(platform.KeyEscape)
	wait(t, application, "the dialog gone", func() bool { return app.prompt.done && app.order[1].window.Overlay() == nil })
	if !app.prompt.canceled || app.prompt.field.Len() != 0 {
		t.Fatal("not canceled, or what was typed kept")
	}
	for i := 0; i < 20; i++ {
		application.PumpOnce()
	}
	if st, _ := s.State(context.Background()); len(st.Sessions) != 2 || len(app.order) != 2 {
		t.Fatalf("%d sessions after Cancel", len(st.Sessions))
	}
}

// TestPasswordAtLaunch: launched with an encrypted file, the dialog shows
// in the window made at start, which the deck then takes.
func TestPasswordAtLaunch(t *testing.T) {
	paths := fixtures(t, "enc-hand.ppt")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	application := ui.New(ui.Options{Headless: true, Scale: 1, DisableLookWatch: true, Theme: style.ThemeOverride{Pack: "fluent"}})
	first, err := application.NewWindow(windowOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	app := newGUIApp(application, first, paths, true)
	app.quit = func() {}
	s := service.New(service.Options{Home: t.TempDir(), Publish: func(state deckapi.State) {
		application.Post(func() { app.show(state) })
	}})
	t.Cleanup(s.Shutdown)
	app.api = s
	app.connected()
	s.Connected(+1)
	wait(t, application, "the password dialog", func() bool { return app.prompt != nil && first.Overlay() != nil })
	shot(t, application, first, "gui-password-launch")
	first.Type("secret")
	first.Press(platform.KeyReturn)
	wait(t, application, "the deck", func() bool { return len(app.order) == 1 && app.order[0].mirror.Ready() })
	t.Cleanup(func() {
		app.order[0].mirror.Close()
		app.order[0].window.Close()
	})
	if app.order[0].window != first || app.order[0].mirror.Session.Format != formats.XDeck || app.order[0].mirror.Session.Imported != formats.PPT {
		t.Fatalf("%+v", app.order[0].mirror.Session)
	}
}
