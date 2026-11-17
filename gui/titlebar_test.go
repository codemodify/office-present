package main

import (
	"github.com/codemodify/office-present/internal/edits"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-shared/ui/commands"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// holdOn presses the left button on c, keeps it down at least d and until
// held says the hold came (10 s at most), and lets go.
func holdOn(application *ui.Application, w *deckWindow, c widget.Component, d time.Duration, held func() bool) {
	o, b := widget.DeviceOrigin(c), c.Bounds()
	at := paint2d.Pt(o.X+b.Dx()/2, o.Y+b.Dy()/2)
	w.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at})
	w.window.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: at, Button: platform.ButtonLeft})
	start := time.Now()
	for time.Since(start) < d || (!held() && time.Since(start) < 10*time.Second) {
		application.PumpOnce()
		time.Sleep(10 * time.Millisecond)
	}
	w.window.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: at, Button: platform.ButtonLeft})
	application.PumpOnce()
}

// TestTitleBar: the window's title bar is the shown deck's: New (the
// themes), Open, Save (a click saves, a hold asks Save As), Export (PDF,
// handouts, notes pages, pictures, the formats), Print (slides, handouts,
// notes pages), Settings, the Advanced switch; no File tab, no Advanced box
// in the tab row, no first run's note.
func TestTitleBar(t *testing.T) {
	application, app, _ := start(t)
	w := app.order[0]
	b := w.bar
	if w.window.TitleBar() != b.Head || !b.Head.ShowTitle {
		t.Fatal("the window's title bar is not the deck's")
	}
	if b.New == nil || b.Open == nil || b.Save == nil || b.Export == nil || b.PrintMenu == nil || b.Settings == nil || b.Advanced == nil {
		t.Fatal("a title bar button is missing")
	}
	// Undo, Redo, Present and Search left the quick access row (gone)
	if b.Undo == nil || b.Redo == nil || b.Search == nil || w.root != widget.Component(w.shell) {
		t.Fatal("Undo, Redo or Search not in the title bar, or the quick access row still there")
	}
	present := false
	for _, c := range b.Buttons() {
		if ib, ok := c.(*widgets.IconButton); ok && ib.Icon == style.IconPlay && strings.HasPrefix(ib.Tip, "From Beginning") {
			present = true
		}
	}
	if !present {
		t.Error("no Present button in the title bar")
	}
	// the ribbon's buttons are icons alone, stand-ins drawn in every set
	for id := range standInIcons {
		if c := w.ui.Registry.Get(id); c != nil {
			if got, ok := style.IconByStem(c.Icon); !ok || !style.Drawable(got) {
				t.Errorf("%s: %q is not a mark every set draws", id, c.Icon)
			}
		}
	}
	if !w.shell.Ribbon.IconsOnly {
		t.Error("the ribbon shows words")
	}
	for want, got := range map[string]string{
		"New presentation from a template (Ctrl+N: a blank one)": b.New.Tip,
		"Open (Ctrl+O)":                        b.Open.Tip,
		"Save (Ctrl+S); hold to save as (F12)": b.Save.Tip,
		"Print (Ctrl+P)":                       b.PrintMenu.Tip,
	} {
		if got != want {
			t.Errorf("tooltip %q, want %q", got, want)
		}
	}
	cells := w.shell.Ribbon.CellRects()
	// no backstage (the owner, 2026-11-15), but File is back as the look's
	// own button dropping the title bar's file actions (goframework R296)
	if w.ui.Ribbon.Backstage != nil {
		t.Fatal("the GUI has a backstage")
	}
	if _, ok := cells["File"]; !ok || w.shell.Ribbon.FileMenu == nil || len(w.shell.Ribbon.FileMenu()) == 0 {
		t.Fatal("the ribbon has no File button with the file actions")
	}
	if _, ok := cells["Advanced"]; ok {
		t.Fatal("the ribbon still has the Advanced box")
	}
	for _, m := range w.ui.Ribbon.Menus() {
		if strings.ReplaceAll(m.Title, "&", "") == "File" {
			t.Fatal("the classic menu bar still has File")
		}
	}
	if w.bars.Children() != nil {
		t.Fatalf("bars over a new deck: %d (the first run's note is gone)", len(w.bars.Children()))
	}
	shot(t, application, w.window, "gui-titlebar")

	w.window.ClickComponent(b.Advanced)
	wait(t, application, "advanced", func() bool {
		return w.ui.Ribbon.Layer() == commands.Advanced && app.state.Settings.Advanced && b.Advanced.Checked
	})
	w.window.Press(platform.KeyA, platform.ModCtrl|platform.ModAlt)
	wait(t, application, "basic", func() bool { return w.ui.Ribbon.Layer() == commands.Basic && !b.Advanced.Checked })

	var asked []string
	w.pick = func(o widgets.FileDialogOptions, picked func(string)) { asked = append(asked, o.Title) }
	path := filepath.Join(t.TempDir(), "held.xdeck")
	w.saveAsPath(path, false, nil)
	wait(t, application, "named", func() bool { return w.mirror.Session.Path != "" && !w.mirror.Session.Dirty })
	w.window.Press(platform.KeyM, platform.ModCtrl) // a new slide: a change
	wait(t, application, "changed", func() bool { return w.mirror.Session.Dirty })
	w.window.ClickComponent(b.Save)
	wait(t, application, "saved by the click", func() bool { return !w.mirror.Session.Dirty })
	if len(asked) != 0 {
		t.Fatalf("a click on a named deck asked %v", asked)
	}
	holdOn(application, w, b.Save, 700*time.Millisecond, func() bool { return len(asked) == 1 })
	wait(t, application, "Save As by the hold", func() bool { return len(asked) == 1 })
	if asked[0] != "Save As" {
		t.Fatalf("the hold asked %q", asked[0])
	}

	wait(t, application, "the themes", func() bool { return len(app.templates) > 0 })
	items := b.New.Build()
	if len(items) != 2+len(app.templates) || items[0].Text != "Blank presentation" {
		t.Fatalf("New's menu: %d rows", len(items))
	}
	w.window.ClickComponent(b.New)
	wait(t, application, "New's menu", func() bool { return b.New.IsOpen() })
	shot(t, application, w.window, "gui-titlebar-new")
	b.New.Close()
	items[2].OnClick()
	wait(t, application, "the theme's tab", func() bool { return len(app.order) == 2 && app.order[1].mirror.Ready() })
	app.showTab(w)

	ex := b.Export.Build()
	var words []string
	for _, it := range ex {
		words = append(words, it.Text)
	}
	joined := strings.Join(words, "|")
	for _, want := range []string{"PDF (.pdf)", "Handouts", "Notes pages", "picture", "(.pptx)"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("Export offers %v", words)
		}
	}
	if pr := b.PrintMenu.Build(); len(pr) != 3 {
		t.Fatalf("Print's menu: %d rows", len(pr))
	}
	pdf := filepath.Join(t.TempDir(), "held.pdf")
	w.pick = func(o widgets.FileDialogOptions, picked func(string)) { picked(pdf) }
	ex[0].OnClick()
	wait(t, application, "the PDF", func() bool {
		data, err := os.ReadFile(pdf)
		return err == nil && strings.HasPrefix(string(data), "%PDF")
	})
}

