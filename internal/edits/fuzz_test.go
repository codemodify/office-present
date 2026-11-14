package edits

import (
	"strconv"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/templates"
)

// FuzzReplay applies random commands at random places to a mirror and
// the daemon's editor as the service does: both must stay alike, and
// neither may panic.
func FuzzReplay(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20})
	f.Add([]byte{3, 0, 4, 1, 9, 2, 12, 6, 5, 6, 6, 7, 10, 0, 11, 3})
	f.Add([]byte{14, 2, 15, 1, 0, 0, 0, 16, 4, 17, 1, 18, 2})
	f.Add([]byte{0, 1, 30, 2, 1, 0, 31, 0, 31, 1, 30, 5, 26, 0}) // charts inserted, their data set, copied
	f.Fuzz(func(t *testing.T, script []byte) {
		if len(script) > 200 {
			script = script[:200]
		}
		d, err := templates.New("plain")
		if err != nil {
			t.Fatal(err)
		}
		p := newPair(t, d)
		m := p.mirror
		layouts := []string{"title", "title-content", "two-content", "section-header", "title-only", "blank"}
		words := []string{"a", "Q3 ", "€", "\t", "word"}
		for i := 0; i < len(script); i++ {
			arg := 0
			if i+1 < len(script) {
				arg = int(script[i+1])
			}
			var in deckapi.EditInput
			reselect := false
			switch script[i] % 32 {
			case 0:
				m.Go(arg % m.Count())
				reselect = true
			case 1:
				if n := len(m.Result.Shapes); n > 0 {
					m.Select(arg % n)
					reselect = true
				}
			case 2:
				if sel := m.Selected(); len(sel) == 1 {
					m.EditText(sel[0], 0, 0, false)
					reselect = true
				}
			case 3:
				in = deckapi.EditInput{Command: deckapi.CommandType, Text: words[arg%len(words)]}
			case 4:
				in = deckapi.EditInput{Command: deckapi.CommandBackspace}
			case 5:
				in = deckapi.EditInput{Command: deckapi.CommandEnter}
			case 6:
				in = deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: layouts[arg%len(layouts)]}
			case 7:
				in = deckapi.EditInput{Command: "home.duplicate"}
			case 8:
				in = deckapi.EditInput{Command: "home.deleteslide"}
			case 9:
				in = deckapi.EditInput{Command: deckapi.CommandMoveSlide, By: arg%3 - 1}
			case 10:
				in = deckapi.EditInput{Command: deckapi.CommandNudge, X: float64(arg%13 - 6), Y: 6}
			case 11:
				in = deckapi.EditInput{Command: "insert.textbox"}
			case 12:
				in = deckapi.EditInput{Command: deckapi.CommandShape, Text: Shapes[arg%len(Shapes)]}
			case 13:
				in = deckapi.EditInput{Command: deckapi.CommandLayout, Text: layouts[arg%len(layouts)]}
			case 14:
				in = deckapi.EditInput{Command: deckapi.CommandAnimate, Text: Effects[arg%len(Effects)]}
			case 15:
				in = deckapi.EditInput{Command: Text[arg%len(Text)]}
			case 16:
				m.EditNotes()
				reselect = true
			case 17:
				in = deckapi.EditInput{Command: deckapi.CommandDelete}
			case 18:
				in = deckapi.EditInput{Command: deckapi.CommandTheme, Text: templates.List[arg%len(templates.List)].ID}
			case 19:
				m.StopEditing()
				reselect = true
			case 20:
				in = deckapi.EditInput{Command: "arrange.front"}
			case 21:
				in = deckapi.EditInput{Command: deckapi.CommandTransition, Text: Transitions[arg%len(Transitions)]}
			case 22:
				in = deckapi.EditInput{Command: deckapi.CommandTable, Text: strconv.Itoa(arg%4+1) + "x" + strconv.Itoa(arg%3+1)}
			case 23:
				in = deckapi.EditInput{Command: deckapi.CommandNextCell, By: arg%2*2 - 1}
			case 24:
				in = deckapi.EditInput{Command: TableCommands[arg%len(TableCommands)]}
			case 25:
				in = deckapi.EditInput{Command: deckapi.CommandPicture, Data: pngBytes(arg%40+1, arg%30+1), Name: "p.png", Text: "A picture"}
			case 27:
				fills := []string{"none", "#c00000", "var(--accent2)"}
				in = deckapi.EditInput{Command: []string{deckapi.CommandFill, deckapi.CommandOutline}[arg%2], Text: fills[arg%3]}
			case 28:
				in = deckapi.EditInput{Command: deckapi.CommandOutlineWidth, Text: []string{"0.5pt", "3pt"}[arg%2]}
			case 29:
				if arg%2 == 0 {
					in = deckapi.EditInput{Command: deckapi.CommandFont, Text: []string{"serif", "Liberation Sans"}[arg%4/2]}
				} else {
					in = deckapi.EditInput{Command: deckapi.CommandFontSize, Text: []string{"12", "40.5"}[arg%4/2]}
				}
			case 30: // a native chart (office-format-spec.md 9.8)
				in = deckapi.EditInput{Command: deckapi.CommandChart, Text: ChartTypes[arg%len(ChartTypes)]}
			case 31:
				data := []string{`{"type":"line","title":"T","rows":[["","A","B"],["x","1",""],["y","-2.5","3"]]}`,
					`{"type":"pie","rows":[["","A"],["x","lots"]]}`, `{"type":"bar","rows":[["","A"],["","",""]]}`}
				in = deckapi.EditInput{Command: deckapi.CommandChartData, Text: data[arg%3]}
			case 26:
				if c, _ := CopyShapes(m); c != nil {
					in = deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: c.Encode()}
				}
			}
			if in.Command == "" {
				continue
			}
			in.Reselect = reselect
			_ = p.do(in) // the mirror may refuse (nothing selected); the daemon then never sees it
			i++
		}
	})
}
