package edits

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/deckbundle"
	_ "github.com/codemodify/office-shared/fonts/fontstest"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// pair is a daemon's editor and a mirror's, of the same deck's bytes.
type pair struct {
	t              *testing.T
	daemon, mirror *slideedit.Editor
	dreg, mreg     *Commands
}

func newPair(t *testing.T, d *deckbundle.Document) *pair {
	t.Helper()
	de, err := Editor(d)
	if err != nil {
		t.Fatal(err)
	}
	data, err := formats.Bundle(d)
	if err != nil {
		t.Fatal(err)
	}
	md, err := formats.FromBundle(data)
	if err != nil {
		t.Fatal(err)
	}
	me, err := slideedit.New(md, Options(md))
	if err != nil {
		t.Fatal(err)
	}
	p := &pair{t: t, daemon: de, mirror: me, dreg: For(de), mreg: For(me)}
	p.same("opened")
	return p
}

func (thisRef *pair) same(what string) {
	thisRef.t.Helper()
	if a, b := Hash(thisRef.daemon.Doc), Hash(thisRef.mirror.Doc); a != b {
		thisRef.t.Fatalf("%s: the daemon's and the mirror's decks differ:\n%s\n----\n%s", what, thisRef.daemon.Doc.Deck.Canonical(), thisRef.mirror.Doc.Deck.Canonical())
	}
}

// do applies a command in the mirror at its place, then in the daemon
// put at the same place, as the service does.
func (thisRef *pair) do(in deckapi.EditInput) error {
	thisRef.t.Helper()
	in.Place = PlaceOf(thisRef.mirror)
	if err := Apply(thisRef.mirror, thisRef.mreg, in); err != nil {
		return err
	}
	Put(thisRef.daemon, in.Place, in.Reselect)
	if err := Apply(thisRef.daemon, thisRef.dreg, in); err != nil {
		thisRef.t.Fatalf("%s: the mirror applied it, the daemon refused: %v", in.Command, err)
	}
	thisRef.same(in.Command)
	return nil
}

func (thisRef *pair) must(in deckapi.EditInput) {
	thisRef.t.Helper()
	if err := thisRef.do(in); err != nil {
		thisRef.t.Fatalf("%s: %v", in.Command, err)
	}
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestCommandsKeepBothAlike(t *testing.T) {
	d, err := templates.New("harbour")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	// the title: typed into, made bold, a word grouped
	m.Go(0)
	m.Select(0)
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "Q"})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "3"})
	p.must(deckapi.EditInput{Command: deckapi.CommandEnter})
	p.must(deckapi.EditInput{Command: deckapi.CommandBackspace})
	p.must(deckapi.EditInput{Command: "home.bold"})
	m.StopEditing()
	m.Select(1)
	p.must(deckapi.EditInput{Command: "home.italic", Reselect: true})
	// slides
	p.must(deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: "title-only"})
	if m.Index() != 1 || m.Slide().Layout() != "title-only" {
		t.Fatalf("new slide: at %d, layout %q", m.Index(), m.Slide().Layout())
	}
	p.must(deckapi.EditInput{Command: "home.duplicate"})
	p.must(deckapi.EditInput{Command: deckapi.CommandMoveSlide, By: -1})
	p.must(deckapi.EditInput{Command: deckapi.CommandLayout, Text: "two-content"})
	p.must(deckapi.EditInput{Command: deckapi.CommandSection, Text: "Results"})
	p.must(deckapi.EditInput{Command: deckapi.CommandTransition, Text: "fade"})
	p.must(deckapi.EditInput{Command: deckapi.CommandTransitionAll, Text: "push"})
	p.must(deckapi.EditInput{Command: "slideshow.hide"})
	// boxes
	p.must(deckapi.EditInput{Command: "insert.textbox"})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "a note"})
	m.StopEditing()
	p.must(deckapi.EditInput{Command: deckapi.CommandNudge, X: 6, Y: -6, Reselect: true})
	p.must(deckapi.EditInput{Command: deckapi.CommandAnimate, Text: "fade"})
	if len(m.Slide().Steps) != 1 {
		t.Fatalf("animate: %d steps", len(m.Slide().Steps))
	}
	p.must(deckapi.EditInput{Command: "arrange.back"})
	p.must(deckapi.EditInput{Command: deckapi.CommandShape, Text: "ellipse"})
	p.must(deckapi.EditInput{Command: deckapi.CommandPicture, Data: pngBytes(40, 20), Name: "chart.png", Text: "A chart"})
	sel := m.Selected()
	if len(sel) != 1 {
		t.Fatal("the picture is not selected")
	}
	ref := m.Ref(sel[0])
	_ = m.MoveBy(10, 10) // a drag the canvas made: its geometry sent
	p.must(deckapi.EditInput{Command: deckapi.CommandGeometry, Boxes: []deckapi.Box{Box(ref, m.Result.Shapes[sel[0]].Shape)}})
	p.must(deckapi.EditInput{Command: deckapi.CommandShapes})
	// notes
	m.EditNotes()
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "Mention the date.", Reselect: true})
	// the deck
	p.must(deckapi.EditInput{Command: deckapi.CommandTheme, Text: "slate"})
	if templates.Of(m.Doc.Styles) != "slate" {
		t.Fatalf("the theme is %q", templates.Of(m.Doc.Styles))
	}
	p.must(deckapi.EditInput{Command: deckapi.CommandSize, Text: "4:3"})
	if SlideSize(m.Doc.DeckStyles()) != "4:3" {
		t.Fatal("not 4:3")
	}
	text := strings.Replace(string(m.Doc.Deck.Canonical()), "Mention the date.", "Mention it.", 1)
	_ = text
	// a whole slide's text
	s := m.Slide()
	p.must(deckapi.EditInput{Command: deckapi.CommandSlide, Text: "{#" + s.ID() + " layout=title}\n:::: slide\n# Replaced\n::::\n", Reselect: true})
	if m.Slide().Title() != "Replaced" {
		t.Fatalf("slide: %q", m.Slide().Title())
	}
	// the daemon undoes all of it
	for p.daemon.Text.CanUndo() {
		if err := p.daemon.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	orig, _ := templates.New("harbour")
	if Hash(p.daemon.Doc) != Hash(orig) {
		t.Fatalf("undone, the deck is not the theme's:\n%s", p.daemon.Doc.Deck.Canonical())
	}
}

