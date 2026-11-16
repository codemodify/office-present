package appui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/fonts/fontnames"
	"github.com/codemodify/office-shared/ui/commands"
	"github.com/codemodify/office-shared/ui/docedit"
	"github.com/codemodify/office-shared/ui/ribbon"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// ShapeColour is a colour Shape Fill and Shape Outline offer.
type ShapeColour struct{ ID, Label, Value string }

// ShapeColours are Shape Fill's and Shape Outline's colours: the deck's
// theme colours (they follow Design > Themes), then docedit's standard
// colours (the font colour menu's).
var ShapeColours = func() []ShapeColour {
	out := []ShapeColour{{"dark1", "Text (theme)", "var(--dark1)"}, {"light1", "Background (theme)", "var(--light1)"}}
	for i := 1; i <= 6; i++ {
		n := strconv.Itoa(i)
		out = append(out, ShapeColour{"accent" + n, "Accent " + n + " (theme)", "var(--accent" + n + ")"})
	}
	for _, c := range docedit.FontColors {
		out = append(out, ShapeColour{c.ID, c.Name, c.Hex})
	}
	return out
}()

func colourIDs() []string {
	var out []string
	for _, c := range ShapeColours {
		out = append(out, c.ID)
	}
	return out
}

func weightIDs() []string { return slideedit.OutlineWidths }

// formatCommands are Format Shape's (Shape Fill, Shape Outline, Outline
// Weight: the selected boxes, through the mirror) and the font boxes'
// commands.
func (thisRef *App) formatCommands(ready func() bool, editor func() *slideedit.Editor, do func(deckapi.EditInput) func()) {
	shapes := func() bool { return ready() && editor().CanFormatShapes() }
	text := func() bool { return ready() && editor().CanFormatText() }
	keywords := []string{"format shape", "fill", "colour", "color", "background"}
	lines := []string{"format shape", "outline", "line", "border", "colour", "color"}
	add := func(id, label string, kw []string, cmd, value string, checked func() bool) {
		thisRef.Registry.MustAdd(&commands.Command{ID: id, Label: label, Keywords: kw, Toggle: true, Enabled: shapes,
			Run: do(deckapi.EditInput{Command: cmd, Text: value}), Checked: func() bool { return shapes() && checked() }})
	}
	fill := func(v string) func() bool { return func() bool { return editor().ShapeFill() == v } }
	outline := func(v string) func() bool {
		return func() bool {
			cur := editor().ShapeOutline()
			if v == "none" {
				return cur == "none"
			}
			_, _, c := slideedit.OutlineParts(cur)
			return c == v
		}
	}
	add("format.fill.none", "No fill", keywords, deckapi.CommandFill, "none", fill("none"))
	add("format.outline.none", "No outline", lines, deckapi.CommandOutline, "none", outline("none"))
	for _, c := range ShapeColours {
		add("format.fill."+c.ID, c.Label, keywords, deckapi.CommandFill, c.Value, fill(c.Value))
		add("format.outline."+c.ID, c.Label, lines, deckapi.CommandOutline, c.Value, outline(c.Value))
	}
	for _, w := range slideedit.OutlineWidths {
		label := strings.TrimSuffix(w, "pt") + " pt"
		add("format.weight."+w, label, []string{"format shape", "outline", "weight", "width", "thickness"}, deckapi.CommandOutlineWidth, w,
			func() bool {
				width, _, _ := slideedit.OutlineParts(editor().ShapeOutline())
				return width == w
			})
	}
	if thisRef.hooks.Fonts != nil {
		thisRef.Registry.MustAdd(
			&commands.Command{ID: "home.font", Label: "Font", Run: func() {}, Enabled: text},
			&commands.Command{ID: "home.fontsize", Label: "Font size", Run: func() {}, Enabled: text})
	}
	thisRef.swatches = map[string]func() color.Color{"home.color": func() color.Color {
		if !text() {
			return nil
		}
		e := editor()
		if c, ok := docedit.RGBA(e.Styles.Expand(e.TextColor())); ok {
			return c
		}
		return nil
	}}
	// the shape's fill and outline colours over their marks' bars, as the
	// font colour's (R282: IconFill, IconShapeOutline)
	shapeColour := func(value func(*slideedit.Editor) string) func() color.Color {
		return func() color.Color {
			if !ready() {
				return nil
			}
			e := editor()
			if e == nil || !e.CanFormatShapes() {
				return nil
			}
			if c, ok := docedit.RGBA(e.Styles.Expand(value(e))); ok {
				return c
			}
			return nil
		}
	}
	thisRef.swatches["format.fill"] = shapeColour(func(e *slideedit.Editor) string { return e.ShapeFill() })
	thisRef.swatches["format.outline"] = shapeColour(func(e *slideedit.Editor) string {
		_, _, c := slideedit.OutlineParts(e.ShapeOutline())
		return c
	})
}

