// Package edits applies deckapi's editing commands to a deck through
// office-shared's slideedit (and its text core, docedit), the same code
// in the daemon and in the Go renderers' mirrors, so that a command
// applied to both, at the same place (the slide shown, the shapes
// selected, the text selection) of the same deck, leaves both alike
// (deckapi's model).
package edits

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/gif"  // pictures' sizes
	_ "image/jpeg" // pictures' sizes
	_ "image/png"  // pictures' sizes
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/attr"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/deckbundle"
	"github.com/codemodify/office-shared/media"
	"github.com/codemodify/office-shared/ops"
	"github.com/codemodify/office-shared/ops/deckops"
	render "github.com/codemodify/office-shared/render/slide"
	"github.com/codemodify/office-shared/ui/commands"
	"github.com/codemodify/office-shared/ui/docedit"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// Local are the registry's commands a renderer keeps to itself: the
// daemon's history undoes and redoes, Select all changes no deck, and
// the documents' commands a slide does not offer.
var Local = map[string]bool{"edit.undo": true, "edit.redo": true, "edit.selectall": true, "review.track": true,
	"review.markup": true, "insert.pagebreak": true, "insert.table": true,
	"style.Normal": true, "style.Heading 1": true, "style.Heading 2": true, "style.Heading 3": true}

// Text are the text's commands a slide offers (docedit's): they edit the
// text at the caret, or all of a selected shape's text.
var Text = append([]string{"home.bold", "home.italic", "home.underline", "home.strike", "home.subscript", "home.superscript",
	"home.highlight", "home.align.left", "home.align.center", "home.align.right", "home.align.justify", "home.bullets", "home.numbering"},
	Colors...)

// Colors are the font colour menu's commands (docedit's ColorCommands
// but its button, whose colour, the last one chosen, each editor keeps
// for itself): Automatic, then docedit's FontColors.
var Colors = func() []string {
	out := []string{"home.color.auto"}
	for _, c := range docedit.FontColors {
		out = append(out, "home.color."+c.ID)
	}
	return out
}()

// Options are how a deck's slides are laid out for editing.
func Options(d *deckbundle.Document) render.Options { return formats.SlideOptions(d) }

// Prepare makes a deck ready for editing as slideedit.New does: a deck
// with no slide gets a title slide. The daemon prepares every deck it
// opens, so a mirror's slideedit.New finds nothing to add.
func Prepare(d *deckbundle.Document) error {
	if len(d.Deck.Slides) == 0 {
		_, err := ops.Apply(d, &deckops.AddSlide{At: 0, Slide: "{#s1 layout=title}\n:::: slide\n# \n::::\n"})
		return err
	}
	return nil
}

// Editor is the daemon's editor of a deck.
func Editor(d *deckbundle.Document) (*slideedit.Editor, error) {
	if err := Prepare(d); err != nil {
		return nil, err
	}
	return slideedit.New(d, Options(d))
}

// Commands are an editor's runnable commands by ID (docedit's and
// slideedit's), for Apply, and what Apply remembers of the editor.
type Commands struct {
	byID map[string]*commands.Command
	// toggled: a mark was toggled at a caret, for the characters typed
	// next (docedit's pending marks).
	toggled bool
}

// For is the editor's commands by ID.
func For(e *slideedit.Editor) *Commands {
	out := &Commands{byID: map[string]*commands.Command{}}
	for _, c := range docedit.Commands(e.Text) {
		if !Local[c.ID] {
			out.byID[c.ID] = c
		}
	}
	for _, c := range slideedit.Commands(e) {
		out.byID[c.ID] = c
	}
	return out
}

// Get is a command by ID, nil when none.
func (thisRef *Commands) Get(id string) *commands.Command { return thisRef.byID[id] }

var textCommand = func() map[string]bool {
	m := map[string]bool{}
	for _, id := range Text {
		m[id] = true
	}
	return m
}()

// markCommands toggle a character mark (docedit's mark commands).
var markCommands = map[string]bool{"home.bold": true, "home.italic": true, "home.strike": true,
	"home.subscript": true, "home.superscript": true, "home.highlight": true}