// TestSettings: Settings shows General (Advanced, the menu bar, the
// presenter view) and Appearance; a theme picked applies at once and is
// kept in the window's own file, never look.json.
func TestSettings(t *testing.T) {
	application, app, _ := start(t)
	w := app.order[0]
	app.themeFile = filepath.Join(t.TempDir(), "office-present-gui-theme.json")
	w.window.ClickComponent(w.bar.Settings)
	wait(t, application, "the dialog", func() bool { return app.settings != nil && w.window.Overlay() != nil })
	shot(t, application, w.window, "gui-settings")
	if err := app.settings.Theme.Use("fluent-night"); err != nil {
		t.Fatal(err)
	}
	if app.application.Theme().Pack != "fluent-night" {
		t.Fatal("the pick did not apply")
	}
	if kept, err := style.LoadThemeOverride(app.themeFile); err != nil || kept.Pack != "fluent-night" {
		t.Fatalf("kept %+v, %v", kept, err)
	}
	if _, err := os.Stat(style.AppearancePath()); err == nil {
		t.Fatal("look.json was written")
	}
	pressIn(t, w, "Close")
	wait(t, application, "closed", func() bool { return app.settings == nil && w.window.Overlay() == nil })
	if err := w.ui.Registry.Run("file.options", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the dialog again", func() bool { return app.settings != nil })
}

// TestThemeFile: the window's theme file is the app's own.
func TestThemeFile(t *testing.T) {
	if got := ThemeFile(); !strings.HasSuffix(got, filepath.Join("office-present", "office-present-gui-theme.json")) {
		t.Fatalf("theme file %q", got)
	} // every framework theme linked (the owner, 2026-11-15)
	if n := len(style.ListThemes()); n < 40 {
		t.Errorf("%d themes in the build", n)
	}
}

// TestInsertedShapeTakesTyping: after Shapes › Rectangle, picked with the
// keyboard elsewhere (the ribbon), the slide has it and typing goes into
// the new shape (the pre-try gate, 2026-11-15).
func TestInsertedShapeTakesTyping(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	w.window.RequestFocus(w.shell.Ribbon)
	application.PumpOnce()
	id := "shape." + edits.Shapes[0]
	if err := w.ui.Registry.Run(id, commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the slide has the keyboard", func() bool { return w.window.Focus() == widget.Component(w.view) })
	wait(t, application, "the shape selected", func() bool { return len(w.mirror.Editor.Selected()) == 1 && !w.mirror.Syncing() })
	w.window.Type("Typed in") // typing on the selected shape types into it
	wait(t, application, "the text in the shape", func() bool { return strings.Contains(deckText(t, s, w.mirror.Session.ID), "Typed in") })
}

// TestChartIsAccessible: an inserted chart is on the accessibility bus,
// an image with its type, title and data (the pre-try gate, 2026-11-15).
func TestChartIsAccessible(t *testing.T) {
	application, app, _ := start(t)
	w := app.order[0]
	if err := w.ui.Registry.Run("chart.column", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	found := ""
	wait(t, application, "the chart's accessible node", func() bool {
		for _, n := range w.view.Canvas.AccessibleItems() {
			if n.Role == a11y.RoleImage && strings.HasPrefix(n.Name, "Column chart") && strings.Contains(n.Description, "Series 1:") {
				found = n.Name
				return true
			}
		}
		return false
	})
	_ = found
}

// TestSorterWheel: the wheel down scrolls the slide sorter down, up back
// (desktop-ui's wheel is positive downwards: the owner, 2026-11-15).
func TestSorterWheel(t *testing.T) {
	application, app, _ := start(t)
	w := app.order[0]
	if err := w.ui.Registry.Run("view.sorter", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the sorter", func() bool { return w.sorter != nil })
	w.sorter.MouseWheel(widget.MouseEvent{Scroll: paint2d.Pt(0, 2)})
	if w.sorter.scroll != 120 { // 60 a notch, a notch one (goframework R277)
		t.Fatalf("two notches down left the sorter at %v, not 120", w.sorter.scroll)
	}
	down := w.sorter.scroll
	w.sorter.MouseWheel(widget.MouseEvent{Scroll: paint2d.Pt(0, -1)})
	if w.sorter.scroll >= down {
		t.Fatal("the wheel up did not scroll back up")
	}
}
