package edits

import (
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/templates"
)

// TestFormatShapeAndFonts: Format Shape (fill, outline, weight) and the
// font boxes and colour menu, applied by a mirror and the daemon alike
// at the same place, shown in the View, undone exactly.
func TestFormatShapeAndFonts(t *testing.T) {
	d, err := templates.New("plain")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	before := string(p.daemon.Doc.Deck.Canonical())
	p.must(deckapi.EditInput{Command: "insert.textbox"})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "Hello"})
	p.mirror.StopEditing()
	p.must(deckapi.EditInput{Command: deckapi.CommandFill, Text: "var(--accent2)", Reselect: true})
	p.must(deckapi.EditInput{Command: deckapi.CommandOutline, Text: "#c00000"})
	p.must(deckapi.EditInput{Command: deckapi.CommandOutlineWidth, Text: "3pt"})
	p.must(deckapi.EditInput{Command: deckapi.CommandFont, Text: "serif"})
	p.must(deckapi.EditInput{Command: deckapi.CommandFontSize, Text: "40"})
	p.must(deckapi.EditInput{Command: "home.color.blue"})
	text := string(p.daemon.Doc.Deck.Canonical())
	for _, s := range []string{"fill: var(--accent2)", "stroke: 3pt solid #c00000", "font-family: serif", "font-size: 40pt", "color: #0070c0"} {
		if !strings.Contains(text, s) {
			t.Fatalf("no %q:\n%s", s, text)
		}
	}
	if p.mirror.Editing() || len(p.mirror.Selected()) != 1 {
		t.Fatal("the shape is not selected after the font commands")
	}
	v, err := View(p.daemon.Doc, p.daemon.Index())
	if err != nil {
		t.Fatal(err)
	}
	sh := v.Shapes[p.mirror.Selected()[0]]
	if sh.Fill != "var(--accent2)" || sh.Outline != "3pt solid #c00000" {
		t.Fatalf("view: fill %q outline %q", sh.Fill, sh.Outline)
	}
	run := sh.Text.Blocks[0].Runs[0]
	if run.Font != "serif" || run.Size != "40" || run.Color != "#0070c0" || sh.Text.Blocks[0].Size == "" {
		t.Fatalf("view run %+v block %+v", run, sh.Text.Blocks[0])
	}
	// a slot: no fill (its layout's look), refused alike
	p.mirror.Select(0)
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandFill, Text: "#ff0000", Reselect: true}); err == nil {
		t.Fatal("a slot was filled")
	}
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandOutline, Text: "not a colour"}); err == nil {
		t.Fatal("a bad colour was taken")
	}
	// undo, step by step, in both: back to the deck as it was
	for p.daemon.Text.CanUndo() {
		if err := p.daemon.Undo(); err != nil {
			t.Fatal(err)
		}
		if err := p.mirror.Undo(); err != nil {
			t.Fatal(err)
		}
		p.same("undo")
	}
	if string(p.daemon.Doc.Deck.Canonical()) != before {
		t.Fatal("undone, the deck differs")
	}
	// the notes' text and the title's, in the view
	v, _ = View(p.daemon.Doc, 0)
	if b := v.Shapes[0].Text.Blocks; len(b) == 0 || b[0].Size == "" || b[0].Font == "" || b[0].Color == "" {
		t.Fatalf("title blocks %+v", b)
	}
}
