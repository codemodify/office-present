package edits

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/templates"
)

// TestCopyPasteShapes: a shape, a picture and a placeholder copied; pasted
// on the same slide (offset, again further), on another slide (in place)
// and into another deck (the picture carried); every id new, the pasted
// shapes selected, one undo step, the daemon's and the mirror's decks
// alike; the shapes drawn as PNG and SVG cut to them.
func TestCopyPasteShapes(t *testing.T) {
	d, err := templates.New("harbour")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	m.Go(0)
	m.Select(0)
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "Quarterly"})
	m.StopEditing()
	p.must(deckapi.EditInput{Command: deckapi.CommandShape, Text: "star", Reselect: true})
	star := m.Selected()
	p.must(deckapi.EditInput{Command: deckapi.CommandPicture, Data: pngBytes(40, 20), Name: "chart.png", Text: "A chart"})
	pic := m.Selected()
	m.Select(0, star[0], pic[0]) // the title placeholder, the star, the picture
	clip, err := CopyShapes(m)
	if err != nil || clip == nil || len(clip.Boxes) != 3 || len(clip.Media) != 1 {
		t.Fatalf("copied %+v, %v", clip, err)
	}
	if !strings.Contains(clip.Boxes[0], "::: box") || !strings.Contains(clip.Boxes[0], "Quarterly") {
		t.Fatalf("the title as a box: %q", clip.Boxes[0])
	}
	data := clip.Encode()
	before := len(m.Slide().Shapes)
	p.must(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: data, Reselect: true})
	if got := len(m.Slide().Shapes); got != before+3 {
		t.Fatalf("pasted: %d shapes, want %d", got, before+3)
	}
	if len(m.Selected()) != 3 {
		t.Fatalf("selected after the paste: %v", m.Selected())
	}
	ids := map[string]bool{}
	for _, sh := range m.Slide().Shapes {
		if id := sh.ID(); id != "" {
			if ids[id] {
				t.Fatalf("id %s twice", id)
			}
			ids[id] = true
		}
	}
	first := m.Result.Shapes[m.Selected()[0]].Rect
	orig := m.Result.Shapes[0].Rect
	if first.X-orig.X < 11 || first.Y-orig.Y < 11 {
		t.Fatalf("pasted on its own slide at %v, the original at %v: not moved down and right", first, orig)
	}
	p.must(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: data, Reselect: true})
	second := m.Result.Shapes[m.Selected()[0]].Rect
	if second.X-first.X < 11 {
		t.Fatalf("a second paste at %v, the first at %v", second, first)
	}
	// one undo step a paste
	if err := p.daemon.Undo(); err != nil {
		t.Fatal(err)
	}
	if err := m.Undo(); err != nil {
		t.Fatal(err)
	}
	p.same("undo")
	if got := len(m.Slide().Shapes); got != before+3 {
		t.Fatalf("after undo: %d shapes, want %d", got, before+3)
	}
	// another slide: in place
	p.must(deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: "blank"})
	p.must(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: data, Reselect: true})
	if got := m.Result.Shapes[m.Selected()[0]].Rect; got.X-orig.X > 0.5 || got.Y-orig.Y > 0.5 {
		t.Fatalf("pasted on another slide at %v, the original at %v", got, orig)
	}
	// another deck: the picture comes with the shapes
	other, err := templates.New("paper")
	if err != nil {
		t.Fatal(err)
	}
	q := newPair(t, other)
	q.mirror.Go(0)
	q.must(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: data, Reselect: true})
	text := string(q.mirror.Doc.Deck.Canonical())
	var name string
	for n := range clip.Media {
		name = n
	}
	if !strings.Contains(text, "]("+name+")") || !q.mirror.Doc.Bundle.Has(name) || !q.daemon.Doc.Bundle.Has(name) {
		t.Fatalf("the picture did not come along (%s):\n%s", name, text)
	}
	// pictures for other programs
	m.Go(0)
	m.Select(star[0], pic[0])
	shot, err := ShapesPicture(m, "png")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() < 20 || b.Dx() > 2000 {
		t.Fatalf("the picture is %v", b)
	}
	if dir := os.Getenv("OFFICE_PRESENT_SHOTS"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "shapes-copied.png"), shot, 0o644)
	}
	m.Select(star[0])
	shot, err = ShapesPicture(m, "png")
	if err != nil {
		t.Fatal(err)
	}
	if img, err = png.Decode(bytes.NewReader(shot)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("the star's picture's corner is not transparent") // a star leaves its box's corners empty
	}
	if _, _, _, a := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA(); a == 0 {
		t.Fatal("the star's middle is transparent")
	}
	m.Select(star[0], pic[0])
	svgData, err := ShapesPicture(m, "svg")
	if err != nil || !bytes.Contains(svgData, []byte("<svg")) {
		t.Fatalf("svg: %v %.80s", err, svgData)
	}
	// nothing selected, or a caret in a text: no shapes to copy
	m.Select()
	if c, _ := CopyShapes(m); c != nil {
		t.Fatal("copied with nothing selected")
	}
	if _, err := DecodeClip([]byte("text")); err == nil {
		t.Fatal("text read as shapes")
	}
}