// typed ends the typing step after characters typed with marks toggled
// at a caret. Workaround: docedit joins the next character to that step
// by undoing it and inserting the two again, which drops a mark toggled
// off (office-documents' handover, office-shared docedit's Type): a new
// selection, the same, starts a new step.
func (thisRef *Commands) typed(e *slideedit.Editor) {
	if thisRef.toggled {
		thisRef.toggled = false
		e.Text.Select(e.Text.Selection())
	}
}

// ErrUnknown is returned for a command neither deckapi nor the registry
// has.
var ErrUnknown = errors.New("no such editing command")

func selection(s deckapi.Selection) docedit.Selection {
	return docedit.Selection{Anchor: docedit.Pos{C: s.Anchor.C, At: s.Anchor.At}, Head: docedit.Pos{C: s.Head.C, At: s.Head.At}}
}

// PlaceOf is where the editor is, in deckapi's terms.
func PlaceOf(e *slideedit.Editor) deckapi.Place {
	p := deckapi.Place{Slide: e.Index(), Shapes: e.Selected(), Notes: e.InNotes()}
	p.Text = e.Editing() && !p.Notes
	if p.Text || p.Notes {
		s := e.Text.Selection()
		p.Selection = deckapi.Selection{Anchor: deckapi.Pos{C: s.Anchor.C, At: s.Anchor.At}, Head: deckapi.Pos{C: s.Head.C, At: s.Head.At}}
	}
	return p
}

// SlideBefore is the shown slide's text before a renderer hands its
// editor an event, for SlideMade.
func SlideBefore(e *slideedit.Editor) string {
	if e.Index() < 0 || e.Index() >= e.Count() {
		return ""
	}
	return deckops.SlideText(e.Slide())
}

// SlideMade is the Slide edit for a change a renderer's editor made
// itself while it handled an event: the text of the slide it was on
// (place, before the event), when that text is not what it was. A slide
// shown or laid out again says its content changed though the deck did
// not: nothing to send then; and the slide shown after the event (a
// thumbnail clicked) is not the one the place names, so its text is
// never sent for it (the owner, 2026-11-15: a click on a duplicated
// slide sent the duplicate's text for the original).
func SlideMade(e *slideedit.Editor, place deckapi.Place, before string) (deckapi.EditInput, bool) {
	slides := e.Doc.Deck.Slides
	if place.Slide < 0 || place.Slide >= len(slides) {
		return deckapi.EditInput{}, false
	}
	text := deckops.SlideText(slides[place.Slide])
	if text == before {
		return deckapi.EditInput{}, false
	}
	return deckapi.EditInput{Command: deckapi.CommandSlide, Text: text}, true
}

// same tells the editor is at a place already.
func same(e *slideedit.Editor, p deckapi.Place) bool {
	if e.Index() != p.Slide || !slices.Equal(e.Selected(), p.Shapes) || e.InNotes() != p.Notes || e.Editing() != (p.Text || p.Notes) {
		return false
	}
	return !(p.Text || p.Notes) || e.Text.Selection() == selection(p.Selection)
}

// Put puts the editor at a place, unless it is there already and the
// renderer did not put it anew (reselect): an unchanged place keeps what
// the editor remembers of it (the marks toggled at a caret for the next
// characters typed, the typing step).
func Put(e *slideedit.Editor, p deckapi.Place, reselect bool) {
	if !reselect && same(e, p) {
		return
	}
	e.Go(min(max(p.Slide, 0), e.Count()-1))
	n := 0
	if e.Result != nil {
		n = len(e.Result.Shapes)
	}
	var shapes []int
	for _, i := range p.Shapes {
		if i >= 0 && i < n {
			shapes = append(shapes, i)
		}
	}
	switch {
	case p.Notes:
		e.EditNotes()
		e.Text.Select(selection(p.Selection))
	case p.Text && len(shapes) == 1:
		e.EditText(shapes[0], 0, 0, false)
		e.Text.Select(selection(p.Selection))
	default:
		e.Select(shapes...)
	}
}

// do applies an operation as one undo step, the caret kept.
func do(e *slideedit.Editor, op ops.Op) error { return e.Text.Do(op, e.Text.Selection()) }

func batch(e *slideedit.Editor, list []ops.Op) error {
	switch len(list) {
	case 0:
		return nil
	case 1:
		return do(e, list[0])
	}
	return do(e, &ops.Batch{Ops: list})
}

