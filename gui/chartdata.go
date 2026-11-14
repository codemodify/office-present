package main

import (
	"encoding/json"
	"slices"
	"strconv"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// chartPrompt is Insert > Edit Data (office-ux.md 5.5, task 13): the
// selected chart's type, title and data in a grid, the series' names on
// top and a category a row; OK sets them (CommandChartData, one undo
// step). PowerPoint opens a workbook for it; a chart here keeps its data
// inline (office-format-spec.md 9.8), a small table a grid in a dialog
// holds.
type chartPrompt struct {
	overlay *widgets.Overlay
	data    deckapi.ChartData
	grid    *widgets.FlexBox
	kind    *widgets.ComboBox
	title   *widgets.TextField
}

// selectedChart is the selected shape's chart, when it is one.
func (thisRef *deckWindow) selectedChart() (deckapi.ChartData, bool) {
	m := thisRef.mirror
	if !m.Ready() || m.Editor.Result == nil {
		return deckapi.ChartData{}, false
	}
	sel := m.Editor.Selected()
	if len(sel) != 1 || sel[0] >= len(m.Editor.Result.Shapes) {
		return deckapi.ChartData{}, false
	}
	return edits.ChartOf(m.Editor.Result.Shapes[sel[0]].Shape)
}

// editChart shows the dialog for the selected chart.
func (thisRef *deckWindow) editChart() *chartPrompt {
	data, ok := thisRef.selectedChart()
	if !ok {
		thisRef.toast("Select a chart first", widgets.ToastWarning)
		return nil
	}
	p := &chartPrompt{data: data}
	kinds := append([]string(nil), edits.ChartTypes...)
	if !slices.Contains(kinds, data.Type) {
		kinds = append(kinds, data.Type)
	}
	p.kind = widgets.NewComboBox(kinds, slices.Index(kinds, data.Type), func(i int) { p.data.Type = kinds[i] })
	p.title = widgets.NewTextField(data.Title, "No title", func(s string) { p.data.Title = s })
	p.grid = widgets.NewColumn().WithGap(4)
	p.fill()
	edit := func(f func()) func() { return func() { f(); p.fill() } }
	rows := widgets.NewRow(
		widgets.NewButton("Add category", edit(func() {
			p.data.Rows = append(p.data.Rows, make([]string, len(p.data.Rows[0])))
			p.data.Rows[len(p.data.Rows)-1][0] = "Category " + strconv.Itoa(len(p.data.Rows)-1)
		})),
		widgets.NewButton("Add series", edit(func() {
			for r := range p.data.Rows {
				v := ""
				if r == 0 {
					v = "Series " + strconv.Itoa(len(p.data.Rows[0]))
				}
				p.data.Rows[r] = append(p.data.Rows[r], v)
			}
		})),
		widgets.NewButton("Remove category", edit(func() {
			if len(p.data.Rows) > 2 {
				p.data.Rows = p.data.Rows[:len(p.data.Rows)-1]
			}
		})),
		widgets.NewButton("Remove series", edit(func() {
			if len(p.data.Rows[0]) > 2 {
				for r := range p.data.Rows {
					p.data.Rows[r] = p.data.Rows[r][:len(p.data.Rows[r])-1]
				}
			}
		})),
	).WithGap(6)
	dismiss := func() { widget.DismissOverlay(p.overlay); thisRef.chart = nil }
	ok2 := widgets.NewButton("OK", func() {
		text, err := json.Marshal(p.data)
		if err != nil {
			return
		}
		dismiss()
		thisRef.mirror.Do(deckapi.EditInput{Command: deckapi.CommandChartData, Text: string(text)})
	})
	ok2.Primary = true
	head := widgets.NewRow(widgets.NewLabel("Type"), p.kind, widgets.NewLabel("Title"), p.title).WithGap(8)
	body := widgets.NewColumn(head, widgets.NewLabel("The series across, a category a row:"), p.grid, rows).WithGap(8)
	card := widgets.NewPanel("Edit Data", widgets.DialogContent(body, ok2, widgets.NewButton("Cancel", dismiss)))
	card.Window = true
	card.Raised = true
	card.OnClose = dismiss
	p.overlay = widgets.NewOverlay(card)
	p.overlay.Modal = true
	p.overlay.MinCardW = 560
	p.overlay.InitialFocus = p.title
	p.overlay.OnClose = dismiss
	widget.ShowOverlay(thisRef.shell, p.overlay)
	thisRef.chart = p
	return p
}

// fill lays the grid out again from the data.
func (thisRef *chartPrompt) fill() {
	thisRef.grid.ClearChildren()
	for r := range thisRef.data.Rows {
		row := widgets.NewRow().WithGap(4)
		for c := range thisRef.data.Rows[r] {
			r, c := r, c
			if r == 0 && c == 0 {
				row.AddFlex(widgets.NewLabel(""), 1)
				continue
			}
			field := widgets.NewTextField(thisRef.data.Rows[r][c], "", func(s string) { thisRef.data.Rows[r][c] = s })
			field.SetAccessibleName(cellName(r, c))
			row.AddFlex(field, 1)
		}
		thisRef.grid.Add(row)
	}
	thisRef.grid.RequestLayout()
}

// cellName names a data cell for a screen reader.
func cellName(r, c int) string {
	switch {
	case r == 0:
		return "Series " + strconv.Itoa(c) + " name"
	case c == 0:
		return "Category " + strconv.Itoa(r) + " name"
	}
	return "Category " + strconv.Itoa(r) + ", series " + strconv.Itoa(c)
}