// TestLayingOutLeavesTheDeck: showing a slide and its notes for editing
// changes nothing in the deck (office-shared lays out deckbundle's
// stand-in for missing notes): the canonical text as it is.
func TestLayingOutLeavesTheDeck(t *testing.T) {
	d, err := templates.New("harbour")
	if err != nil {
		t.Fatal(err)
	}
	before := string(d.Deck.Canonical())
	e, err := Editor(d)
	if err != nil {
		t.Fatal(err)
	}
	for i := range d.Deck.Slides {
		e.Go(i)
	}
	if after := string(d.Deck.Canonical()); after != before {
		t.Fatalf("laying out changed the deck:\n%s", after)
	}
	// the caret put in a slide's missing notes makes nothing
	e.Go(1)
	hash := Hash(d)
	e.EditNotes()
	e.StopEditing()
	if d.Deck.Slides[1].Notes != nil {
		t.Fatal("the caret in the notes made them")
	}
	if Hash(d) != hash {
		t.Fatal("the caret in the notes changed the hash")
	}
}

// TestUndoneNotesGone: notes typed into a slide that had none, then
// undone, are gone again (office-shared's History drops the notes its
// first step made): the hash and the file as before (formats.Tidy gone).
func TestUndoneNotesGone(t *testing.T) {
	d, err := formats.Blank()
	if err != nil {
		t.Fatal(err)
	}
	before := Hash(d)
	e, err := Editor(d)
	if err != nil {
		t.Fatal(err)
	}
	reg := For(e)
	e.EditNotes()
	if err := Apply(e, reg, deckapi.EditInput{Command: deckapi.CommandType, Text: "x"}); err != nil {
		t.Fatal(err)
	}
	for e.Text.CanUndo() {
		if err := e.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if e.Slide().Notes != nil {
		t.Fatal("undo left the notes the typing made")
	}
	if Hash(d) != before {
		t.Fatalf("undone notes changed the hash:\n%s", d.Deck.Canonical())
	}
	data, err := formats.Bundle(d)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("notes")) {
		t.Fatal("empty notes written")
	}
}

