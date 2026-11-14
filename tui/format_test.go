package main

import (
	"strings"
	"testing"

	"github.com/codemodify/office-shared/ui/commands"
)

// TestFormatShapeAndFonts: the ribbon's font and size boxes and the font
// colour menu set the title's text; Shape Fill, Shape Outline and Outline
// Weight a shape's look (a rectangle's No fill writes none: a rectangle
// has no fill by default); each in the daemon's deck.
func TestFormatShapeAndFonts(t *testing.T) {
	d, app, s := start(t, 160, nil, false)
	reg := app.ui.Registry
	e := app.current.mirror.Editor
	font, size := app.ui.Item("home.font"), app.ui.Item("home.fontsize")
	if font == nil || size == nil || app.ui.Item("home.color") == nil || app.ui.Item("format.fill") == nil {
		t.Fatal("the ribbon lacks the font boxes, Font colour or Shape Fill")
	}
	d.Press("tab") // the title placeholder
	d.Type("Q3 review")
	d.Press("escape")
	wait(t, d, "the title", func() bool { return !app.current.mirror.Syncing() && !e.Editing() && len(e.Selected()) == 1 })
	size.Set("40")
	font.Set("serif")
	if err := reg.Run("home.color.green", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	id := app.current.mirror.Session.ID
	wait(t, d, "the daemon's fonts", func() bool {
		text := deckText(t, s, id)
		return !app.current.mirror.Syncing() && strings.Contains(text, "font-size: 40pt") && strings.Contains(text, "font-family: serif") && strings.Contains(text, "color: #00b050")
	})
	if size.Value() != "40" {
		t.Fatalf("the size box shows %q", size.Value())
	}
	if err := reg.Run("shape.rect", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, d, "the shape", func() bool { return !app.current.mirror.Syncing() && e.CanFormatShapes() })
	for _, c := range []string{"format.fill.none", "format.outline.accent1", "format.weight.1.5pt"} {
		if err := reg.Run(c, commands.ViaButton); err != nil {
			t.Fatal(err)
		}
	}
	wait(t, d, "the daemon's shape", func() bool {
		text := deckText(t, s, id)
		return !app.current.mirror.Syncing() && !strings.Contains(text, "background-color") && strings.Contains(text, "stroke: 1.5pt solid var(--accent1)")
	})
	shot(t, d, "tui-format-shape")
}

// TestShapeTyping: a shape added by Insert > Shapes takes typing at once,
// its text in the daemon's deck and the mirror's.
func TestShapeTyping(t *testing.T) {
	d, app, s := start(t, 160, nil, false)
	e := app.current.mirror.Editor
	if err := app.ui.Registry.Run("shape.rect", commands.ViaButton); err != nil {
		t.Fatal(err)
	}
	wait(t, d, "the shape", func() bool { return !app.current.mirror.Syncing() && e.CanFormatShapes() })
	d.Type("In the rectangle")
	id := app.current.mirror.Session.ID
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("editing %v, selected %v, the deck:\n%s", e.Editing(), e.Selected(), deckText(t, s, id))
		}
	})
	wait(t, d, "the daemon's shape text", func() bool {
		return !app.current.mirror.Syncing() && strings.Contains(deckText(t, s, id), "In the rectangle")
	})
	shapes := e.Slide().Shapes
	if last := shapes[len(shapes)-1]; last.Body == nil || last.Body.PlainText() != "In the rectangle" {
		t.Fatalf("the mirror's shape holds %q", last.Body.PlainText())
	}
}
