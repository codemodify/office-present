package main

import (
	"strconv"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/mirror"
	ui "goframework.io/terminal-ui"
	"goframework.io/terminal/input"
)

// sorterView is View > Slide Sorter in cells (office-ux.md 5.2, 5.5 task
// 4): the slides as framed cards in a grid, their number, title and
// section, the shown one highlighted; the arrows show a slide, Ctrl+arrows
// move it, Delete deletes it, Ctrl+D duplicates it, Ctrl+C, Ctrl+X and
// Ctrl+V copy, cut and paste it (in the view's own clipboard), a click shows one,
// Enter or a double click opens it in the Normal view.
type sorterView struct {
	ui.Node
	m      *mirror.Mirror
	open   func() // back to the Normal view
	scroll int    // the first row of cards shown
	slides []byte // the slides copied last (edits' clip), pasted by Ctrl+V
}

const cardW, cardH = 26, 6

func newSorterView(m *mirror.Mirror, open func()) *sorterView {
	v := &sorterView{m: m, open: open}
	v.SetFocusable(true)
	v.SetName("slide sorter")
	v.SetWidth(ui.Fill(1))
	v.SetHeight(ui.Fill(1))
	return v
}

// Measure fills the room.
func (thisRef *sorterView) Measure(c ui.Constraints) ui.Size { return c.Max }

func (thisRef *sorterView) cols() int { return max((thisRef.Content().Width-1)/(cardW+2), 1) }

// card is slide i's place, scrolled.
func (thisRef *sorterView) card(i int) ui.Rect {
	cols := thisRef.cols()
	return ui.Rect{X: 1 + i%cols*(cardW+2), Y: (i/cols-thisRef.scroll)*(cardH+1) + 1, Width: cardW, Height: cardH}
}

// Paint draws the cards.
func (thisRef *sorterView) Paint(p *ui.Painter) {
	th := p.Theme()
	p.FillAll(th.Background)
	if !thisRef.m.Ready() {
		return
	}
	e := thisRef.m.Editor
	size := p.Size()
	for i, s := range e.Doc.Deck.Slides {
		r := thisRef.card(i)
		if r.Y+r.Height <= 0 || r.Y >= size.Height {
			continue
		}
		border, text := th.Border, th.Text
		if i == e.Index() {
			border, text = th.BorderFocused, th.Title
		}
		if s.Hidden() {
			text = th.Muted
		}
		p.Box(r, ui.LineRounded, border)
		label := " " + strconv.Itoa(i+1) + " "
		if s.Hidden() {
			label = " (" + strconv.Itoa(i+1) + ") hidden "
		}
		p.Text(r.X+2, r.Y, label, border)
		title := s.Title()
		if title == "" {
			title = "(no title)"
		}
		for k, line := range wrapCells(title, cardW-4, cardH-3) {
			p.Text(r.X+2, r.Y+1+k, line, text)
		}
		if sec := s.Section(); sec != "" {
			p.Text(r.X+2, r.Y+cardH-2, fitCells("§ "+sec, cardW-4), th.Muted)
		}
		if l := s.Layout(); l != "" {
			p.Text(r.X+cardW-2-min(len(l), cardW-6), r.Y+cardH-1, fitCells(l, cardW-6), th.Muted)
		}
	}
}

// wrapCells wraps a title into lines of a width, at most n.
func wrapCells(s string, width, n int) []string {
	var out []string
	runes := []rune(s)
	for len(runes) > 0 && len(out) < n {
		cut := min(width, len(runes))
		if cut < len(runes) {
			for k := cut; k > width/2; k-- {
				if runes[k] == ' ' {
					cut = k
					break
				}
			}
		}
		out = append(out, string(runes[:cut]))
		runes = []rune(trimSpace(string(runes[cut:])))
	}
	return out
}

func trimSpace(s string) string {
	for len(s) > 0 && s[0] == ' ' {
		s = s[1:]
	}
	return s
}

func fitCells(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		return string(r[:max(w-1, 0)]) + "…"
	}
	return s
}

// show shows a slide, scrolling it into sight.
func (thisRef *sorterView) show(i int) {
	e := thisRef.m.Editor
	if i < 0 || i >= e.Count() {
		return
	}
	e.Go(i)
	row := i / thisRef.cols()
	rows := max(thisRef.Content().Height/(cardH+1), 1)
	if row < thisRef.scroll {
		thisRef.scroll = row
	} else if row >= thisRef.scroll+rows {
		thisRef.scroll = row - rows + 1
	}
	thisRef.Invalidate()
}

// Handle: the keys and the mouse of the sorter.
func (thisRef *sorterView) Handle(ev ui.Event) bool {
	if !thisRef.m.Ready() {
		return false
	}
	e := thisRef.m.Editor
	switch k := ev.(type) {
	case ui.Key:
		ctrl := k.Modifiers&input.Ctrl != 0
		cols := thisRef.cols()
		by := 0
		switch k.Code {
		case input.KeyLeft:
			by = -1
		case input.KeyRight:
			by = 1
		case input.KeyUp:
			by = -cols
		case input.KeyDown:
			by = cols
		case input.KeyHome:
			by = -e.Index()
		case input.KeyEnd:
			by = e.Count() - 1 - e.Index()
		case input.KeyDelete, input.KeyBackspace:
			if e.Count() > 1 {
				thisRef.m.Do(deckapi.EditInput{Command: "home.deleteslide"})
				thisRef.Invalidate()
			}
			return true
		case input.KeyEnter:
			thisRef.open()
			return true
		case 'd', 'c', 'x', 'v':
			if !ctrl {
				return false
			}
			switch k.Code {
			case 'd':
				thisRef.m.Do(deckapi.EditInput{Command: "home.duplicate"})
			case 'c', 'x':
				if clip, err := edits.CopySlides(e, e.Index()); err == nil && clip != nil {
					thisRef.slides = clip.Encode()
					if k.Code == 'x' && e.Count() > 1 {
						thisRef.m.Do(deckapi.EditInput{Command: "home.deleteslide"})
					}
				}
			case 'v':
				if thisRef.slides != nil {
					thisRef.m.Do(deckapi.EditInput{Command: deckapi.CommandPasteSlides, Data: thisRef.slides})
					thisRef.show(e.Index())
				}
			}
			thisRef.Invalidate()
			return true
		default:
			return false
		}
		to := min(max(e.Index()+by, 0), e.Count()-1)
		if ctrl {
			if to != e.Index() {
				thisRef.m.Do(deckapi.EditInput{Command: deckapi.CommandMoveSlide, By: to - e.Index()})
				thisRef.show(e.Index())
			}
			return true
		}
		thisRef.show(to)
		return true
	case ui.Mouse:
		switch {
		case k.Button == input.MouseWheelDown && k.Action == input.MousePress:
			thisRef.scroll++
			thisRef.Invalidate()
			return true
		case k.Button == input.MouseWheelUp && k.Action == input.MousePress:
			thisRef.scroll = max(thisRef.scroll-1, 0)
			thisRef.Invalidate()
			return true
		case k.Button == input.MouseLeft && k.Action == input.MousePress:
			thisRef.Focus()
			for i := 0; i < e.Count(); i++ {
				r := thisRef.card(i)
				if k.Point.X >= r.X && k.Point.X < r.X+r.Width && k.Point.Y >= r.Y && k.Point.Y < r.Y+r.Height {
					if k.Clicks >= 2 && i == e.Index() {
						thisRef.open()
						return true
					}
					thisRef.show(i)
					return true
				}
			}
			return true
		}
	}
	return false
}
