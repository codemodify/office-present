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
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/ooxml/pptx"
)

// TestCharts: Insert > Chart (each type) adds a native chart with sample
// data, its data inline in deck.dj (office-format-spec.md 9.8: no part,
// no picture), drawn by every renderer; Edit Data sets the type, the
// title and the table in one undo step, undo gives it back; both
// editors alike; the deck saved and read back keeps it; .pptx writes a
// chart part, read back the same chart.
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
		data, ok := ChartOf(m.Result.Shapes[sel[0]].Shape)
		if !ok || data.Type != kind || len(data.Rows) != 4 || data.Rows[0][1] != "Series 1" || data.Rows[1][1] != "4.3" {
			t.Fatalf("%s: read back %+v %v", kind, data, ok)
		}
	}
	text := string(m.Doc.Deck.Canonical())
	if !strings.Contains(text, "::: chart\n| | Series 1 | Series 2 |\n|---|---|---|\n| Category 1 | 4.3 | 2.4 |") || strings.Contains(text, "parts/") || strings.Contains(text, "media/") {
		t.Fatalf("not a native chart:\n%s", text)
	}
	for _, name := range m.Doc.Bundle.Names() {
		if strings.HasPrefix(name, "parts/") || strings.HasPrefix(name, "media/") {
			t.Errorf("a chart wrote %s", name)
		}
	}
	// drawn: its labels on the slide
	r := m.Result
	found := false
	for _, pl := range r.Shapes {
		found = found || pl.Shape.Kind == deck.Chart
	}
	if !found {
		t.Fatal("the chart is not on the slide")
	}
	// the data set again
	data, _ := ChartOf(m.Result.Shapes[m.Selected()[0]].Shape)
	before := string(m.Doc.Deck.Canonical())
	data.Type, data.Title = "column", "Costs by quarter"
	data.Rows = [][]string{{"", "Rent", "Travel"}, {"Q1", "1,200", "310.5"}, {"Q2", "1200", "0"}, {"2026", "900", ""}, {"", "", ""}}
	in, _ := json.Marshal(data)
	p.must(deckapi.EditInput{Command: deckapi.CommandChartData, Text: string(in), Reselect: true})
	got, ok := ChartOf(m.Result.Shapes[m.Selected()[0]].Shape)
	if !ok || got.Type != "column" || got.Title != "Costs by quarter" || len(got.Rows) != 4 || got.Rows[1][1] != "1200" || got.Rows[3][0] != "2026" || got.Rows[3][2] != "" {
		t.Fatalf("read back %+v", got)
	}
	text = string(m.Doc.Deck.Canonical())
	if !strings.Contains(text, `type=column title="Costs by quarter"}`) || !strings.Contains(text, "| Q1 | 1200 | 310.5 |\n| Q2 | 1200 | 0 |\n| 2026 | 900 | |") {
		t.Fatalf("written:\n%s", text)
	}
	if dir := os.Getenv("OFFICE_PRESENT_SHOTS"); dir != "" {
		if f, err := os.Create(filepath.Join(dir, "slide-chart.png")); err == nil {
			_, _, _ = formats.Picture(m.Doc, m.Slide(), "png", 1280, f)
			f.Close()
		}
	}
	// a bad value refused, nothing changed
	bad := data
	bad.Rows = [][]string{{"", "A"}, {"x", "lots"}}
	in, _ = json.Marshal(bad)
	if err := p.do(deckapi.EditInput{Command: deckapi.CommandChartData, Text: string(in)}); err == nil || !strings.Contains(err.Error(), "not a number") {
		t.Fatalf("a value that is no number taken: %v", err)
	}
	// undo: the chart as it was, in one step
	if err := p.daemon.Undo(); err != nil {
		t.Fatal(err)
	}
	if err := m.Undo(); err != nil {
		t.Fatal(err)
	}
	p.same("undo")
	if got := string(m.Doc.Deck.Canonical()); got != before {
		t.Fatalf("after undo:\n%s\nwant\n%s", got, before)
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
	if string(back.Deck.Canonical()) != before {
		t.Fatal("the chart did not come back from the .xdeck")
	}
	// .pptx: a chart part, the same chart back; .odp and PDF written
	var out bytes.Buffer
	if err := formats.Write(m.Doc, "pptx", &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte("ppt/charts/chart1.xml")) {
		t.Fatal("no chart part in the .pptx")
	}
	imp, _, err := pptx.Import(bytes.NewReader(out.Bytes()), int64(out.Len()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(imp.Deck.Canonical()), "::: chart"); n != len(ChartTypes) {
		t.Fatalf("%d charts read back from the .pptx", n)
	}
	for _, format := range []string{"odp", "pdf"} {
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