// TestNewSlideAndTextBox: Ctrl+M after a title slide is title and
// content, its title and body typed into in both editors; a two-content
// slide's left and right slots typed into; an empty text box typed into
// (office-shared 14f319e, e6f3235: the app's workarounds dropped).
func TestNewSlideAndTextBox(t *testing.T) {
	d, err := formats.Blank()
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	p.must(deckapi.EditInput{Command: deckapi.CommandNewSlide})
	if m.Index() != 1 || m.Slide().Layout() != "title-content" {
		t.Fatalf("Ctrl+M after a title slide: at %d, %q", m.Index(), m.Slide().Layout())
	}
	for i, text := range []string{"Costs", "Rent flat"} {
		m.StopEditing()
		m.Select(i)
		p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: text})
	}
	p.must(deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: "two-content"})
	n := len(m.Result.Shapes)
	for i := 1; i < n; i++ {
		m.StopEditing()
		m.Select(i)
		p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "side " + string(rune('A'+i))})
	}
	m.StopEditing()
	p.must(deckapi.EditInput{Command: "insert.textbox"})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "a note"})
	text := string(p.daemon.Doc.Deck.Canonical())
	for _, want := range []string{"## Costs", "Rent flat", "side B", "side C", "a note"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q not in\n%s", want, text)
		}
	}
}

// TestShapeTyping: a shape just added by Insert > Shapes (its box holds
// no text) is typed into in both editors, as the GUI, the TUI and the WUI
// all send it (CommandShape, then CommandType); Enter after typing makes
// a second paragraph; a paste of two lines into a fresh shape too.
func TestShapeTyping(t *testing.T) {
	d, err := formats.Blank()
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	shapeText := func(e *slideedit.Editor) string {
		sel := e.Selected()
		if len(sel) != 1 || sel[0] >= len(e.Result.Shapes) || e.Result.Shapes[sel[0]].Shape.Body == nil {
			return "<no shape selected>"
		}
		return e.Result.Shapes[sel[0]].Shape.Body.PlainText()
	}
	for _, preset := range Shapes {
		m.StopEditing()
		p.must(deckapi.EditInput{Command: deckapi.CommandShape, Text: preset})
		p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "in " + preset})
		p.same(preset)
		if got := shapeText(m); got != "in "+preset {
			t.Fatalf("%s: the shape holds %q", preset, got)
		}
	}
	m.StopEditing()
	p.must(deckapi.EditInput{Command: deckapi.CommandShape, Text: "star"})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "first"})
	p.must(deckapi.EditInput{Command: deckapi.CommandEnter})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "second"})
	p.same("enter")
	if got := shapeText(m); got != "first\nsecond" {
		t.Fatalf("after Enter the shape holds %q", got)
	}
	m.StopEditing()
	p.must(deckapi.EditInput{Command: deckapi.CommandShape, Text: "callout"})
	p.must(deckapi.EditInput{Command: deckapi.CommandPaste, Text: "one\ntwo"})
	p.same("paste")
	if got := shapeText(m); got != "one\ntwo" {
		t.Fatalf("after a paste the shape holds %q", got)
	}
	text := string(p.daemon.Doc.Deck.Canonical())
	for _, want := range []string{"shape=ellipse", "in ellipse", "in callout", "second", "one", "two"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q not in\n%s", want, text)
		}
	}
}

func TestView(t *testing.T) {
	d, err := templates.New("plain")
	if err != nil {
		t.Fatal(err)
	}
	v, err := View(d, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Slides) != 4 || v.Slide != 2 || len(v.Shapes) != 3 || v.Theme != "plain" || v.SlideSize != "16:9" {
		t.Fatalf("%+v", v)
	}
	if v.Shapes[0].Text.C != "slide:s3/slot:title" || len(v.Shapes[0].Text.Blocks) != 1 || v.Shapes[0].Text.Blocks[0].Runs[0].Text != "Before and after" {
		t.Fatalf("title: %+v", v.Shapes[0])
	}
	if v.Shapes[1].Text.Blocks[0].List != "bullet" {
		t.Fatalf("left: %+v", v.Shapes[1].Text)
	}
	v, _ = View(d, 0)
	if v.Notes.C != "slide:s1/notes" || len(v.Notes.Blocks) != 1 || NotesText(d.Deck.Slides[0]) == "" {
		t.Fatalf("notes: %+v", v.Notes)
	}
}