// intoText puts the caret into the selected shape's text when it is not
// in a text (typing on a selected shape edits it, as PowerPoint does);
// false when there is no text to type into.
func intoText(e *slideedit.Editor) bool {
	if e.Editing() {
		return true
	}
	sel := e.Selected()
	if len(sel) != 1 || e.Result == nil || sel[0] >= len(e.Result.Shapes) || e.Result.Shapes[sel[0]].Shape.Body == nil {
		return false
	}
	e.EditText(sel[0], 0, 0, false)
	return e.Editing()
}

var errNoText = errors.New("select a text box or a placeholder first")

// Apply applies a command at the editor's place (Put first).
func Apply(e *slideedit.Editor, registry *Commands, in deckapi.EditInput) error {
	t := e.Text
	needText := func(f func() error) error {
		if !intoText(e) {
			return errNoText
		}
		return f()
	}
	switch in.Command {
	case deckapi.CommandType:
		err := needText(func() error { return t.Type(in.Text) })
		registry.typed(e)
		return err
	case deckapi.CommandPaste:
		err := needText(func() error { return Paste(t, in.Text) })
		registry.typed(e)
		return err
	case deckapi.CommandTab:
		return needText(func() error { return t.Type("\t") })
	case deckapi.CommandBackspace, deckapi.CommandDelete, deckapi.CommandCut, deckapi.CommandEnter, deckapi.CommandLineBreak:
		if !e.Editing() {
			if in.Command == deckapi.CommandBackspace || in.Command == deckapi.CommandDelete || in.Command == deckapi.CommandCut {
				return e.DeleteSelected()
			}
			return errNoText
		}
		switch in.Command {
		case deckapi.CommandBackspace:
			return t.Backspace()
		case deckapi.CommandDelete:
			return t.Delete()
		case deckapi.CommandCut:
			return t.DeleteSelection()
		case deckapi.CommandEnter:
			return t.Enter()
		}
		return t.LineBreak()
	case deckapi.CommandLink:
		if strings.TrimSpace(in.Text) == "" {
			return errors.New("a link needs an address")
		}
		return needText(func() error { return t.InsertLink(strings.TrimSpace(in.Text)) })
	case deckapi.CommandNudge:
		return e.MoveBy(in.X, in.Y)
	case deckapi.CommandShapes:
		return e.DeleteSelected()
	case deckapi.CommandMoveSlide:
		return e.MoveSlide(in.By)
	case deckapi.CommandNewSlide:
		return newSlide(e, in.Text)
	case deckapi.CommandLayout:
		if !e.Styles.Has(in.Text) {
			return fmt.Errorf("the deck has no layout %q", in.Text)
		}
		return do(e, &deckops.SetSlide{ID: e.Slide().ID(), Attrs: ops.Props{{Key: "layout", Value: ops.Str(in.Text)}}})
	case deckapi.CommandSection:
		var v *string
		if name := strings.TrimSpace(in.Text); name != "" {
			v = ops.Str(name)
		}
		return do(e, &deckops.SetSlide{ID: e.Slide().ID(), Attrs: ops.Props{{Key: "section", Value: v}}})
	case deckapi.CommandTransition, deckapi.CommandTransitionAll:
		v, err := transition(in.Text)
		if err != nil {
			return err
		}
		slides := []*deck.Slide{e.Slide()}
		if in.Command == deckapi.CommandTransitionAll {
			slides = e.Doc.Deck.Slides
		}
		var list []ops.Op
		for _, s := range slides {
			list = append(list, &deckops.SetSlide{ID: s.ID(), Attrs: ops.Props{{Key: "transition", Value: v}}})
		}
		return batch(e, list)
	case deckapi.CommandTheme:
		return theme(e, in.Text)
	case deckapi.CommandSize:
		size, ok := sizes[in.Text]
		if !ok {
			return fmt.Errorf("slide size %q: 16:9 or 4:3", in.Text)
		}
		return do(e, &ops.SetRule{Selector: "@page", Props: ops.Props{{Key: "size", Value: ops.Str(size)}}})
	case deckapi.CommandPicture:
		return picture(e, in)
	case deckapi.CommandShape:
		return shape(e, in.Text)
	case deckapi.CommandAnimate:
		return animate(e, in.Text)
	case deckapi.CommandGeometry:
		return geometry(e, in.Boxes)
	case deckapi.CommandSlide:
		return replaceSlide(e, in.Text)
	case deckapi.CommandTable:
		return table(e, in.Text)
	case deckapi.CommandNextCell:
		if !e.Editing() || !strings.Contains(e.Text.Caret().C, "/cell:") {
			return errors.New("put the caret in a table's cell first")
		}
		return t.NextCell(in.By < 0)
	case deckapi.CommandChart:
		e.StopEditing()
		return insertChart(e, in.Text)
	case deckapi.CommandChartData:
		e.StopEditing()
		return setChart(e, in.Text)
	case deckapi.CommandTableCells:
		e.StopEditing()
		return setTable(e, in.Text)
	case deckapi.CommandPasteSlides:
		e.StopEditing()
		return PasteSlides(e, in.Data)
	case deckapi.CommandPasteShapes:
		e.StopEditing()
		return PasteShapes(e, in.Data)
	case deckapi.CommandFont:
		if !e.CanFormatText() {
			return errNoText
		}
		if err := e.SetFontFamily(in.Text); err != nil {
			return fmt.Errorf("no font %q", in.Text)
		}
		return nil
	case deckapi.CommandFontSize:
		if !e.CanFormatText() {
			return errNoText
		}
		if err := e.SetFontSize(in.Text); err != nil {
			return fmt.Errorf("a font size is a number of points from 1 to 1638, not %q", in.Text)
		}
		return nil
	case deckapi.CommandFill, deckapi.CommandOutline, deckapi.CommandOutlineWidth:
		return formatShapes(e, in)
	}
	if in.Command == "home.newslide" {
		return newSlide(e, "")
	}
	if Local[in.Command] {
		return fmt.Errorf("%q: %w", in.Command, ErrUnknown)
	}
	c := registry.byID[in.Command]
	if c == nil || c.Run == nil {
		return fmt.Errorf("%q: %w", in.Command, ErrUnknown)
	}
	if textCommand[in.Command] {
		wasEditing := e.Editing()
		if !intoText(e) {
			return errNoText
		}
		if !wasEditing {
			t.SelectAll() // a selected shape: all its text
		} else if markCommands[in.Command] && t.Selection().Empty() {
			registry.toggled = true
		}
		c.Run()
		if !wasEditing {
			e.StopEditing()
		}
		return nil
	}
	if !c.IsEnabled() {
		return fmt.Errorf("%s is not available here", c.Label)
	}
	c.Run()
	return nil
}

