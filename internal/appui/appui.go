// Package appui is office-present's commands and ribbon (office-ux.md
// 5.2, 9.4), one description the desktop and terminal UIs both draw
// (through office-shared's ui/ribbon gui and tui): the editing commands
// of slideedit and its text core, sent through the window's mirror (so
// the daemon applies them too), the deck's own (layouts, themes, slide
// size, transitions, builds, shapes), undo and redo from the daemon's
// history, and the UI's own actions (files, dialogs, the clipboard, the
// slide show), which each UI gives as Hooks. A command whose hook a UI
// does not give is not offered: nothing half-built shows (the release
// checklist).
package appui

import (
	"image/color"
	"slices"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/mirror"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/ui/commands"
	"github.com/codemodify/office-shared/ui/docedit"
	"github.com/codemodify/office-shared/ui/ribbon"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// Hooks are a UI's own actions, by command ID ("file.open", "home.paste",
// "slideshow.frombeginning", ...); Checked, by command ID too, gives a
// toggle's state.
type Hooks struct {
	Run     map[string]func()
	Checked map[string]func() bool
	// Enabled, by command ID, says when a hook can run (nil: whenever a
	// deck is open).
	Enabled map[string]func() bool
	// Fonts are the families the daemon lays slides out with, Generics
	// the faces its generic families are drawn in (deckapi.State's): the
	// font box shows when Fonts is given.
	Fonts    func() []string
	Generics func() map[string]string
}

// App is the commands and the ribbon of a window.
type App struct {
	Registry *commands.Registry
	Ribbon   *ribbon.Ribbon
	mirror   func() *mirror.Mirror
	hooks    Hooks
	// swatches are the colour dropdowns' swatches (the colour at the
	// selection).
	swatches map[string]func() color.Color
}

// own are the UI's commands: their words, keys and icons; the hook runs.
var own = []commands.Command{
	{ID: "file.new", Label: "New", Keys: []string{"ctrl+n"}, WUIKeys: []string{"alt+n"}, Icon: "new"},
	{ID: "file.open", Label: "Open", Keys: []string{"ctrl+o"}, Icon: "open"},
	{ID: "file.save", Label: "Save", Keys: []string{"ctrl+s"}, Icon: "save"},
	{ID: "file.saveas", Label: "Save As", Keys: []string{"f12"}},
	{ID: "file.exportpdf", Label: "Export as PDF", Keywords: []string{"pdf", "export"}},
	{ID: "file.handouts", Label: "Export handouts (PDF)", Keywords: []string{"pdf", "handouts", "print", "notes"}},
	{ID: "file.notespages", Label: "Export notes pages (PDF)", Keywords: []string{"pdf", "notes", "speaker"}},
	{ID: "file.pictures", Label: "Export slides as pictures", Keywords: []string{"png", "svg", "images", "export"}},
	{ID: "file.print", Label: "Print", Keys: []string{"ctrl+p"}, Icon: "print"},
	{ID: "file.close", Label: "Close", Keys: []string{"ctrl+w"}, WUIKeys: []string{"alt+w"}},
	{ID: "file.options", Label: "Options", Keywords: []string{"settings", "preferences"}},
	{ID: "home.cut", Label: "Cut", Keys: []string{"ctrl+x"}, Icon: "cut"},
	{ID: "home.copy", Label: "Copy", Keys: []string{"ctrl+c"}, Icon: "copy"},
	{ID: "home.paste", Label: "Paste", Keys: []string{"ctrl+v"}, Icon: "paste"},
	{ID: "insert.picture", Label: "Picture", Icon: "image", Keywords: []string{"image", "photo"}},
	{ID: "insert.link", Label: "Link", Keys: []string{"ctrl+k"}, Icon: "link", Keywords: []string{"hyperlink", "url"}},
	{ID: "home.section", Label: "Section", Layer: commands.Advanced, Keywords: []string{"group", "chapter"}},
	{ID: "slideshow.frombeginning", Label: "From Beginning", Icon: "play", Keys: []string{"f5"}, Keywords: []string{"present", "show", "start"}},
	{ID: "slideshow.fromcurrent", Label: "From Current Slide", Keys: []string{"shift+f5"}, Keywords: []string{"present", "show"}},
	{ID: "slideshow.presenter", Label: "Presenter View", Toggle: true, Keywords: []string{"notes", "timer", "next slide"}},
	{ID: "chart.editdata", Label: "Edit Data", Icon: "table", Keywords: []string{"chart", "data", "series", "values", "categories"},
		Tip: "The selected chart's type, title and data"},
	{ID: "slideshow.setup", Label: "Set Up Slide Show", Keywords: []string{"monitor", "screen", "projector", "display", "presenter"},
		Tip: "The screen the slides show on, and the presenter view on another"},
	{ID: "view.normal", Label: "Normal", Toggle: true, Keywords: []string{"view", "edit", "slides"}},
	{ID: "view.sorter", Label: "Slide Sorter", Toggle: true, Keywords: []string{"view", "reorder", "overview", "grid", "thumbnails"}},
	{ID: "view.notes", Label: "Notes", Toggle: true, Keywords: []string{"speaker", "notes pane"}},
	{ID: "view.preview", Label: "Preview", Toggle: true, Keywords: []string{"picture", "image", "kitty", "sixel"}},
	{ID: "view.switchwindows", Label: "Switch Windows", Keywords: []string{"presentations", "decks", "tabs", "open files", "switch"},
		Tip: "Show another open presentation"},
	{ID: "view.nextwindow", Label: "Next presentation", Keys: []string{"ctrl+tab", "ctrl+f6"}, TUIKeys: []string{"ctrl+f6"}, WUIKeys: []string{"alt+pagedown"},
		Keywords: []string{"tab", "window", "switch"}},
	{ID: "view.previouswindow", Label: "Previous presentation", Keys: []string{"ctrl+shift+tab", "ctrl+shift+f6"}, TUIKeys: []string{"ctrl+shift+f6"},
		WUIKeys: []string{"alt+pageup"}, Keywords: []string{"tab", "window", "switch"}},
	{ID: "view.menubar", Label: "Menu bar", Toggle: true, Layer: commands.Advanced, Keywords: []string{"classic", "menus"}},
}

// TableSizes are Insert > Table's sizes (rows x columns, a header row
// first).
var TableSizes = []string{"2x2", "2x3", "3x3", "3x4", "4x4", "5x3", "5x5"}

// dropIcons are the dropdowns' stock icons (R147).
var dropIcons = map[string]string{"home.shapes": "shapes", "insert.shapes": "shapes", "home.newslidegallery": "slide", "home.layout": "layout", "insert.tables": "table-insert",
	"home.color": "text-color"}

// Layouts are the standard layouts the New slide and Layout galleries
// offer (the themes' six), with their words.
var Layouts = []struct{ ID, Label string }{
	{"title", "Title Slide"}, {"title-content", "Title and Content"}, {"two-content", "Two Content"},
	{"section-header", "Section Header"}, {"title-only", "Title Only"}, {"blank", "Blank"},
}

var shapeLabels = map[string]string{"rect": "Rectangle", "rounded-rect": "Rounded rectangle", "ellipse": "Oval",
	"triangle": "Triangle", "arrow": "Arrow", "chevron": "Chevron", "star": "Star", "callout": "Callout"}

func title(s string) string {
	if s == "" {
		return s
	}
	words := strings.Split(s, "-")
	for i, w := range words {
		if i == 0 && w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// Build makes a window's commands and ribbon: m is the window's mirror
// (nil until its deck is loaded).
func Build(m func() *mirror.Mirror, hooks Hooks) (*App, error) {
	a := &App{Registry: commands.New(), mirror: m, hooks: hooks}
	ready := func() bool { x := m(); return x != nil && x.Ready() }
	editor := func() *slideedit.Editor { return m().Editor }
	do := func(in deckapi.EditInput) func() {
		return func() {
			if ready() {
				m().Do(in)
			}
		}
	}
	// the text's and the slide editor's commands, through the mirror
	probe := docedit.Commands(nil)
	keep := func(id string) bool { return slices.Contains(edits.Text, id) }
	for _, c := range append(probe, slideedit.Commands(nil)...) {
		if edits.Local[c.ID] || c.ID == "edit.selectall" || (strings.HasPrefix(c.ID, "home.") && !keep(c.ID) &&
			!slices.Contains([]string{"home.newslide", "home.duplicate", "home.deleteslide"}, c.ID)) {
			continue
		}
		id := c.ID
		made := &commands.Command{ID: id, Label: c.Label, Short: c.Short, Tip: c.Tip, Keys: c.Keys, TUIKeys: c.TUIKeys,
			WUIKeys: c.WUIKeys, Icon: c.Icon, Layer: c.Layer, Keywords: c.Keywords, Toggle: c.Toggle,
			Run: do(deckapi.EditInput{Command: id}),
			Enabled: func() bool {
				if !ready() {
					return false
				}
				live := m().Registry.Get(id)
				if live == nil {
					return false
				}
				if keep(id) {
					e := editor()
					return e.Editing() || len(e.Selected()) == 1
				}
				return live.IsEnabled()
			}}
		if c.Toggle {
			made.Checked = func() bool {
				if !ready() {
					return false
				}
				live := m().Registry.Get(id)
				return live != nil && editor().Editing() && live.IsChecked()
			}
		}
		switch id {
		case "home.strike", "home.subscript", "home.superscript", "home.align.justify", "home.highlight":
			made.Layer = commands.Advanced
		case "home.newslide":
			made.Keywords = []string{"add", "slide"}
			made.Icon = "slide" // R147
		case "slideshow.hide":
			made.Keywords = []string{"skip", "hide"}
		}
		a.Registry.MustAdd(made)
	}
	hasLayout := func(id string) func() bool {
		return func() bool { return ready() && editor().Styles.Has(id) }
	}
	for _, l := range Layouts {
		l := l
		a.Registry.MustAdd(
			&commands.Command{ID: "newslide." + l.ID, Label: l.Label, Keywords: []string{"new slide", "layout"},
				Run: do(deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: l.ID}), Enabled: hasLayout(l.ID)},
			&commands.Command{ID: "layout." + l.ID, Label: l.Label, Toggle: true, Keywords: []string{"layout"},
				Run: do(deckapi.EditInput{Command: deckapi.CommandLayout, Text: l.ID}), Enabled: hasLayout(l.ID),
				Checked: func() bool { return ready() && editor().Slide().Layout() == l.ID }})
	}
	for _, t := range templates.List {
		t := t
		a.Registry.MustAdd(&commands.Command{ID: "theme." + t.ID, Label: t.Title, Toggle: true, Keywords: []string{"theme", "design", "colours"},
			Tip: t.Description, Run: do(deckapi.EditInput{Command: deckapi.CommandTheme, Text: t.ID}), Enabled: ready,
			Checked: func() bool { return ready() && templates.Of(editor().Doc.Styles) == t.ID }})
	}
	for _, size := range []string{"16:9", "4:3"} {
		size := size
		label := "Widescreen (16:9)"
		if size == "4:3" {
			label = "Standard (4:3)"
		}
		a.Registry.MustAdd(&commands.Command{ID: "design.size" + strings.ReplaceAll(size, ":", "x"), Label: label, Toggle: true,
			Keywords: []string{"slide size", "aspect"}, Run: do(deckapi.EditInput{Command: deckapi.CommandSize, Text: size}), Enabled: ready,
			Checked: func() bool { return ready() && edits.SlideSize(editor().Styles) == size }})
	}
	// Insert > Chart: a native chart keeping its data inline (9.8)
	a.Registry.MustAdd(&commands.Command{ID: "insert.charts", Label: "Chart", Icon: "chart-column", Run: func() {}})
	for _, kind := range edits.ChartTypes {
		a.Registry.MustAdd(&commands.Command{ID: "chart." + kind, Label: title(kind) + " chart", Keywords: []string{"chart", "graph", "plot", "insert"},
			Run: do(deckapi.EditInput{Command: deckapi.CommandChart, Text: kind}), Enabled: ready})
	}
	for _, size := range TableSizes {
		a.Registry.MustAdd(&commands.Command{ID: "table." + size, Label: strings.Replace(size, "x", " × ", 1) + " table",
			Keywords: []string{"table", "grid", "rows", "columns"}, Run: do(deckapi.EditInput{Command: deckapi.CommandTable, Text: size}), Enabled: ready})
	}
	for _, p := range edits.Shapes {
		a.Registry.MustAdd(&commands.Command{ID: "shape." + p, Label: shapeLabels[p], Keywords: []string{"shape", "draw"},
			Run: do(deckapi.EditInput{Command: deckapi.CommandShape, Text: p}), Enabled: ready})
	}
	for _, tr := range edits.Transitions {
		tr := tr
		a.Registry.MustAdd(&commands.Command{ID: "transition." + tr, Label: title(tr), Toggle: true, Layer: commands.Advanced,
			Keywords: []string{"transition"}, Run: do(deckapi.EditInput{Command: deckapi.CommandTransition, Text: tr}), Enabled: ready,
			Checked: func() bool {
				if !ready() {
					return false
				}
				v := editor().Slide().Attr.Value("transition")
				return v == tr || v == "" && tr == "none"
			}})
	}
	a.Registry.MustAdd(&commands.Command{ID: "transitions.applyall", Label: "Apply To All", Layer: commands.Advanced,
		Keywords: []string{"transition", "every slide"}, Enabled: ready, Run: func() {
			if ready() {
				v := editor().Slide().Attr.Value("transition")
				if v == "" {
					v = "none"
				}
				m().Do(deckapi.EditInput{Command: deckapi.CommandTransitionAll, Text: v})
			}
		}})
	animatable := func() bool {
		if !ready() {
			return false
		}
		e := editor()
		sel := e.Selected()
		return len(sel) == 1 && !e.Editing() && sel[0] < len(e.Result.Shapes) && e.Result.Shapes[sel[0]].Shape.ID() != ""
	}
	for _, effect := range append([]string{"none"}, edits.Effects...) {
		effect := effect
		a.Registry.MustAdd(&commands.Command{ID: "animate." + effect, Label: title(effect), Toggle: true, Layer: commands.Advanced,
			Keywords: []string{"animation", "build", "entrance"}, Run: do(deckapi.EditInput{Command: deckapi.CommandAnimate, Text: effect}),
			Enabled: animatable, Checked: func() bool {
				if !animatable() {
					return false
				}
				e := editor()
				got := edits.Animation(e.Slide(), e.Result.Shapes[e.Selected()[0]].Shape)
				return got == effect || got == "" && effect == "none"
			}})
	}
	a.formatCommands(ready, editor, do)
	// undo and redo: the daemon's history
	a.Registry.MustAdd(
		&commands.Command{ID: "edit.undo", Label: "Undo", Icon: "undo", Keys: []string{"ctrl+z"},
			Run: func() { m().Undo() }, Enabled: func() bool { return ready() && m().Session.CanUndo }},
		&commands.Command{ID: "edit.redo", Label: "Redo", Icon: "redo", Keys: []string{"ctrl+y", "ctrl+shift+z"},
			Run: func() { m().Redo() }, Enabled: func() bool { return ready() && m().Session.CanRedo }},
	)
	for _, c := range own {
		run := hooks.Run[c.ID]
		if run == nil {
			continue
		}
		made := c
		made.Run = run
		made.Enabled = ready
		if e := hooks.Enabled[c.ID]; e != nil {
			made.Enabled = e
		}
		if checked := hooks.Checked[c.ID]; checked != nil {
			made.Checked = checked
		}
		a.Registry.MustAdd(&made)
	}
	r, err := ribbon.New(a.Registry, ribbon.StandardBackstage("Present"), a.tabs()...)
	if err != nil {
		return nil, err
	}
	quick := []string{"edit.undo", "edit.redo"}
	if a.Registry.Get("file.save") != nil {
		quick = append([]string{"file.save"}, quick...)
	}
	if a.Registry.Get("slideshow.frombeginning") != nil { // Present (5.1; R147's play)
		quick = append(quick, "slideshow.frombeginning")
	}
	r.SetQuickAccess(quick...)
	a.Ribbon = r
	return a, nil
}

// tabs are 5.2's tabs, each item kept only when its command is offered.
func (thisRef *App) tabs() []*ribbon.Tab {
	has := func(id string) bool { return thisRef.Registry.Get(id) != nil }
	B := func(it ribbon.Item) ribbon.Item { it.Basic = true; return it }
	btn := func(id, tip string) ribbon.Item { return ribbon.Item{Kind: ribbon.Button, Command: id, KeyTip: tip} }
	tog := func(id, tip string) ribbon.Item { return ribbon.Item{Kind: ribbon.Toggle, Command: id, KeyTip: tip} }
	large := func(it ribbon.Item) ribbon.Item { it.Size = ribbon.Large; return it }
	gallery := func(id, label, tip string, choices []string) ribbon.Item {
		if thisRef.Registry.Get(id) == nil {
			thisRef.Registry.MustAdd(&commands.Command{ID: id, Label: label, Run: func() {}})
		}
		return ribbon.Item{Kind: ribbon.Gallery, Command: id, Label: label, KeyTip: tip, Choices: choices}
	}
	dropdown := func(id, label, tip string, choices []string) ribbon.Item {
		if thisRef.Registry.Get(id) == nil {
			thisRef.Registry.MustAdd(&commands.Command{ID: id, Label: label, Icon: dropIcons[id], Run: func() {}, Swatch: thisRef.swatches[id]})
		}
		it := ribbon.Item{Kind: ribbon.Dropdown, Command: id, Label: label, KeyTip: tip}
		for _, c := range choices {
			it.Menu = append(it.Menu, ribbon.Item{Kind: ribbon.Button, Command: c})
		}
		return it
	}
	group := func(id, label string, items ...ribbon.Item) ribbon.Group {
		g := ribbon.Group{ID: id, Label: label}
		for _, it := range items {
			if it.Kind == ribbon.Gallery || has(it.Command) {
				g.Items = append(g.Items, it)
			}
		}
		return g
	}
	tab := func(t *ribbon.Tab, groups ...ribbon.Group) *ribbon.Tab {
		for _, g := range groups {
			if len(g.Items) > 0 {
				t.Groups = append(t.Groups, g)
			}
		}
		return t
	}
	ids := func(prefix string, names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, prefix+n)
		}
		return out
	}
	var layouts []string
	for _, l := range Layouts {
		layouts = append(layouts, l.ID)
	}
	var themes []string
	for _, t := range templates.List {
		themes = append(themes, t.ID)
	}
	var tabs []*ribbon.Tab
	tabs = append(tabs, tab(&ribbon.Tab{ID: "home", Label: "Home", KeyTip: "H"},
		group("clipboard", "Clipboard", B(large(btn("home.paste", "V"))), B(btn("home.cut", "X")), B(btn("home.copy", "C"))),
		group("slides", "Slides", B(large(btn("home.newslide", "I"))), B(dropdown("home.newslidegallery", "Layouts", "E", ids("newslide.", layouts...))),
			B(dropdown("home.layout", "Layout", "L", ids("layout.", layouts...))), B(btn("home.duplicate", "D")), btn("home.deleteslide", "Y"),
			btn("home.section", "T")),
		group("font", "Font", append(thisRef.fontBoxes(), B(tog("home.bold", "1")), B(tog("home.italic", "2")), B(tog("home.underline", "3")),
			tog("home.strike", "4"), tog("home.subscript", "5"), tog("home.superscript", "6"),
			B(dropdown("home.color", "Font colour", "OC", edits.Colors)))...),
		group("paragraph", "Paragraph", B(tog("home.bullets", "U")), B(tog("home.numbering", "N")),
			B(tog("home.align.left", "AL")), B(tog("home.align.center", "AC")), B(tog("home.align.right", "AR")), tog("home.align.justify", "AJ")),
		group("drawing", "Drawing", B(dropdown("home.shapes", "Shapes", "SH", ids("shape.", edits.Shapes...))),
			B(btn("arrange.front", "F")), btn("arrange.forward", "W"), btn("arrange.backward", "B"), B(btn("arrange.back", "K")),
			B(dropdown("format.fill", "Shape Fill", "GF", append([]string{"format.fill.none"}, ids("format.fill.", colourIDs()...)...))),
			B(dropdown("format.outline", "Shape Outline", "GO", append([]string{"format.outline.none"}, ids("format.outline.", colourIDs()...)...))),
			dropdown("format.weight", "Outline Weight", "GW", ids("format.weight.", weightIDs()...))),
	))
	tabs = append(tabs, tab(&ribbon.Tab{ID: "insert", Label: "Insert", KeyTip: "N"},
		group("slides", "Slides", B(large(btn("home.newslide", "I")))),
		group("tables", "Tables", B(dropdown("insert.tables", "Table", "T", ids("table.", TableSizes...)))),
		group("images", "Images", B(large(btn("insert.picture", "P")))),
		group("illustrations", "Illustrations", B(dropdown("insert.shapes", "Shapes", "SH", ids("shape.", edits.Shapes...))),
			B(dropdown("insert.charts", "Chart", "CH", ids("chart.", edits.ChartTypes...))), B(btn("chart.editdata", "ED"))),
		group("text", "Text", B(large(btn("insert.textbox", "X")))),
		group("links", "Links", B(btn("insert.link", "K"))),
		group("tablelayout", "Table Layout", B(btn("table.insertrow", "RB")), btn("table.insertrowabove", "RA"),
			B(btn("table.insertcolumn", "CR")), B(btn("table.deleterow", "DR"))),
	))
	tabs = append(tabs, tab(&ribbon.Tab{ID: "design", Label: "Design", KeyTip: "G"},
		group("themes", "Themes", B(gallery("design.themes", "Themes", "H", ids("theme.", themes...)))),
		group("customise", "Customise", B(tog("design.size16x9", "S")), B(tog("design.size4x3", "Q"))),
	))
	tabs = append(tabs, tab(&ribbon.Tab{ID: "transitions", Label: "Transitions", KeyTip: "K"},
		group("transition", "Transition to This Slide", gallery("transitions.gallery", "Transitions", "T", ids("transition.", edits.Transitions...))),
		group("timing", "Timing", btn("transitions.applyall", "L")),
	))
	tabs = append(tabs, tab(&ribbon.Tab{ID: "animations", Label: "Animations", KeyTip: "A"},
		group("animation", "Animation", gallery("animations.gallery", "Animations", "S", ids("animate.", append([]string{"none"}, edits.Effects...)...))),
	))
	tabs = append(tabs, tab(&ribbon.Tab{ID: "slideshow", Label: "Slide Show", KeyTip: "S"},
		group("start", "Start Slide Show", B(large(btn("slideshow.frombeginning", "B"))), B(btn("slideshow.fromcurrent", "C"))),
		group("setup", "Set Up", B(btn("slideshow.setup", "S")), B(tog("slideshow.presenter", "V")), B(tog("slideshow.hide", "H"))),
	))
	tabs = append(tabs, tab(&ribbon.Tab{ID: "view", Label: "View", KeyTip: "W"},
		group("views", "Presentation Views", B(tog("view.normal", "L")), B(tog("view.sorter", "I"))),
		group("show", "Show", B(tog("view.notes", "N")), B(tog("view.preview", "P"))),
		group("window", "Window", B(btn("view.switchwindows", "SW")), tog("view.menubar", "MB")),
	))
	var out []*ribbon.Tab
	for _, t := range tabs {
		if len(t.Groups) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// Refresh says the commands' state may have changed.
func (thisRef *App) Refresh() { thisRef.Ribbon.Refresh() }
