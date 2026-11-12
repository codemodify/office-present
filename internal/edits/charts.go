package edits

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-shared/bundle"
	"github.com/codemodify/office-shared/calc"
	"github.com/codemodify/office-shared/chart"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/doc"
	"github.com/codemodify/office-shared/media"
	"github.com/codemodify/office-shared/ops"
	"github.com/codemodify/office-shared/ops/deckops"
	pl "github.com/codemodify/office-shared/pagelayout"
	"github.com/codemodify/office-shared/render/image"
	"github.com/codemodify/office-shared/render/slide/charts"
	"github.com/codemodify/office-shared/sheet"
	"github.com/codemodify/office-shared/sheetbundle"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// Charts on slides (office-ux.md 5.2 Insert > Chart, 12.3's embeds): a
// chart is a box holding an embed of a workbook kept in the deck
// (parts/chart-<digest>.xsheet: one sheet of data, categories down the
// first column, a series a column, and the chart), drawn live from it
// (render/slide/charts through formats.SlideOptions), with a picture of
// it as the embed's fallback for readers that draw no charts. A part is
// named by its contents' digest and never changed: editing the data
// writes another part and points the embed at it, so undo and redo take
// the embed back and forth between parts that both stay, and a mirror
// holding the same bundle draws the same chart.

// ChartTypes are the charts Insert > Chart offers.
var ChartTypes = []string{"column", "bar", "line", "pie"}

// ChartData is a chart's kind, title and data (deckapi's).
type ChartData = deckapi.ChartData

// sampleChart is a new chart's data, as PowerPoint starts one.
func sampleChart(kind string) ChartData {
	return ChartData{Type: kind, Rows: [][]string{
		{"", "Series 1", "Series 2", "Series 3"},
		{"Category 1", "4.3", "2.4", "2"},
		{"Category 2", "2.5", "4.4", "2"},
		{"Category 3", "3.5", "1.8", "3"},
		{"Category 4", "4.5", "2.8", "5"},
	}}
}

// check makes data usable: a known type, at least one category and one
// series, values numbers or empty, rows as long as the first.
func checkChart(thisRef *ChartData) error {
	if !slices.Contains(chart.Types, thisRef.Type) {
		return fmt.Errorf("no chart type %q", thisRef.Type)
	}
	if len(thisRef.Rows) < 2 || len(thisRef.Rows[0]) < 2 {
		return errors.New("a chart needs a category and a series")
	}
	if len(thisRef.Rows) > 200 || len(thisRef.Rows[0]) > 30 {
		return errors.New("a chart holds up to 199 categories and 29 series")
	}
	cols := len(thisRef.Rows[0])
	for r := range thisRef.Rows {
		row := thisRef.Rows[r]
		if len(row) > cols {
			row = row[:cols]
		}
		for len(row) < cols {
			row = append(row, "")
		}
		thisRef.Rows[r] = row
		if r == 0 {
			continue
		}
		for c := 1; c < cols; c++ {
			v := strings.TrimSpace(row[c])
			if v == "" {
				continue
			}
			if _, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64); err != nil {
				return fmt.Errorf("%q (row %d, column %d) is not a number", v, r+1, c+1)
			}
			row[c] = strings.ReplaceAll(v, ",", "")
		}
	}
	return nil
}

func colName(c int) string {
	name := ""
	for c++; c > 0; c = (c - 1) / 26 {
		name = string(rune('A'+(c-1)%26)) + name
	}
	return name
}

