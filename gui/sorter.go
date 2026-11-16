package main

import (
	"bytes"
	"fmt"
	"math"
	"strconv"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-shared/render/image"
	render "github.com/codemodify/office-shared/render/slide"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// sorterView is View > Slide Sorter (office-ux.md 5.2, 5.5 task 4): every
// slide as a picture in a grid, the shown one marked; a click shows a
// slide, a drag puts it elsewhere, Ctrl+arrows move it, Delete deletes
// it, Ctrl+D duplicates it, Enter or a double click opens it in the
// Normal view. Hidden slides are dimmed with their number struck, the
// sections head their first slide.
type sorterView struct {
	widget.Base
	w      *deckWindow
	cache  map[string]*paint2d.Image
	scroll float32
	// a drag: the slide pressed, where, and the slot it would go to
	pressed   int
	from      paint2d.Point
	dragging  bool
	dropAt    int
	lastClick int
}

const sorterGap = 18

func newSorterView(w *deckWindow) *sorterView {
	v := &sorterView{w: w, cache: map[string]*paint2d.Image{}, pressed: -1, dropAt: -1, lastClick: -1}
	v.Init(v)
	v.SetWantsFocus(true)
	return v
}

// Measure fills what it is given.
func (thisRef *sorterView) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(paint2d.Pt(c.MaxW, c.MaxH))
}

// Arrange takes its bounds.
func (thisRef *sorterView) Arrange(r paint2d.Rect) { thisRef.SetBounds(r) }

// grid is the cells' size and the columns across.
func (thisRef *sorterView) grid() (cw, ch float32, cols int) {
	e := thisRef.w.mirror.Editor
	sw, sh := e.Size()
	width := thisRef.LocalBounds().Dx()
	cols = max(int((width-sorterGap)/(220+sorterGap)), 1)
	cw = (width-sorterGap)/float32(cols) - sorterGap
	ch = cw * float32(sh/sw)
	return
}

// cell is slide i's picture's place (scrolled).
func (thisRef *sorterView) cell(i int) paint2d.Rect {
	cw, ch, cols := thisRef.grid()
	row, col := i/cols, i%cols
	lh := thisRef.Look().Font().Height()
	x := sorterGap + float32(col)*(cw+sorterGap)
	y := sorterGap + float32(row)*(ch+sorterGap+lh*2) + lh - thisRef.scroll
	return paint2d.XYWH(x, y, cw, ch)
}

// at is the slide under a point, -1 for none.
func (thisRef *sorterView) at(p paint2d.Point) int {
	m := thisRef.w.mirror
	if !m.Ready() {
		return -1
	}
	for i := 0; i < m.Editor.Count(); i++ {
		if thisRef.cell(i).Contains(p) {
			return i
		}
	}
	return -1
}

