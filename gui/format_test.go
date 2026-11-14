package main

import (
	"strings"
	"testing"

	"github.com/codemodify/office-shared/ui/commands"
	"goframework.io/desktop-ui/platform"
)

// TestFormatShapeAndFonts: Home's font and size boxes and the font
// colour menu set the selected placeholder's text, Shape Fill, Shape
// Outline and Outline Weight a shape's look, each in the daemon's deck;
// the boxes show what the text is drawn in.
func TestFormatShapeAndFonts(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	reg := w.ui.Registry
	e := w.mirror.Editor
	font, size := w.ui.Item("home.font"), w.ui.Item("home.fontsize")
	if font == nil || size == nil || w.ui.Item("home.color") == nil || w.ui.Item("format.fill") == nil || w.ui.Item("format.outline") == nil {
		t.Fatal("Home lacks the font boxes, Font colour, Shape Fill or Shape Outline")
	}
	if v := font.Values(); len(v) == 0 {
		t.Fatal("the font box lists no family")
	}
	w.window.RequestFocus(w.view)
	e.Select(0) // the title placeholder: typing goes into it
	w.window.Type("Q3 review")
	w.window.Press(platform.KeyEscape)
	wait(t, application, "the title", func() bool { return !w.mirror.Syncing() && !e.Editing() && len(e.Selected()) == 1 })
	if size.Value() == "" || font.Value() == "" {
		t.Fatalf("the boxes show %q %q", font.Value(), size.Value())
	}
	if c := reg.Get("format.fill.red"); c == nil || c.IsEnabled() {
		t.Fatal("Shape Fill is offered for a placeholder")
	}
	size.Set("54")
	font.Set("Liberation Serif")
	if err := reg.Run("home.color.blue", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	id := w.mirror.Session.ID
	t.Cleanup(func() { if t.Failed() { t.Log(deckText(t, s, w.mirror.Session.ID)) } })
	wait(t, application, "the daemon's fonts", func() bool {
		text := deckText(t, s, id)
		return !w.mirror.Syncing() && strings.Contains(text, "font-size: 54pt") && strings.Contains(text, "Liberation Serif") && strings.Contains(text, "color: #0070c0")
	})
	if size.Value() != "54" || font.Value() != "Liberation Serif" {
		t.Fatalf("the boxes show %q %q", font.Value(), size.Value())
	}
	if err := reg.Run("shape.ellipse", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the shape", func() bool { return !w.mirror.Syncing() && e.CanFormatShapes() })
	for _, c := range []string{"format.fill.accent2", "format.outline.darkblue", "format.weight.3pt"} {
		if err := reg.Run(c, commands.ViaButton); err != nil {
			t.Fatal(err)
		}
	}
	wait(t, application, "the daemon's shape", func() bool {
		text := deckText(t, s, id)
		return !w.mirror.Syncing() && strings.Contains(text, "fill: var(--accent2)") && strings.Contains(text, "stroke: 3pt solid #002060")
	})
	if c := reg.Get("format.fill.accent2"); c == nil || !c.IsChecked() {
		t.Fatal("Shape Fill's Accent 2 is not checked")
	}
	shot(t, application, w.window, "gui-format-shape")
}

// TestShapeTyping: a shape added by Insert > Shapes takes typing at once,
// its text in the daemon's deck and the mirror's.
func TestShapeTyping(t *testing.T) {
	application, app, s := start(t)
	w := app.order[0]
	e := w.mirror.Editor
	if err := w.ui.Registry.Run("shape.ellipse", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, application, "the shape", func() bool { return !w.mirror.Syncing() && e.CanFormatShapes() })
	w.window.RequestFocus(w.view)
	w.window.Type("In the ellipse")
	id := w.mirror.Session.ID
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("editing %v, selected %v, the deck:\n%s", e.Editing(), e.Selected(), deckText(t, s, id))
		}
	})
	wait(t, application, "the daemon's shape text", func() bool {
		return !w.mirror.Syncing() && strings.Contains(deckText(t, s, id), "In the ellipse")
	})
	shapes := e.Slide().Shapes
	if last := shapes[len(shapes)-1]; last.Body == nil || last.Body.PlainText() != "In the ellipse" {
		t.Fatalf("the mirror's shape holds %q", last.Body.PlainText())
	}
}