// newSlide adds a slide of a layout (the shown slide's when none; after
// a title slide, title and content) after the shown one and shows it:
// slideedit's AddSlide, every slot of the layout written to type into.
func newSlide(e *slideedit.Editor, layout string) error {
	if layout != "" && !e.Styles.Has(layout) {
		return fmt.Errorf("the deck has no layout %q", layout)
	}
	return e.AddSlide(layout)
}

// Paste types text, its lines as paragraphs.
func Paste(t *docedit.Editor, text string) error {
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if i > 0 {
			if err := t.Enter(); err != nil {
				return err
			}
		}
		if line != "" {
			if err := t.Type(line); err != nil {
				return err
			}
		}
	}
	return nil
}

// Transitions are the transitions a slide may have (9.2; Morph waits for
// Q18).
var Transitions = []string{"none", "fade", "push", "wipe", "split", "reveal", "cover", "zoom"}

func transition(name string) (*string, error) {
	if name == "" || name == "none" {
		return nil, nil
	}
	if !slices.Contains(Transitions, name) {
		return nil, fmt.Errorf("no transition %q", name)
	}
	return ops.Str(name), nil
}

// Effects are the entrances Animate offers (9.6).
var Effects = []string{"appear", "fade", "fly-in", "zoom", "wipe"}

// sizes are the slide sizes Design offers.
var sizes = map[string]string{"16:9": "33.867cm 19.05cm", "4:3": "25.4cm 19.05cm"}

// SlideSize is "16:9", "4:3" or "" for a deck's size.
func SlideSize(st *deck.Styles) string {
	w, h := st.Size()
	switch r := w / h; {
	case r > 1.76 && r < 1.79:
		return "16:9"
	case r > 1.32 && r < 1.35:
		return "4:3"
	}
	return ""
}

