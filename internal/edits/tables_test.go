package edits

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/templates"
)

// TestTables: Insert > Table makes a box holding a table, the caret in its
// first cell; typing, Tab to the next cell, Tab past the last making a
// row, a column added, a row deleted, in the daemon's and the mirror's
// decks alike; a bad size refused.
func TestTables(t *testing.T) {
	d, err := templates.New("harbour")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	m.Go(1)
	p.must(deckapi.EditInput{Command: deckapi.CommandTable, Text: "2x3", Reselect: true})
	if !m.Editing() || !strings.HasSuffix(m.Text.Caret().C, "/cell:0:0") {
		t.Fatalf("the caret after Insert > Table: %v", m.Text.Caret())
	}
	for i, word := range []string{"Item", "Q1", "Q2", "Rent", "1,200"} {
		if i > 0 {
			p.must(deckapi.EditInput{Command: deckapi.CommandNextCell})
		}
		p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: word})
	}
	p.must(deckapi.EditInput{Command: deckapi.CommandNextCell})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "1,300"})
	p.must(deckapi.EditInput{Command: deckapi.CommandNextCell}) // past the last: a row
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "Travel"})
	p.must(deckapi.EditInput{Command: deckapi.CommandNextCell, By: -1})
	if !strings.HasSuffix(m.Text.Caret().C, "/cell:1:2") {
		t.Fatalf("Shift+Tab: %v", m.Text.Caret())
	}
	text := string(m.Doc.Deck.Canonical())
	for _, want := range []string{"| Item | Q1 | Q2 |", "| Rent | 1,200 | 1,300 |", "| Travel |"} {
		if !strings.Contains(text, want) {
			t.Fatalf("no %q in\n%s", want, text)
		}
	}
	p.must(deckapi.EditInput{Command: "table.insertcolumn"})
	p.must(deckapi.EditInput{Command: "table.deleterow"})
	text = string(m.Doc.Deck.Canonical())
	if !strings.Contains(text, "| Item | Q1 | Q2 | |") || strings.Contains(text, "Rent") {
		t.Fatalf("a column added, the row deleted:\n%s", text)
	}
	if dir := os.Getenv("OFFICE_PRESENT_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "slide-table.png"))
		if err == nil {
			_, _, _ = formats.Picture(m.Doc, m.Slide(), "png", 1280, f)
			f.Close()
		}
	}
	m.StopEditing()
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandTable, Text: "0x9"}); err == nil {
		t.Fatal("a 0 x 9 table made")
	}
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandNextCell}); err == nil {
		t.Fatal("Next cell outside a table")
	}
}
