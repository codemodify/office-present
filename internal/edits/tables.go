package edits

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/djot"
	"github.com/codemodify/office-shared/doc"
	"github.com/codemodify/office-shared/ops"
	"github.com/codemodify/office-shared/ops/deckops"
	"github.com/codemodify/office-shared/ui/docedit"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// TableCommands are the table's own commands (docedit's), offered with
// the caret in a cell.
var TableCommands = []string{"table.insertrow", "table.insertrowabove", "table.insertcolumn", "table.deleterow"}

// tableRules are the deck's table look added with its first table (when
// the deck has none): a grey grid across the box.
var tableRules = []struct {
	selector string
	props    ops.Props
}{
	{"table", ops.Props{{Key: "width", Value: ops.Str("100%")}, {Key: "border-collapse", Value: ops.Str("collapse")},
		{Key: "border", Value: ops.Str("0.75pt solid #7f7f7f")}}},
	{"cell", ops.Props{{Key: "border", Value: ops.Str("0.75pt solid #7f7f7f")}, {Key: "padding", Value: ops.Str("4pt 6pt")}}},
}

// table adds a table of "<rows>x<columns>" empty cells (a header row
// first) as a box across most of the slide, selected, the caret in its
// first cell.
func table(e *slideedit.Editor, spec string) error {
	r, c, ok := strings.Cut(strings.ToLower(strings.TrimSpace(spec)), "x")
	rows, err1 := strconv.Atoi(r)
	cols, err2 := strconv.Atoi(c)
	if !ok || err1 != nil || err2 != nil || rows < 1 || cols < 1 || rows > 30 || cols > 12 {
		return fmt.Errorf("a table of %q: rows x columns, up to 30 x 12", spec)
	}
	line := strings.Repeat("|  ", cols) + "|\n"
	var b strings.Builder
	b.WriteString(line)
	b.WriteString(strings.Repeat("|---", cols) + "|\n")
	for i := 1; i < rows; i++ {
		b.WriteString(line)
	}
	sw, sh := e.Size()
	w := sw * 0.8
	h := min(sh*0.7, float64(rows)*32)
	id := newID(e.Doc, "b")
	var pre []ops.Op
	// the deck's tables drawn as a grid when the deck says nothing of
	// them: rules in its styles, in the same undo step
	for _, rule := range tableRules {
		if e.Doc.Styles != nil {
			if _, ok := e.Doc.Styles.Get(rule.selector); ok {
				continue
			}
		}
		pre = append(pre, &ops.SetRule{Selector: rule.selector, Props: rule.props})
	}
	if err := addBox(e, id, (sw-w)/2, (sh-h)/2, w, h, " fit=grow", strings.TrimSuffix(b.String(), "\n"), pre...); err != nil {
		return err
	}
	sel := e.Selected()
	if len(sel) != 1 {
		return nil
	}
	sh2, _ := e.Slide().Find(id)
	if sh2 == nil || sh2.Body == nil {
		return nil
	}
	for i, it := range sh2.Body.Items {
		if it.Object != nil && it.Object.Table != nil {
			e.EditText(sel[0], 0, 0, false)
			e.Text.Select(docedit.Selection{Anchor: docedit.Pos{C: "box:" + id + "@" + strconv.Itoa(i) + "/cell:0:0", At: 1},
				Head: docedit.Pos{C: "box:" + id + "@" + strconv.Itoa(i) + "/cell:0:0", At: 1}})
			break
		}
	}
	return nil
}

// tableIn is a shape's first table: the object, nil when none.
func tableIn(sh *deck.Shape) *doc.Object {
	if sh == nil || sh.Body == nil {
		return nil
	}
	for _, it := range sh.Body.Items {
		if it.Object != nil && it.Object.Table != nil {
			return it.Object
		}
	}
	return nil
}

// TableOf is a shape's first table's cells as text, row by row; nil when
// it holds none.
func TableOf(sh *deck.Shape) [][]string {
	o := tableIn(sh)
	if o == nil {
		return nil
	}
	out := [][]string{}
	for _, row := range o.Table.Rows {
		var r []string
		for _, cell := range row.Cells {
			text := ""
			if cell.Body != nil {
				text = strings.TrimSpace(cell.Body.PlainText())
			}
			r = append(r, text)
		}
		out = append(out, r)
	}
	return out
}

// cellDjot is a cell's text as a pipe table's cell holds it: its inline
// Djot (its marks) when the text is what it was, else the plain text.
func cellDjot(cell *doc.Cell, text string) string {
	if cell != nil && cell.Body != nil && strings.TrimSpace(cell.Body.PlainText()) == text {
		var parts []string
		for _, n := range doc.BuildBlocks(cell.Body) {
			parts = append(parts, strings.TrimSpace(doc.Writer.Block(n)))
		}
		if joined := strings.Join(parts, " "); !strings.Contains(joined, "\n") {
			return joined
		}
	}
	return strings.NewReplacer("|", `\|`, "\n", " ", "\r", "").Replace(text)
}

// setTable sets the selected box's first table's cells to rows of text
// (rows and columns added or taken away as the rows say; the first row
// the header), one undo step: a cell whose text is unchanged keeps its
// marks.
func setTable(e *slideedit.Editor, text string) error {
	var rows [][]string
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		return fmt.Errorf("a table's cells: %w", err)
	}
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if len(rows) < 1 || cols < 1 || len(rows) > 60 || cols > 20 {
		return errors.New("a table of 1 to 60 rows and 1 to 20 columns")
	}
	sel := e.Selected()
	if len(sel) != 1 || e.Result == nil || sel[0] >= len(e.Result.Shapes) {
		return errors.New("select a table first")
	}
	sh := e.Result.Shapes[sel[0]].Shape
	o := tableIn(sh)
	if o == nil {
		return errors.New("select a table first")
	}
	var b strings.Builder
	for r, row := range rows {
		b.WriteString("|")
		for c := 0; c < cols; c++ {
			v := ""
			if c < len(row) {
				v = strings.TrimSpace(row[c])
			}
			var old *doc.Cell
			if r < len(o.Table.Rows) && c < len(o.Table.Rows[r].Cells) {
				old = o.Table.Rows[r].Cells[c]
			}
			b.WriteString(" " + cellDjot(old, v) + " |")
		}
		b.WriteString("\n")
		if r == 0 {
			b.WriteString(strings.Repeat("|---", cols) + "|\n")
		}
	}
	var blocks []string
	done := false
	for _, n := range doc.BuildBlocks(sh.Body) {
		if n.Kind == djot.Table && !done {
			blocks = append(blocks, strings.TrimSuffix(b.String(), "\n"))
			done = true
			continue
		}
		blocks = append(blocks, strings.TrimRight(doc.Writer.Block(n), "\n"))
	}
	return setBody(e, sel[0], strings.Join(blocks, "\n\n"))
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