// label is a name as a grid cell holds text: quoted when it would read
// as a number, a date or a formula.
func label(s string) string {
	s = strings.NewReplacer("|", "/", "\n", " ", "{", "(", "}", ")").Replace(strings.TrimSpace(s))
	if s == "" {
		return s
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil || strings.ContainsAny(s[:1], "='-+0123456789") {
		return "'" + s
	}
	return s
}

// part is the workbook of a chart's data: its files by name.
func chartPart(thisRef *ChartData) map[string][]byte {
	var g strings.Builder
	g.WriteString("name: Data\n\n")
	for r, row := range thisRef.Rows {
		for c, v := range row {
			g.WriteString("| ")
			if r == 0 || c == 0 {
				g.WriteString(label(v))
			} else {
				g.WriteString(v)
			}
			g.WriteString(" ")
		}
		g.WriteString("\n")
	}
	last := len(thisRef.Rows)
	fmt.Fprintf(&g, "\n{#chart}\n::: chart\ntype: %s\n", thisRef.Type)
	if t := strings.TrimSpace(thisRef.Title); t != "" {
		fmt.Fprintf(&g, "title: %s\n", strings.ReplaceAll(t, "\n", " "))
	}
	fmt.Fprintf(&g, "categories: A2:A%d\n", last)
	for c := 1; c < len(thisRef.Rows[0]); c++ {
		col := colName(c)
		fmt.Fprintf(&g, "series: %s1 %s2:%s%d\n", col, col, col, last)
	}
	g.WriteString(":::\n")
	grid := g.String()
	sum := sha256.Sum256([]byte(grid))
	id := hex.EncodeToString(sum[:4])
	return map[string][]byte{
		"bundle.toml":      []byte("format = \"xsheet 1.0\"\nid = \"c" + id + "\"\nsheets = [\"data\"]\n"),
		"sheets/data.grid": []byte(grid),
	}
}

// partName is the deck's name for a chart's workbook: its digest.
func partName(files map[string][]byte) string {
	h := sha256.New()
	for _, k := range []string{"bundle.toml", "sheets/data.grid"} {
		h.Write([]byte(k))
		h.Write(files[k])
	}
	return "parts/chart-" + hex.EncodeToString(h.Sum(nil)[:6]) + ".xsheet"
}

// putPart writes a chart's workbook into the deck's bundle (outside the
// history: the part's name is its contents, so writing it again is the
// same), and returns its name.
func putPart(b *bundle.Bundle, data ChartData) (string, error) {
	files := chartPart(&data)
	name := partName(files)
	for _, k := range []string{"bundle.toml", "sheets/data.grid"} {
		if err := b.Set(name+"/"+k, files[k]); err != nil {
			return "", err
		}
	}
	return name, nil
}

// chartPicture is the chart of a part drawn as PNG at w × h points (the
// embed's fallback).
func chartPicture(b *bundle.Bundle, part string, w, h float64) ([]byte, error) {
	pb, err := charts.Part(b, part)
	if err != nil {
		return nil, err
	}
	book, err := sheetbundle.Open(pb)
	if err != nil {
		return nil, err
	}
	eng := calc.New(book.Workbook)
	eng.Recalc()
	scene := charts.Scene(book.Workbook, eng, "chart", w, h, formats.ChartOptions)
	if scene == nil {
		return nil, errors.New("the chart does not draw")
	}
	page := &pl.Page{Width: w, Height: h, Items: charts.Items(scene, formats.Labeler())}
	var out bytes.Buffer
	err = image.PNG(&out, page, image.Options{Scale: 2, Transparent: false})
	return out.Bytes(), err
}

// embedText is a chart box's body: the embed of its part, its picture
// the fallback.
func embedText(part, picture, title string) string {
	alt := strings.Map(func(r rune) rune {
		if r == '[' || r == ']' || r == '\\' || r < ' ' {
			return -1
		}
		return r
	}, title)
	if alt == "" {
		alt = "Chart"
	}
	return fmt.Sprintf("{src=%q chart=chart}\n::: embed\n![%s](%s)\n:::", part, alt, picture)
}

// chartParts are a chart's part and fallback added: the ops that add the
// picture, the box's body, and the picture's name.
func chartBody(e *slideedit.Editor, data ChartData, w, h float64) ([]ops.Op, string, error) {
	if err := checkChart(&data); err != nil {
		return nil, "", err
	}
	part, err := putPart(e.Doc.Bundle, data)
	if err != nil {
		return nil, "", err
	}
	png, err := chartPicture(e.Doc.Bundle, part, w, h)
	if err != nil {
		return nil, "", err
	}
	add := &ops.AddMedia{Bytes: png, Original: strings.TrimSuffix(strings.TrimPrefix(part, "parts/"), ".xsheet") + ".png", Alt: data.Title}
	name, err := mediaName(e, add)
	if err != nil {
		return nil, "", err
	}
	return []ops.Op{add}, embedText(part, name, data.Title), nil
}

// mediaName is the name add-media will give its bytes in the deck.
func mediaName(e *slideedit.Editor, add *ops.AddMedia) (string, error) {
	existing := map[string][]byte{}
	for _, n := range e.Doc.Bundle.Names() {
		if strings.HasPrefix(n, "media/") {
			if b, err := e.Doc.Bundle.Bytes(n); err == nil {
				existing[n] = b
			}
		}
	}
	name, _, err := media.Name(add.Original, add.Alt, add.Bytes, existing)
	return name, err
}

// insertChart adds a chart of a type with sample data in the middle of
// the slide, selected.
func insertChart(e *slideedit.Editor, kind string) error {
	if !slices.Contains(ChartTypes, kind) {
		return fmt.Errorf("no chart %q", kind)
	}
	sw, sh := e.Size()
	w, h := sw*0.6, sh*0.6
	pre, body, err := chartBody(e, sampleChart(kind), w, h)
	if err != nil {
		return err
	}
	return addBox(e, newID(e.Doc, "b"), (sw-w)/2, (sh-h)/2, w, h, "", body, pre...)
}

// chartEmbed is a shape's chart embed: the object, nil when it holds
// none.
func chartEmbed(sh *deck.Shape) *doc.Object {
	if sh == nil || sh.Body == nil {
		return nil
	}
	for _, it := range sh.Body.Items {
		if o := it.Object; o != nil && o.Kind == doc.Embed && o.Attr.Value("chart") != "" &&
			strings.HasPrefix(o.Attr.Value("src"), "parts/") {
			return o
		}
	}
	return nil
}

// ChartOf is the chart a shape holds, read from its part; false when it
// holds none this app can edit (one from another program's workbook is
// drawn, not edited).
func ChartOf(b *bundle.Bundle, sh *deck.Shape) (ChartData, bool) {
	o := chartEmbed(sh)
	if o == nil || o.Attr.Value("chart") != "chart" {
		return ChartData{}, false
	}
	pb, err := charts.Part(b, o.Attr.Value("src"))
	if err != nil {
		return ChartData{}, false
	}
	book, err := sheetbundle.Open(pb)
	if err != nil || len(book.Workbook.Sheets) != 1 {
		return ChartData{}, false
	}
	s := book.Workbook.Sheets[0]
	var data ChartData
	for _, obj := range s.Objects {
		if obj.Kind == "chart" && obj.Attrs.ID() == "chart" {
			c, err := chart.FromObject(obj)
			if err != nil {
				return ChartData{}, false
			}
			data.Type, data.Title = c.Type, c.Title
		}
	}
	if data.Type == "" {
		return ChartData{}, false
	}
	rows, cols := s.Bounds()
	for r := 1; r <= rows; r++ {
		row := make([]string, cols)
		for c := 1; c <= cols; c++ {
			if cell, ok := s.Cell(r, c); ok {
				row[c-1] = cellText(cell.Value)
			}
		}
		data.Rows = append(data.Rows, row)
	}
	return data, len(data.Rows) >= 2
}

// setChart sets the selected chart's data (its type, title and rows):
// another part, the embed pointed at it with a new picture, one undo
// step.
func setChart(e *slideedit.Editor, text string) error {
	var data ChartData
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return fmt.Errorf("a chart's data: %w", err)
	}
	sel := e.Selected()
	if len(sel) != 1 || e.Result == nil || sel[0] >= len(e.Result.Shapes) {
		return errors.New("select a chart first")
	}
	p := e.Result.Shapes[sel[0]]
	if _, ok := ChartOf(e.Doc.Bundle, p.Shape); !ok {
		return errors.New("select a chart made here first")
	}
	pre, body, err := chartBody(e, data, p.Rect.W, p.Rect.H)
	if err != nil {
		return err
	}
	return setBody(e, sel[0], body, pre...)
}

