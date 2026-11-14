package main

import (
	"encoding/json"
	"slices"
	"strconv"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// chartDialog is Insert > Edit Data in the terminal (office-ux.md 5.5,
// task 13): the selected chart's type, title and data, a grid of inputs
// with the series' names on top and a category a row; OK sets them
// (CommandChartData, one undo step). The chart keeps its data inline
// (office-format-spec.md 9.8).
type chartDialog struct {
	dialog *widgets.Dialog
	data   deckapi.ChartData
	kinds  []string
	kind   *widgets.RadioGroup
	title  *widgets.Input
	grid   *ui.Flex
	cells  [][]*widgets.Input
}

// chartCell is a data cell's width in the dialog.
const chartCell = 11

// selectedChart is the selected shape's chart, when it is one.
func (thisRef *tuiApp) selectedChart() (deckapi.ChartData, bool) {
	m := thisRef.m()
	if m == nil || !m.Ready() || m.Editor.Result == nil {
		return deckapi.ChartData{}, false
	}
	sel := m.Editor.Selected()
	if len(sel) != 1 || sel[0] >= len(m.Editor.Result.Shapes) {
		return deckapi.ChartData{}, false
	}
	return edits.ChartOf(m.Editor.Result.Shapes[sel[0]].Shape)
}

// editChart shows Edit Data for the selected chart.
func (thisRef *tuiApp) editChart() *chartDialog {
	data, ok := thisRef.selectedChart()
	if !ok {
		thisRef.notify("Select a chart first", widgets.Warning)
		return nil
	}
	p := &chartDialog{data: data, kinds: append([]string(nil), edits.ChartTypes...)}
	if !slices.Contains(p.kinds, data.Type) {
		p.kinds = append(p.kinds, data.Type)
	}
	p.kind = widgets.NewRadioGroup(p.kinds, slices.Index(p.kinds, data.Type), func(i int) { p.data.Type = p.kinds[i] })
	p.title = widgets.NewInput("No title")
	p.title.SetText(data.Title)
	p.title.OnChange(func(s string) { p.data.Title = s })
	p.grid = ui.Column()
	p.fill()
	edit := func(f func()) func() {
		return func() { p.take(); f(); p.fill() }
	}
	buttons := ui.Row(
		widgets.NewButton("Add category", edit(p.addCategory)),
		widgets.NewButton("Add series", edit(p.addSeries)),
		widgets.NewButton("Remove category", edit(p.removeCategory)),
		widgets.NewButton("Remove series", edit(p.removeSeries)),
	)
	buttons.SetGap(1)
	head := ui.Row(widgets.NewLabel("Title "), p.title)
	body := ui.Column(head, ui.Row(p.kind, ui.Column(widgets.NewLabel("The series across, a category a row:"), p.grid)), buttons)
	body.SetGap(1)
	ok2 := widgets.NewButton("OK", func() { p.ok(thisRef) })
	p.dialog = widgets.ShowDialog(thisRef.app, "Edit Data", body, ok2, widgets.NewButton("Cancel", func() { p.dialog.Close() }))
	p.dialog.SetWidth(ui.Cells(min(max(14+chartCell*len(data.Rows[0])+len(data.Rows[0]), 64), 120)))
	p.title.Focus()
	return p
}

// fill lays the grid out again from the data.
func (thisRef *chartDialog) fill() {
	for _, c := range append([]ui.Widget(nil), thisRef.grid.Children()...) {
		thisRef.grid.Remove(c)
	}
	thisRef.cells = nil
	for r := range thisRef.data.Rows {
		row := ui.Row()
		row.SetGap(1)
		var line []*widgets.Input
		for c := range thisRef.data.Rows[r] {
			in := widgets.NewInput("")
			in.SetText(thisRef.data.Rows[r][c])
			in.SetWidth(ui.Cells(chartCell))
			in.SetName(cellName(r, c))
			r, c := r, c
			in.OnChange(func(s string) { thisRef.data.Rows[r][c] = s })
			if r == 0 && c == 0 {
				in.SetName("Categories' label")
			}
			row.Add(in)
			line = append(line, in)
		}
		thisRef.grid.Add(row)
		thisRef.cells = append(thisRef.cells, line)
	}
}

// take reads the inputs into the data (OnChange keeps it already; this
// is for text set without an event).
func (thisRef *chartDialog) take() {
	for r, line := range thisRef.cells {
		for c, in := range line {
			if r < len(thisRef.data.Rows) && c < len(thisRef.data.Rows[r]) {
				thisRef.data.Rows[r][c] = in.Text()
			}
		}
	}
	thisRef.data.Title = thisRef.title.Text()
}

func (thisRef *chartDialog) addCategory() {
	row := make([]string, len(thisRef.data.Rows[0]))
	row[0] = "Category " + strconv.Itoa(len(thisRef.data.Rows))
	thisRef.data.Rows = append(thisRef.data.Rows, row)
}

func (thisRef *chartDialog) addSeries() {
	for r := range thisRef.data.Rows {
		v := ""
		if r == 0 {
			v = "Series " + strconv.Itoa(len(thisRef.data.Rows[0]))
		}
		thisRef.data.Rows[r] = append(thisRef.data.Rows[r], v)
	}
}

func (thisRef *chartDialog) removeCategory() {
	if len(thisRef.data.Rows) > 2 {
		thisRef.data.Rows = thisRef.data.Rows[:len(thisRef.data.Rows)-1]
	}
}

func (thisRef *chartDialog) removeSeries() {
	if len(thisRef.data.Rows[0]) > 2 {
		for r := range thisRef.data.Rows {
			thisRef.data.Rows[r] = thisRef.data.Rows[r][:len(thisRef.data.Rows[r])-1]
		}
	}
}

// ok sends the data (the daemon checks it: a value that is not a number
// comes back as an error, said in a notice).
func (thisRef *chartDialog) ok(app *tuiApp) {
	thisRef.take()
	text, err := json.Marshal(thisRef.data)
	if err != nil {
		return
	}
	thisRef.dialog.Close()
	if m := app.m(); m != nil {
		m.Do(deckapi.EditInput{Command: deckapi.CommandChartData, Text: string(text)})
	}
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