// TestCopyPasteSlides: two slides (one with an animated box, a picture and
// a chart) copied and pasted after the shown one, every id new, the
// animation following its box, the pictures and the workbook along; into
// another deck too; one undo step.
func TestCopyPasteSlides(t *testing.T) {
	d, err := templates.New("harbour")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	m.Go(1)
	p.must(deckapi.EditInput{Command: deckapi.CommandShape, Text: "star", Reselect: true})
	p.must(deckapi.EditInput{Command: deckapi.CommandAnimate, Text: "fade"})
	p.must(deckapi.EditInput{Command: deckapi.CommandPicture, Data: pngBytes(30, 20), Name: "logo.png", Text: "Logo"})
	p.must(deckapi.EditInput{Command: deckapi.CommandChart, Text: "bar"})
	clip, err := CopySlides(m, 1, 2)
	if err != nil || clip == nil || len(clip.Slides) != 2 || len(clip.Media) != 2 || len(clip.Parts) != 2 {
		t.Fatalf("copied %v slides, %v media, %v part files: %v", len(clip.Slides), len(clip.Media), len(clip.Parts), err)
	}
	count := m.Count()
	m.Go(3)
	p.must(deckapi.EditInput{Command: deckapi.CommandPasteSlides, Data: clip.Encode(), Reselect: true})
	if m.Count() != count+2 || m.Index() != 4 {
		t.Fatalf("after the paste: %d slides, showing %d", m.Count(), m.Index()+1)
	}
	pasted := m.Doc.Deck.Slides[4]
	ids := map[string]bool{}
	for _, s := range m.Doc.Deck.Slides {
		if ids[s.ID()] {
			t.Fatalf("slide id %s twice", s.ID())
		}
		ids[s.ID()] = true
	}
	if len(pasted.Steps) != 1 {
		t.Fatalf("the animation did not come: %d steps", len(pasted.Steps))
	}
	if sh, _ := pasted.Find(pasted.Steps[0].On()); sh == nil {
		t.Fatalf("the animation points at %q, not on its slide", pasted.Steps[0].On())
	}
	if orig := m.Doc.Deck.Slides[1]; orig.Steps[0].On() == pasted.Steps[0].On() {
		t.Fatal("the pasted box kept the original's id")
	}
	if err := p.daemon.Undo(); err != nil {
		t.Fatal(err)
	}
	if err := m.Undo(); err != nil {
		t.Fatal(err)
	}
	p.same("undo")
	if m.Count() != count {
		t.Fatalf("undo left %d slides", m.Count())
	}
	other, _ := templates.New("paper")
	q := newPair(t, other)
	q.must(deckapi.EditInput{Command: deckapi.CommandPasteSlides, Data: clip.Encode(), Reselect: true})
	text := string(q.mirror.Doc.Deck.Canonical())
	src := embedSrc(text)
	if src == "" || !q.mirror.Doc.Bundle.Has(src+"/sheets/data.grid") || !q.daemon.Doc.Bundle.Has(src+"/sheets/data.grid") {
		t.Fatalf("the chart's workbook did not come along (%q)", src)
	}
	read := false
	for _, sh := range q.mirror.Doc.Deck.Slides[1].Shapes {
		if _, ok := ChartOf(q.mirror.Doc.Bundle, sh); ok {
			read = true
		}
	}
	if !read {
		t.Fatal("the pasted chart does not read")
	}
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: clip.Encode()}); err == nil {
		t.Fatal("slides pasted as shapes")
	}
}
