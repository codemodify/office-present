package edits

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/chartdata"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/ops"
	"github.com/codemodify/office-shared/ops/deckops"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// Charts on slides (office-ux.md 5.2 Insert > Chart): a native chart
// keeping its data inline in deck.dj (office-format-spec.md 9.8, the
// owner 2026-11-13: no embedded workbook): a `::: chart` whose
// attributes give its place, type and title and whose body is a table of
// categories by series. Insert > Chart adds one with sample data; Edit
// Data sets its type, title and table in one undo step (set-box and
// set-chart). Every renderer draws it through formats.SlideOptions.

// ChartTypes are the charts Insert > Chart offers (a combo comes from a
// file: its series' own types are kept by Edit Data).
var ChartTypes = []string{"column", "bar", "line", "area", "pie", "doughnut", "scatter"}

// ChartData is a chart's kind, title and data (deckapi's).
type ChartData = deckapi.ChartData

// Chart limits Edit Data takes (the format's are larger, 9.8).
const (
	maxChartSeries     = 50
	maxChartCategories = 500
)

// insertChart adds a chart of a type with sample data in the middle of
// the slide, selected.
func insertChart(e *slideedit.Editor, kind string) error {
	if !slices.Contains(ChartTypes, kind) {
		return fmt.Errorf("no chart %q", kind)
	}
	sw, sh := e.Size()
	w, h := sw*0.6, sh*0.6
	id := newID(e.Doc, "c")
	text := fmt.Sprintf("{#%s x=%s y=%s w=%s h=%s type=%s}\n::: chart\n%s\n:::\n", id, length((sw-w)/2), length((sh-h)/2), length(w), length(h),
		kind, deckops.ChartText(chartdata.Sample()))
	if err := do(e, &deckops.AddBox{Slide: e.Slide().ID(), At: len(e.Slide().Shapes), Box: text}); err != nil {
		return err
	}
	for i, p := range e.Result.Shapes {
		if p.Shape.ID() == id {
			e.Select(i)
		}
	}
	return nil
}

// ChartOf is the chart a shape is, as Edit Data shows it; false when it
// is none.
func ChartOf(sh *deck.Shape) (ChartData, bool) {
	if sh == nil || sh.Kind != deck.Chart || sh.Chart == nil {
		return ChartData{}, false
	}
	d := sh.Chart
	out := ChartData{Type: sh.Attr.Value("type"), Title: sh.Attr.Value("title")}
	if out.Type == "" {
		out.Type = "column"
	}
	head := []string{d.Corner}
	for _, s := range d.Series {
		head = append(head, s.Name)
	}
	out.Rows = append(out.Rows, head)
	for i, c := range d.Categories {
		row := []string{c}
		for s := range d.Series {
			row = append(row, chartdata.FormatNumber(d.Value(s, i)))
		}
		out.Rows = append(out.Rows, row)
	}
	return out, true
}

// chartTable is Edit Data's rows as a chart's table: the first row the
// series' names (its first cell the categories' label), a row a
// category; values numbers (grouping commas dropped) or empty; rows
// empty from end to end left out. A series keeps the type and axis it
// had at its place (a combo's).
func chartTable(data ChartData, old *chartdata.Data) (*chartdata.Data, error) {
	if !slices.Contains(chartdata.Types, data.Type) {
		return nil, fmt.Errorf("no chart type %q", data.Type)
	}
	if len(data.Rows) < 2 || len(data.Rows[0]) < 2 {
		return nil, errors.New("a chart needs a category and a series")
	}
	if len(data.Rows)-1 > maxChartCategories || len(data.Rows[0])-1 > maxChartSeries {
		return nil, fmt.Errorf("a chart holds up to %d categories and %d series here", maxChartCategories, maxChartSeries)
	}
	head := data.Rows[0]
	d := &chartdata.Data{Corner: strings.TrimSpace(head[0])}
	for c := 1; c < len(head); c++ {
		s := chartdata.Series{Name: strings.TrimSpace(head[c])}
		if old != nil && c-1 < len(old.Series) {
			s.Type, s.Axis = old.Series[c-1].Type, old.Series[c-1].Axis
		}
		d.Series = append(d.Series, s)
	}
	for r, row := range data.Rows[1:] {
		empty := true
		for _, v := range row {
			empty = empty && strings.TrimSpace(v) == ""
		}
		if empty {
			continue
		}
		cat := ""
		if len(row) > 0 {
			cat = strings.TrimSpace(row[0])
		}
		d.Categories = append(d.Categories, cat)
		for c := range d.Series {
			v := ""
			if c+1 < len(row) {
				v = strings.ReplaceAll(strings.TrimSpace(row[c+1]), ",", "")
			}
			f, err := chartdata.ParseNumber(v)
			if err != nil {
				return nil, fmt.Errorf("%q (row %d, column %d) is not a number", strings.TrimSpace(row[c+1]), r+2, c+2)
			}
			d.Series[c].Values = append(d.Series[c].Values, f)
		}
	}
	if len(d.Categories) == 0 {
		return nil, errors.New("a chart needs a category and a series")
	}
	return d, nil
}

// setChart sets the selected chart's type, title and table, one undo
// step, the chart selected again.
func setChart(e *slideedit.Editor, text string) error {
	var data ChartData
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return fmt.Errorf("a chart's data: %w", err)
	}
	sel := e.Selected()
	if len(sel) != 1 || e.Result == nil || sel[0] >= len(e.Result.Shapes) || e.Result.Shapes[sel[0]].Shape.Kind != deck.Chart {
		return errors.New("select a chart first")
	}
	sh := e.Result.Shapes[sel[0]].Shape
	table, err := chartTable(data, sh.Chart)
	if err != nil {
		return err
	}
	ref := Ref(e.Slide(), sh)
	var props ops.Props
	if data.Type != sh.Attr.Value("type") && !(data.Type == "column" && sh.Attr.Value("type") == "") {
		props = append(props, ops.Prop{Key: "type", Value: ops.Str(data.Type)})
	}
	if title := strings.Join(strings.Fields(data.Title), " "); title != sh.Attr.Value("title") {
		v := ops.Str(title)
		if title == "" {
			v = nil
		}
		props = append(props, ops.Prop{Key: "title", Value: v})
	}
	var list []ops.Op
	if !table.Equal(sh.Chart) {
		list = append(list, &deckops.SetChart{ID: ref, Data: deckops.ChartText(table)})
	}
	if len(props) > 0 {
		list = append(list, &deckops.SetBox{ID: ref, Props: props})
	}
	if err := batch(e, list); err != nil {
		return err
	}
	for i, p := range e.Result.Shapes {
		if p.Shape == sh {
			e.Select(i)
		}
	}
	return nil
}