// slot is where a slide dropped at a point would go: the cell before
// whose middle it falls.
func (thisRef *sorterView) slot(p paint2d.Point) int {
	n := thisRef.w.mirror.Editor.Count()
	best, bestD := n-1, float32(math.MaxFloat32)
	for i := 0; i < n; i++ {
		c := thisRef.cell(i)
		cx, cy := c.Min.X+c.Dx()/2, c.Min.Y+c.Dy()/2
		d := (p.X-cx)*(p.X-cx) + (p.Y-cy)*(p.Y-cy)
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func (thisRef *sorterView) picture(index, width int) *paint2d.Image {
	m := thisRef.w.mirror
	key := fmt.Sprintf("%d/%d/%d", m.Rev(), index, width)
	if img := thisRef.cache[key]; img != nil {
		return img
	}
	if len(thisRef.cache) > 64 {
		thisRef.cache = map[string]*paint2d.Image{}
	}
	e := m.Editor
	r, err := render.Layout(e.Doc.Deck.Slides[index], e.Styles, edits.Options(e.Doc))
	if err != nil {
		return nil
	}
	img, err := image.Draw(r.Page, image.Options{Width: width})
	if err != nil {
		return nil
	}
	thisRef.cache[key] = img
	return img
}

// Paint draws the grid.
func (thisRef *sorterView) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	lk := thisRef.Look()
	pal := lk.Palette()
	ctx.DrawRect(b, paint2d.Fill(pal.Background))
	m := thisRef.w.mirror
	if !m.Ready() {
		return
	}
	e := m.Editor
	f := lk.Font()
	scale := float32(1)
	if h := thisRef.Host(); h != nil {
		scale = max(h.Scale(), 1)
	}
	for i := 0; i < e.Count(); i++ {
		r := thisRef.cell(i)
		if r.Max.Y < 0 || r.Min.Y > b.Dy() {
			continue
		}
		s := e.Doc.Deck.Slides[i]
		if sec := s.Section(); sec != "" {
			f.Draw(ctx, sec, paint2d.Pt(r.Min.X, r.Min.Y-f.Height()-2), pal.Text)
		}
		ctx.DrawRect(r, paint2d.Fill(paint2d.RGB(1, 1, 1)))
		if img := thisRef.picture(i, int(math.Ceil(float64(r.Dx()*scale)))); img != nil {
			ctx.DrawImageRect(img, paint2d.XYWH(0, 0, float32(img.Width), float32(img.Height)), r)
		}
		if s.Hidden() {
			ctx.DrawRect(r, paint2d.Fill(paint2d.RGBA(1, 1, 1, 0.55)))
		}
		border := paint2d.StrokePaint(pal.Border, 1)
		if i == e.Index() {
			border = paint2d.StrokePaint(pal.Accent, 3)
		}
		ctx.DrawRect(r, border)
		label := strconv.Itoa(i + 1)
		if s.Hidden() {
			label = "(" + label + ") hidden"
		}
		f.Draw(ctx, label, paint2d.Pt(r.Min.X, r.Max.Y+4), pal.Text)
	}
	if thisRef.dragging && thisRef.dropAt >= 0 {
		r := thisRef.cell(thisRef.dropAt)
		x := r.Min.X - sorterGap/2
		if thisRef.dropAt > thisRef.pressed {
			x = r.Max.X + sorterGap/2
		}
		ctx.DrawRect(paint2d.XYWH(x-2, r.Min.Y, 4, r.Dy()), paint2d.Fill(pal.Accent))
	}
}

// show shows a slide (the editor's, and so the mirror's place).
func (thisRef *sorterView) show(i int) {
	e := thisRef.w.mirror.Editor
	if i < 0 || i >= e.Count() {
		return
	}
	e.Go(i) // the mirror hears it: its next command is put there anew
	thisRef.reveal(i)
	thisRef.w.refresh()
	thisRef.Invalidate()
}

// reveal scrolls a slide into sight.
func (thisRef *sorterView) reveal(i int) {
	r := thisRef.cell(i)
	h := thisRef.LocalBounds().Dy()
	lh := thisRef.Look().Font().Height()
	switch {
	case r.Min.Y-lh < 0:
		thisRef.scroll += r.Min.Y - lh - sorterGap
	case r.Max.Y+lh*2 > h:
		thisRef.scroll += r.Max.Y + lh*2 - h
	}
	thisRef.scroll = max(thisRef.scroll, 0)
}

// move moves the shown slide by n places.
func (thisRef *sorterView) move(by int) {
	e := thisRef.w.mirror.Editor
	to := min(max(e.Index()+by, 0), e.Count()-1)
	if to == e.Index() {
		return
	}
	thisRef.w.mirror.Do(deckapi.EditInput{Command: deckapi.CommandMoveSlide, By: to - e.Index()})
	thisRef.reveal(thisRef.w.mirror.Editor.Index())
	thisRef.Invalidate()
}

// KeyPress: the arrows show a slide, Ctrl+arrows move it, Delete deletes
// it, Ctrl+D duplicates it, Enter opens it in the Normal view.
func (thisRef *sorterView) KeyPress(k widget.KeyEvent) bool {
	m := thisRef.w.mirror
	if !m.Ready() {
		return false
	}
	e := m.Editor
	_, _, cols := thisRef.grid()
	ctrl := k.Mods.Ctrl()
	by := 0
	switch k.Key {
	case platform.KeyLeft:
		by = -1
	case platform.KeyRight:
		by = 1
	case platform.KeyUp:
		by = -cols
	case platform.KeyDown:
		by = cols
	case platform.KeyHome:
		by = -e.Index()
	case platform.KeyEnd:
		by = e.Count() - 1 - e.Index()
	case platform.KeyDelete, platform.KeyBackspace:
		if e.Count() > 1 {
			m.Do(deckapi.EditInput{Command: "home.deleteslide"})
			thisRef.Invalidate()
		}
		return true
	case platform.KeyReturn:
		thisRef.w.setSorter(false)
		return true
	default:
		switch {
		case ctrl && k.Rune == 'd':
			m.Do(deckapi.EditInput{Command: "home.duplicate"})
			thisRef.Invalidate()
		case ctrl && k.Rune == 'c':
			thisRef.Copy()
		case ctrl && k.Rune == 'x':
			thisRef.Cut()
		case ctrl && k.Rune == 'v':
			thisRef.Paste()
		default:
			return false
		}
		return true
	}
	if ctrl {
		thisRef.move(by)
	} else {
		thisRef.show(min(max(e.Index()+by, 0), e.Count()-1))
	}
	return true
}

// TakesKey keeps the arrows, Home and End.
func (thisRef *sorterView) TakesKey(k widget.KeyEvent) bool {
	switch k.Key {
	case platform.KeyLeft, platform.KeyRight, platform.KeyUp, platform.KeyDown, platform.KeyHome, platform.KeyEnd,
		platform.KeyDelete, platform.KeyBackspace, platform.KeyReturn:
		return true
	}
	return false
}

// MousePress shows the slide pressed (twice: opens it), ready to drag it.
func (thisRef *sorterView) MousePress(ev widget.MouseEvent) bool {
	thisRef.RequestFocus()
	i := thisRef.at(ev.Pos)
	if i < 0 {
		return true
	}
	if i == thisRef.lastClick && i == thisRef.w.mirror.Editor.Index() && ev.Button == platform.ButtonLeft {
		thisRef.lastClick = -1
		thisRef.w.setSorter(false)
		return true
	}
	thisRef.lastClick = i
	thisRef.pressed, thisRef.from, thisRef.dragging = i, ev.Pos, false
	thisRef.show(i)
	return true
}

// MouseMove drags the slide pressed.
func (thisRef *sorterView) MouseMove(ev widget.MouseEvent) bool {
	if thisRef.pressed < 0 {
		return false
	}
	d := ev.Pos.Sub(thisRef.from)
	if !thisRef.dragging && d.X*d.X+d.Y*d.Y < 36 {
		return true
	}
	thisRef.dragging, thisRef.lastClick = true, -1
	thisRef.dropAt = thisRef.slot(ev.Pos)
	thisRef.Invalidate()
	return true
}

// MouseRelease drops a dragged slide where it was let go.
func (thisRef *sorterView) MouseRelease(ev widget.MouseEvent) bool {
	from, dragging := thisRef.pressed, thisRef.dragging
	thisRef.pressed, thisRef.dragging = -1, false
	if dragging {
		to := thisRef.slot(ev.Pos)
		thisRef.dropAt = -1
		if to != from && from == thisRef.w.mirror.Editor.Index() {
			thisRef.move(to - from)
		}
		thisRef.Invalidate()
	}
	return true
}

// MouseWheel scrolls.
func (thisRef *sorterView) MouseWheel(ev widget.MouseEvent) bool {
	step := ev.Scroll.Y * 60
	if ev.Precise {
		step = ev.Scroll.Y
	}
	// the wheel is positive downwards (desktop-ui's, every platform): the
	// slides go down with it (it was the other way: the owner, 2026-11-15)
	thisRef.scroll = max(thisRef.scroll+step, 0)
	thisRef.Invalidate()
	return true
}

// Describe names the sorter and the slide shown.
func (thisRef *sorterView) Describe(n *a11y.Node) {
	n.Role = a11y.RoleList
	n.Name = "Slide sorter"
	if m := thisRef.w.mirror; m.Ready() {
		e := m.Editor
		n.Value = "Slide " + strconv.Itoa(e.Index()+1) + " of " + strconv.Itoa(e.Count())
		if t := e.Slide().Title(); t != "" {
			n.Value += ": " + t
		}
	}
	n.State |= a11y.StateFocusable
}

// Copy puts the shown slide on the clipboard: the app's form (pasted here
// or in another deck, its pictures and charts along) and a picture of it.
func (thisRef *sorterView) Copy() {
	e := thisRef.w.mirror.Editor
	clip, err := edits.CopySlides(e, e.Index())
	if err != nil || clip == nil {
		return
	}
	items := []platform.ClipboardItem{{Type: edits.ClipMIME, Data: clip.Encode()}}
	var png bytes.Buffer
	if _, _, err := formats.Picture(e.Doc, e.Slide(), formats.PNG, 1280, &png); err == nil {
		items = append(items, platform.ClipboardItem{Type: "image/png", Data: png.Bytes()})
	}
	thisRef.w.app.clipboard.SetItems(items...)
}

// Cut copies the shown slide and deletes it.
func (thisRef *sorterView) Cut() {
	if thisRef.w.mirror.Editor.Count() < 2 {
		return
	}
	thisRef.Copy()
	thisRef.w.mirror.Do(deckapi.EditInput{Command: "home.deleteslide"})
	thisRef.Invalidate()
}

// Paste pastes slides copied after the shown one.
func (thisRef *sorterView) Paste() {
	data, ok := thisRef.w.app.clipboard.GetItem(edits.ClipMIME)
	if !ok {
		return
	}
	clip, err := edits.DecodeClip(data)
	if err != nil || len(clip.Slides) == 0 {
		thisRef.w.toast("Shapes paste in the Normal view; the sorter pastes slides", widgets.ToastWarning)
		return
	}
	thisRef.w.mirror.Do(deckapi.EditInput{Command: deckapi.CommandPasteSlides, Data: data})
	thisRef.reveal(thisRef.w.mirror.Editor.Index())
	thisRef.Invalidate()
}