// theme sets a deck's theme to a template's: its :root, body and layout
// rules (the slide size kept), one undo step.
func theme(e *slideedit.Editor, id string) error {
	sheet, err := templates.Styles(id)
	if err != nil {
		return err
	}
	var list []ops.Op
	for _, key := range sheet.Keys() {
		if key == "@page" {
			continue
		}
		decls, _ := sheet.Get(key)
		var props ops.Props
		for _, d := range decls {
			props = append(props, ops.Prop{Key: d.Property, Value: ops.Str(d.Value)})
		}
		if len(props) == 0 {
			continue
		}
		list = append(list, &ops.SetRule{Selector: key, Props: props})
	}
	return batch(e, list)
}

func newID(d *deckbundle.Document, prefix string) string { return d.Deck.NewID(prefix) }

func length(v float64) string {
	return attr.Quote(strconv.FormatFloat(float64(int(v*100+0.5))/100, 'f', -1, 64) + "pt")
}

// box adds a box's Djot on the shown slide, on top, and selects it.
func addBox(e *slideedit.Editor, id string, x, y, w, h float64, extra, body string, pre ...ops.Op) error {
	fence := ":::"
	for strings.Contains(body, fence) { // a div inside (an embed): a longer fence
		fence += ":"
	}
	text := fmt.Sprintf("{#%s x=%s y=%s w=%s h=%s%s}\n%s box\n%s\n%s\n", id, length(x), length(y), length(w), length(h), extra, fence, body, fence)
	add := &deckops.AddBox{Slide: e.Slide().ID(), At: len(e.Slide().Shapes), Box: text}
	if err := batch(e, append(pre, add)); err != nil {
		return err
	}
	for i, p := range e.Result.Shapes {
		if p.Shape.ID() == id {
			e.Select(i)
		}
	}
	return nil
}

