package main

import (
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
		opened, err := formats.Read(pptx, data)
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