// setBody replaces a box's content (its Djot blocks) on the shown slide,
// its attributes kept, with ops before it, as one undo step, the box
// selected again.
func setBody(e *slideedit.Editor, index int, body string, pre ...ops.Op) error {
	sh := e.Result.Shapes[index].Shape
	if sh.Kind != deck.Box {
		return errors.New("only a box's content is set")
	}
	fence := ":::"
	for strings.Contains(body, fence) {
		fence += ":"
	}
	slide := fence + ":"
	parsed := deck.Parse("{#s0}\n" + slide + " slide\n{#tmp}\n" + fence + " box\n" + body + "\n" + fence + "\n" + slide + "\n")
	if len(parsed.Slides) != 1 || len(parsed.Slides[0].Shapes) != 1 {
		return errors.New("the content does not read back")
	}
	box := &deck.Shape{Kind: deck.Box, Attr: sh.Attr.Clone(), Body: parsed.Slides[0].Shapes[0].Body}
	s := e.Slide()
	at := slices.Index(s.Shapes, sh)
	if at < 0 || sh.ID() == "" {
		return errors.New("the box is inside a group or has no id")
	}
	text := deckops.ShapeText(box)
	if err := batch(e, append(pre, &deckops.DeleteBox{ID: sh.ID()}, &deckops.AddBox{Slide: s.ID(), At: at, Box: text})); err != nil {
		return err
	}
	for i, q := range e.Result.Shapes {
		if q.Shape.ID() == sh.ID() {
			e.Select(i)
		}
	}
	return nil
}

// cellText is a data cell's value as the chart's data shows it.
func cellText(v sheet.Value) string {
	switch v.Kind {
	case sheet.Number:
		return strconv.FormatFloat(v.Num, 'g', 15, 64)
	case sheet.Empty:
		return ""
	}
	return v.Text
}
