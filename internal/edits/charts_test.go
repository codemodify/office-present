package edits

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/templates"
)

func embedSrc(text string) string {
	_, rest, _ := strings.Cut(text, `{src="`)
	src, _, _ := strings.Cut(rest, `"`)
	return src
}

// TestCharts: Insert > Chart (each type) adds a box embedding a workbook
// part with sample data and its picture, drawn live; the data, the title
// and the type set again write another part and point the embed at it,
// undo points it back; both editors alike, both bundles holding the
// parts; the deck saved and read back keeps them.
func TestCharts(t *testing.T) {
	d, err := templates.New("plain")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	m.Go(1)
	for _, kind := range ChartTypes {
		p.must(deckapi.EditInput{Command: deckapi.CommandChart, Text: kind, Reselect: true})
		sel := m.Selected()
		if len(sel) != 1 {
			t.Fatalf("%s: not selected", kind)
		}
		data, ok := ChartOf(m.Doc.Bundle, m.Result.Shapes[sel[0]].Shape)
		if !ok || data.Type != kind || len(data.Rows) != 5 || data.Rows[0][1] != "Series 1" || data.Rows[1][1] != "4.3" {
			t.Fatalf("%s: read back %+v %v", kind, data, ok)
		}
		if kind != "pie" {
			p.must(deckapi.EditInput{Command: deckapi.CommandShapes})
		}
	}
	text := string(m.Doc.Deck.Canonical())
	src := embedSrc(text)
	if src == "" || !m.Doc.Bundle.Has(src+"/sheets/data.grid") || !p.daemon.Doc.Bundle.Has(src+"/sheets/data.grid") {
		t.Fatalf("no part %q:\n%s", src, text)
	}
	if !strings.Contains(text, "![Chart](media/") {
		t.Fatalf("no fallback picture:\n%s", text)
	}
	// the data set again
	data, _ := ChartOf(m.Doc.Bundle, m.Result.Shapes[m.Selected()[0]].Shape)
	data.Type, data.Title = "column", "Costs by quarter"
	data.Rows = [][]string{{"", "Rent", "Travel"}, {"Q1", "1,200", "310.5"}, {"Q2", "1200", "0"}, {"2026", "900", ""}}
	in, _ := json.Marshal(data)
	p.must(deckapi.EditInput{Command: deckapi.CommandChartData, Text: string(in)})
	text = string(m.Doc.Deck.Canonical())
	src2 := embedSrc(text)
	if src2 == src || !m.Doc.Bundle.Has(src2+"/sheets/data.grid") {
		t.Fatalf("the data's part: %q after %q", src2, src)
	}
	got, ok := ChartOf(m.Doc.Bundle, m.Result.Shapes[m.Selected()[0]].Shape)
	if !ok || got.Type != "column" || got.Title != "Costs by quarter" || got.Rows[1][1] != "1200" || got.Rows[3][0] != "2026" || got.Rows[3][2] != "" {
		t.Fatalf("read back %+v", got)
	}
	if dir := os.Getenv("OFFICE_PRESENT_SHOTS"); dir != "" {
		if f, err := os.Create(filepath.Join(dir, "slide-chart.png")); err == nil {
			_, _, _ = formats.Picture(m.Doc, m.Slide(), "png", 1280, f)
			f.Close()
		}
	}
	// a bad value refused
	bad := data
	bad.Rows = [][]string{{"", "A"}, {"x", "lots"}}
	in, _ = json.Marshal(bad)
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandChartData, Text: string(in)}); err == nil {
		t.Fatal("a value that is no number taken")
	}
	// undo: the embed back on the first part
	if err := p.daemon.Undo(); err != nil {
		t.Fatal(err)
	}
	if err := m.Undo(); err != nil {
		t.Fatal(err)
	}
	p.same("undo")
	if got := embedSrc(string(m.Doc.Deck.Canonical())); got != src {
		t.Fatalf("after undo the embed shows %q, want %q", got, src)
	}
	// saved and read back
	saved, err := formats.Bundle(m.Doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := formats.FromBundle(saved)
	if err != nil {
		t.Fatal(err)
	}
	if !back.Bundle.Has(src + "/sheets/data.grid") {
		t.Fatal("the part was not saved")
	}
	// PowerPoint's and OpenDocument's files: written, what they lose said
	for _, format := range []string{"pptx", "odp", "pdf"} {
		var out bytes.Buffer
		if format == "pdf" {
			if _, err := formats.WritePDF(m.Doc, &out, formats.PDFOptions{}); err != nil {
				t.Fatalf("pdf: %v", err)
			}
			continue
		}
		if err := formats.Write(m.Doc, format, &out); err != nil || out.Len() == 0 {
			t.Fatalf("%s: %v", format, err)
		}
		t.Logf("%s loses: %q", format, formats.Lost(m.Doc, format))
	}
}

// TestTableCells: the page's table dialog sets every cell, a row and a
// column more; a cell left as it was keeps its marks.
func TestTableCells(t *testing.T) {
	d, err := templates.New("plain")
	if err != nil {
		t.Fatal(err)
	}
	p := newPair(t, d)
	m := p.mirror
	m.Go(1)
	p.must(deckapi.EditInput{Command: deckapi.CommandTable, Text: "2x2", Reselect: true})
	p.must(deckapi.EditInput{Command: deckapi.CommandType, Text: "Item"})
	p.must(deckapi.EditInput{Command: "home.bold"}) // at a caret: next characters
	m.Text.SelectAll()
	p.must(deckapi.EditInput{Command: "home.bold", Reselect: true})
	m.StopEditing()
	sh := m.Result.Shapes[m.Selected()[0]].Shape
	if got := TableOf(sh); len(got) != 2 || got[0][0] != "Item" {
		t.Fatalf("TableOf %q", got)
	}
	in, _ := json.Marshal([][]string{{"Item", "Cost", "Note"}, {"Rent", "1|200", ""}, {"Travel", "310", "less"}})
	p.must(deckapi.EditInput{Command: deckapi.CommandTableCells, Text: string(in), Reselect: true})
	text := string(m.Doc.Deck.Canonical())
	for _, want := range []string{"| *Item* | Cost | Note |", `| Rent | 1\|200 | |`, "| Travel | 310 | less |"} {
		if !strings.Contains(text, want) {
			t.Fatalf("no %q in\n%s", want, text)
		}
	}
	if len(m.Selected()) != 1 || TableOf(m.Result.Shapes[m.Selected()[0]].Shape)[1][1] != "1|200" {
		t.Fatal("the table is not selected again, or reads back otherwise")
	}
}