// fontBoxes are Home's font and size boxes (none without the daemon's
// families).
func (thisRef *App) fontBoxes() []ribbon.Item {
	if thisRef.hooks.Fonts == nil {
		return nil
	}
	m := thisRef.mirror
	editor := func() *slideedit.Editor {
		if x := m(); x != nil && x.Ready() && x.Editor.CanFormatText() {
			return x.Editor
		}
		return nil
	}
	set := func(cmd string, v func(string) string) func(string) {
		return func(text string) {
			if x := m(); x != nil && x.Ready() && strings.TrimSpace(text) != "" {
				x.Do(deckapi.EditInput{Command: cmd, Text: v(strings.TrimSpace(text))})
			}
		}
	}
	font := ribbon.Item{Kind: ribbon.Box, Command: "home.font", KeyTip: "OF", Basic: true, Width: 16,
		Value: func() string {
			if e := editor(); e != nil {
				return fontnames.Shown(e.FontFamily(), thisRef.generics())
			}
			return ""
		},
		Values: thisRef.fontValues,
		Set:    set(deckapi.CommandFont, fontnames.Chosen)}
	size := ribbon.Item{Kind: ribbon.Box, Command: "home.fontsize", KeyTip: "OS", Basic: true, Width: 5,
		Value: func() string {
			if e := editor(); e != nil {
				return e.FontSize()
			}
			return ""
		},
		Values: FontSizes,
		Set:    set(deckapi.CommandFontSize, func(v string) string { return v })}
	return []ribbon.Item{font, size}
}

func (thisRef *App) generics() map[string]string {
	if thisRef.hooks.Generics == nil {
		return nil
	}
	return thisRef.hooks.Generics()
}

// fontValues are the font box's families: the generic ones the daemon
// names first, each shown with the face it is drawn in (fontnames.Shown),
// then the daemon's families (office-documents' font box).
func (thisRef *App) fontValues() []string {
	generics := thisRef.generics()
	var out []string
	for _, kind := range []string{"sans-serif", "serif", "monospace"} {
		if generics[kind] != "" {
			out = append(out, fontnames.Shown(kind, generics))
		}
	}
	if thisRef.hooks.Fonts != nil {
		out = append(out, thisRef.hooks.Fonts()...)
	}
	return out
}

// FontSizes are the size box's sizes: docedit's, and the large ones a
// slide wants (PowerPoint's 54, 60, 66, 80, 96), as text.
func FontSizes() []string {
	sizes := append(slices.Clone(docedit.FontSizes), 54, 60, 66, 80, 96)
	slices.Sort(sizes)
	out := make([]string, len(sizes))
	for i, s := range sizes {
		out[i] = strconv.FormatFloat(s, 'f', -1, 64)
	}
	return out
}

// Item is the ribbon's item of a command (a box's, a menu's), nil when
// no tab has it.
func (thisRef *App) Item(id string) *ribbon.Item {
	var find func(items []ribbon.Item) *ribbon.Item
	find = func(items []ribbon.Item) *ribbon.Item {
		for i := range items {
			if items[i].Command == id {
				return &items[i]
			}
			if it := find(items[i].Menu); it != nil {
				return it
			}
		}
		return nil
	}
	for _, t := range thisRef.Ribbon.AllTabs() {
		for _, g := range t.Groups {
			if it := find(g.Items); it != nil {
				return it
			}
		}
	}
	return nil
}