// picture places a picture as a box on the shown slide, fitted into most
// of it at its proportions, centred.
func picture(e *slideedit.Editor, in deckapi.EditInput) error {
	if len(in.Data) == 0 {
		return errors.New("a picture needs its bytes")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(in.Data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return errors.New("the picture is not a PNG, JPEG or GIF this app reads")
	}
	existing := map[string][]byte{}
	for _, name := range e.Doc.Bundle.Names() {
		if strings.HasPrefix(name, "media/") {
			if data, err := e.Doc.Bundle.Bytes(name); err == nil {
				existing[name] = data
			}
		}
	}
	alt := strings.Map(func(r rune) rune {
		if r == '[' || r == ']' || r == '\\' || r < ' ' {
			return -1
		}
		return r
	}, strings.TrimSpace(in.Text))
	name, _, err := media.Name(in.Name, alt, in.Data, existing)
	if err != nil {
		return err
	}
	sw, sh := e.Size()
	w, h := float64(cfg.Width), float64(cfg.Height)
	scale := min(sw*0.6/w, sh*0.7/h)
	w, h = w*scale, h*scale
	return addBox(e, newID(e.Doc, "p"), (sw-w)/2, (sh-h)/2, w, h, "", "!["+alt+"]("+name+")",
		&ops.AddMedia{Bytes: in.Data, Original: in.Name, Alt: alt})
}

// Shapes are the shapes Insert > Shapes offers (Appendix B's presets).
var Shapes = []string{"rect", "rounded-rect", "ellipse", "triangle", "arrow", "chevron", "star", "callout"}

// shape adds a preset shape in the accent colour in the middle of the
// slide.
func shape(e *slideedit.Editor, preset string) error {
	if !slices.Contains(Shapes, preset) {
		return fmt.Errorf("no shape %q", preset)
	}
	sw, sh := e.Size()
	w, h := sw*0.25, sh*0.3
	extra := " shape=" + preset + ` style="background-color: var(--accent1); color: #ffffff"`
	return addBox(e, newID(e.Doc, "b"), (sw-w)/2, (sh-h)/2, w, h, extra, " ")
}

// animate sets the selected box's entrance on a click (none: its steps
// removed), one undo step: the slide's text replaced.
func animate(e *slideedit.Editor, effect string) error {
	sel := e.Selected()
	if len(sel) != 1 || e.Result == nil || sel[0] >= len(e.Result.Shapes) {
		return errors.New("select a shape to animate first")
	}
	id := e.Result.Shapes[sel[0]].Shape.ID()
	if id == "" {
		return errors.New("this shape can't be animated yet (placeholders follow their slide)")
	}
	if effect != "none" && !slices.Contains(Effects, effect) {
		return fmt.Errorf("no animation %q", effect)
	}
	s := e.Slide()
	copied := deck.Parse(deckops.SlideText(s))
	if len(copied.Slides) != 1 {
		return errors.New("the slide does not read back")
	}
	c := copied.Slides[0]
	var steps []deck.Step
	for _, st := range c.Steps {
		if st.On() != id {
			steps = append(steps, st)
		}
	}
	if effect != "none" {
		a, _, err := attr.Parse("{on="+id+" effect="+effect+" start=click}", false)
		if err != nil {
			return err
		}
		steps = append(steps, deck.Step{Attr: a})
	}
	c.Steps = steps
	keep := sel[0]
	if err := replaceSlide(e, deckops.SlideText(c)); err != nil {
		return err
	}
	if keep < len(e.Result.Shapes) {
		e.Select(keep)
	}
	return nil
}

// Animation is a shape's entrance effect on its slide ("" when none).
func Animation(s *deck.Slide, sh *deck.Shape) string {
	id := sh.ID()
	if id == "" {
		return ""
	}
	for _, st := range s.Steps {
		if st.On() == id && render.Entrance(st.Effect()) {
			return st.Effect()
		}
	}
	return ""
}

// geometry sets boxes' x, y, w, h and rotate (a drag ended), one undo
// step.
func geometry(e *slideedit.Editor, boxes []deckapi.Box) error {
	var list []ops.Op
	val := func(v string) *string {
		if v == "" {
			return nil
		}
		return ops.Str(v)
	}
	for _, b := range boxes {
		list = append(list, &deckops.SetBox{ID: b.Ref, Props: ops.Props{{Key: "x", Value: val(b.X)}, {Key: "y", Value: val(b.Y)},
			{Key: "w", Value: val(b.W)}, {Key: "h", Value: val(b.H)}, {Key: "rotate", Value: val(b.Rotate)}}})
	}
	return batch(e, list)
}

// replaceSlide sets the shown slide's Djot text, its id kept, one undo
// step.
func replaceSlide(e *slideedit.Editor, text string) error {
	s := e.Slide()
	copied := deck.Parse(text)
	if len(copied.Slides) != 1 || copied.Slides[0].ID() != s.ID() {
		return errors.New("the slide's text must be one slide of the same id")
	}
	at := e.Index()
	return batch(e, []ops.Op{&deckops.DeleteSlide{ID: s.ID()}, &deckops.AddSlide{At: at, Slide: text}})
}

// Hash is the hash of a deck's canonical text and styles (FNV-64a, hex),
// which the daemon and a mirror compare.
func Hash(d *deckbundle.Document) string {
	h := fnv.New64a()
	h.Write(d.Deck.Canonical())
	h.Write([]byte{0})
	if d.Styles != nil {
		h.Write(d.Styles.Bytes())
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Box is a box's geometry as its attributes hold it, for Geometry.
func Box(ref string, sh *deck.Shape) deckapi.Box {
	return deckapi.Box{Ref: ref, X: sh.Attr.Value("x"), Y: sh.Attr.Value("y"), W: sh.Attr.Value("w"), H: sh.Attr.Value("h"), Rotate: sh.Attr.Value("rotate")}
}

var errNoShape = errors.New("select a shape or a text box first")

// formatShapes sets the selected boxes' fill, outline colour or outline
// width (Format Shape), one undo step.
func formatShapes(e *slideedit.Editor, in deckapi.EditInput) error {
	if !e.CanFormatShapes() {
		return errNoShape
	}
	var err error
	switch in.Command {
	case deckapi.CommandFill:
		err = e.SetShapeFill(in.Text)
	case deckapi.CommandOutline:
		err = e.SetShapeOutline(in.Text)
	default:
		if err = e.SetShapeOutlineWidth(in.Text); err != nil {
			return fmt.Errorf("an outline width is a length from 0 to 100 points, not %q", in.Text)
		}
	}
	if err != nil {
		return fmt.Errorf("%q is not a colour (#rrggbb, a theme colour or none)", in.Text)
	}
	return nil
}
