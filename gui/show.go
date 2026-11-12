package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/mirror"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/render/image"
	render "github.com/codemodify/office-shared/render/slide"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// showWindow is a deck's slide show: a window full screen showing the
// slide the daemon's show is at (office-ux.md 5.4), or the presenter
// view (the slide, the next one, the notes, the clock and the timer).
// desktop-ui does not list the screens yet (goframework R145), so the
// show and the presenter view share one window and the presenter view is
// a switch (Alt+F5, V); a second window or a terminal joins the same
// show through the daemon.
type showWindow struct {
	w      *deckWindow
	window *ui.Window
	view   *showView
	stop   chan struct{}
}

// startShow starts the deck's show from a slide (-1: the beginning).
func (thisRef *deckWindow) startShow(from int) {
	if !thisRef.mirror.Ready() {
		return
	}
	thisRef.mirror.Present(deckapi.ShowStart, from, 0, func(show deckapi.Show, err error) {
		if err != nil {
			thisRef.toast(mirror.ErrorText(err), widgets.ToastError)
			return
		}
		thisRef.running = &show
		thisRef.openShow()
	})
}

// present steps the show.
func (thisRef *deckWindow) present(action string) { thisRef.presentN(action, 0) }

func (thisRef *deckWindow) presentN(action string, n int) {
	thisRef.mirror.Present(action, 0, n, func(show deckapi.Show, err error) {
		if err != nil {
			thisRef.toast(mirror.ErrorText(err), widgets.ToastWarning)
			return
		}
		if action == deckapi.ShowEnd {
			thisRef.running = nil
			thisRef.closeShow()
			thisRef.refresh()
			return
		}
		thisRef.setShow(&show)
	})
}

// showState takes the daemon's show of the deck from its state.
func (thisRef *deckWindow) showState(state deckapi.State) {
	var found *deckapi.Show
	for i := range state.Shows {
		if state.Shows[i].Session == thisRef.mirror.Session.ID {
			found = &state.Shows[i]
		}
	}
	if found == nil {
		thisRef.running = nil
		thisRef.closeShow()
		return
	}
	thisRef.setShow(found)
}

func (thisRef *deckWindow) setShow(show *deckapi.Show) {
	copied := *show
	thisRef.running = &copied
	if thisRef.show != nil {
		thisRef.show.view.set(copied)
	}
}

// openShow shows the running show in a window of its own, full screen.
func (thisRef *deckWindow) openShow() {
	if thisRef.running == nil {
		return
	}
	if thisRef.show != nil {
		thisRef.show.window.RequestFocus(thisRef.show.view)
		return
	}
	window, err := thisRef.app.application.NewWindow(platform.WindowOptions{Title: thisRef.mirror.Session.Title + " - Slide Show",
		Width: 1280, Height: 720, MinWidth: 320, MinHeight: 180, Headless: thisRef.app.headless})
	if err != nil {
		thisRef.toast(err.Error(), widgets.ToastError)
		return
	}
	s := &showWindow{w: thisRef, window: window, stop: make(chan struct{})}
	s.view = newShowView(thisRef)
	s.view.presenter = thisRef.app.state.Settings.Presenter
	s.view.set(*thisRef.running)
	window.SetContent(s.view)
	window.SetOnCloseRequest(func() bool { thisRef.present(deckapi.ShowEnd); return false })
	if !thisRef.app.headless {
		window.SetFullscreen(true)
	}
	window.RequestFocus(s.view)
	thisRef.show = s
	// the clock and the timer tick
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-ticker.C:
				thisRef.app.application.Post(func() {
					if thisRef.show == s {
						s.view.Invalidate()
					}
				})
			}
		}
	}()
	thisRef.refresh()
}

// closeShow closes the show's window.
func (thisRef *deckWindow) closeShow() {
	s := thisRef.show
	if s == nil {
		return
	}
	thisRef.show = nil
	close(s.stop)
	s.window.Close()
	thisRef.window.RequestFocus(thisRef.view)
}

// showView draws the show: the slide fitted on black, or the presenter
// view; keys and clicks step it (5.4).
type showView struct {
	widget.Base
	w         *deckWindow
	show      deckapi.Show
	told      time.Time // when show was told: the timer counts on from it
	presenter bool
	digits    string // a slide's number typed, then Enter
	notesSize float32
	cache     map[string]*paint2d.Image
}

func newShowView(w *deckWindow) *showView {
	v := &showView{w: w, notesSize: 1.4, cache: map[string]*paint2d.Image{}}
	v.Init(v)
	v.SetWantsFocus(true)
	return v
}

func (thisRef *showView) set(show deckapi.Show) {
	thisRef.show, thisRef.told = show, time.Now()
	thisRef.Invalidate()
}

// Measure fills what it is given.
func (thisRef *showView) Measure(c layout.Constraints) paint2d.Point {
	return c.Constrain(paint2d.Pt(c.MaxW, c.MaxH))
}

// Arrange takes its bounds.
func (thisRef *showView) Arrange(r paint2d.Rect) { thisRef.SetBounds(r) }

// picture is a slide drawn at a width in pixels after done build steps,
// from the window's mirror (cached by its revision).
func (thisRef *showView) picture(index, done int, width int) *paint2d.Image {
	m := thisRef.w.mirror
	if !m.Ready() || index < 0 || index >= m.Editor.Count() || width < 8 {
		return nil
	}
	key := fmt.Sprintf("%d/%d/%d/%d", m.Rev(), index, done, width)
	if img := thisRef.cache[key]; img != nil {
		return img
	}
	if len(thisRef.cache) > 16 {
		thisRef.cache = map[string]*paint2d.Image{}
	}
	e := m.Editor
	opts := edits.Options(e.Doc)
	opts.Building, opts.Done = true, done
	r, err := render.Layout(e.Doc.Deck.Slides[index], e.Styles, opts)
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

// fit is a w × h picture fitted in a box, centred.
func fit(box paint2d.Rect, w, h float32) paint2d.Rect {
	s := min(box.Dx()/w, box.Dy()/h)
	dw, dh := w*s, h*s
	return paint2d.XYWH(box.Min.X+(box.Dx()-dw)/2, box.Min.Y+(box.Dy()-dh)/2, dw, dh)
}

func (thisRef *showView) drawSlide(ctx *paint2d.Context, box paint2d.Rect, index, done int, screen string) {
	e := thisRef.w.mirror.Editor
	sw, sh := e.Size()
	r := fit(box, float32(sw), float32(sh))
	switch screen {
	case "black":
		ctx.DrawRect(r, paint2d.Fill(paint2d.RGB(0, 0, 0)))
		return
	case "white":
		ctx.DrawRect(r, paint2d.Fill(paint2d.RGB(1, 1, 1)))
		return
	}
	scale := float32(1)
	if h := thisRef.Host(); h != nil {
		scale = max(h.Scale(), 1)
	}
	if img := thisRef.picture(index, done, int(math.Ceil(float64(r.Dx()*scale)))); img != nil {
		ctx.DrawImageRect(img, paint2d.XYWH(0, 0, float32(img.Width), float32(img.Height)), r)
	}
}

// elapsed is the show's time now.
func (thisRef *showView) elapsed() (time.Duration, time.Duration) {
	el, on := time.Duration(thisRef.show.ElapsedMS)*time.Millisecond, time.Duration(thisRef.show.OnSlideMS)*time.Millisecond
	if !thisRef.show.Paused {
		since := time.Since(thisRef.told)
		el, on = el+since, on+since
	}
	return el, on
}

func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// Paint draws the slide, the end screen, or the presenter view.
func (thisRef *showView) Paint(ctx *paint2d.Context) {
	b := thisRef.LocalBounds()
	ctx.DrawRect(b, paint2d.Fill(paint2d.RGB(0, 0, 0)))
	if !thisRef.w.mirror.Ready() {
		return
	}
	lk := thisRef.Look()
	f := lk.Font()
	white := paint2d.RGB(1, 1, 1)
	grey := paint2d.RGB(0.7, 0.7, 0.72)
	s := thisRef.show
	if !thisRef.presenter {
		if s.Ended {
			text := "End of slide show. Press Escape to exit."
			f.Draw(ctx, text, paint2d.Pt((b.Dx()-f.Advance(text))/2, b.Dy()/2), grey)
			return
		}
		thisRef.drawSlide(ctx, b, s.Slide, s.Done, s.Screen)
		if thisRef.digits != "" {
			f.Draw(ctx, "Go to slide "+thisRef.digits, paint2d.Pt(16, b.Dy()-f.Height()-12), grey)
		}
		return
	}
	// the presenter view: a bar of times, the slide, the next one, notes
	pad := float32(16)
	el, on := thisRef.elapsed()
	paused := ""
	if s.Paused {
		paused = "  (paused)"
	}
	top := "Presenter view    " + time.Now().Format("15:04") + "    " + clock(el) + paused + "    on this slide " + clock(on)
	ctx.Save()
	ctx.Translate(pad, pad)
	ctx.Scale(1.3, 1.3)
	f.Draw(ctx, top, paint2d.Pt(0, 0), white)
	ctx.Restore()
	barH := f.Height()*1.3 + 2*pad
	left := paint2d.Rect{Min: paint2d.Pt(pad, barH), Max: paint2d.Pt(b.Dx()*0.62, b.Dy()-barH)}
	if s.Ended {
		f.Draw(ctx, "End of slide show", paint2d.Pt(left.Min.X, left.Min.Y+20), grey)
	} else {
		thisRef.drawSlide(ctx, left, s.Slide, s.Done, s.Screen)
	}
	right := paint2d.Rect{Min: paint2d.Pt(b.Dx()*0.62+pad, barH), Max: paint2d.Pt(b.Dx()-pad, b.Dy()-barH)}
	f.Draw(ctx, "Next", paint2d.Pt(right.Min.X, right.Min.Y), grey)
	nextBox := paint2d.Rect{Min: paint2d.Pt(right.Min.X, right.Min.Y+f.Height()+4), Max: paint2d.Pt(right.Max.X, right.Min.Y+right.Dy()*0.4)}
	if s.Next >= 0 {
		thisRef.drawSlide(ctx, nextBox, s.Next, s.NextDone, "")
	} else {
		f.Draw(ctx, "End of slide show", paint2d.Pt(nextBox.Min.X, nextBox.Min.Y+4), grey)
	}
	// the notes, wrapped at their size (A+, A-: + and -)
	y := nextBox.Max.Y + pad
	f.Draw(ctx, "Notes", paint2d.Pt(right.Min.X, y), grey)
	y += f.Height() + 6
	ctx.Save()
	ctx.ClipRect(paint2d.Rect{Min: paint2d.Pt(right.Min.X, y), Max: right.Max})
	ctx.Translate(right.Min.X, y)
	ctx.Scale(thisRef.notesSize, thisRef.notesSize)
	width := right.Dx() / thisRef.notesSize
	ly := float32(0)
	notes := s.Notes
	if notes == "" {
		notes = "(no notes)"
	}
	for _, para := range strings.Split(notes, "\n") {
		for _, line := range f.Wrap(para, width) {
			f.Draw(ctx, line, paint2d.Pt(0, ly), white)
			ly += f.Height() * 1.15
		}
		ly += f.Height() * 0.4
	}
	ctx.Restore()
	where := "Slide " + strconv.Itoa(s.Number) + " of " + strconv.Itoa(s.Total)
	if s.ClicksLeft > 0 {
		where += "   (" + plural(s.ClicksLeft, "build", "builds") + " left)"
	}
	if s.Section != "" {
		where += "   " + s.Section
	}
	help := "Space next · Backspace back · B black · W white · P pause · V slide only · Esc end"
	if thisRef.digits != "" {
		help = "Go to slide " + thisRef.digits + " (Enter)"
	}
	f.Draw(ctx, where, paint2d.Pt(pad, b.Dy()-barH+pad), white)
	f.Draw(ctx, help, paint2d.Pt(b.Dx()-f.Advance(help)-pad, b.Dy()-barH+pad), grey)
}

// KeyPress steps the show (5.4's keys).
func (thisRef *showView) KeyPress(k widget.KeyEvent) bool {
	w := thisRef.w
	alt := k.Mods.Alt()
	switch k.Key {
	case platform.KeySpace, platform.KeyRight, platform.KeyDown, platform.KeyPageDown:
		w.present(deckapi.ShowNext)
	case platform.KeyReturn:
		if thisRef.digits != "" {
			n, _ := strconv.Atoi(thisRef.digits)
			thisRef.digits = ""
			w.presentN(deckapi.ShowGoTo, n)
		} else {
			w.present(deckapi.ShowNext)
		}
	case platform.KeyBackspace, platform.KeyLeft, platform.KeyUp, platform.KeyPageUp:
		if thisRef.digits != "" && k.Key == platform.KeyBackspace {
			thisRef.digits = thisRef.digits[:len(thisRef.digits)-1]
			thisRef.Invalidate()
			return true
		}
		w.present(deckapi.ShowPrev)
	case platform.KeyHome:
		w.presentN(deckapi.ShowGoTo, 1)
	case platform.KeyEnd:
		w.presentN(deckapi.ShowGoTo, thisRef.show.Total)
	case platform.KeyEscape:
		if thisRef.digits != "" {
			thisRef.digits = ""
			thisRef.Invalidate()
			return true
		}
		w.present(deckapi.ShowEnd)
	default:
		if k.Key == platform.FunctionKey(5) && alt {
			thisRef.togglePresenter()
			return true
		}
		switch k.Rune {
		case 'n':
			w.present(deckapi.ShowNext)
		case 'p':
			if thisRef.show.Paused {
				w.present(deckapi.ShowResume)
			} else {
				w.present(deckapi.ShowPause)
			}
		case 'r':
			w.present(deckapi.ShowReset)
		case 'b', '.':
			w.present(deckapi.ShowBlack)
		case 'w', ',':
			w.present(deckapi.ShowWhite)
		case 'v':
			thisRef.togglePresenter()
		case '+', '=':
			thisRef.notesSize = min(thisRef.notesSize*1.15, 4)
			thisRef.Invalidate()
		case '-':
			thisRef.notesSize = max(thisRef.notesSize/1.15, 0.8)
			thisRef.Invalidate()
		default:
			if k.Rune >= '0' && k.Rune <= '9' {
				thisRef.digits += string(k.Rune)
				thisRef.Invalidate()
				return true
			}
			return false
		}
	}
	return true
}

func (thisRef *showView) togglePresenter() {
	thisRef.presenter = !thisRef.presenter
	thisRef.Invalidate()
}

// TakesKey keeps Escape and the arrows (the show's keys).
func (thisRef *showView) TakesKey(k widget.KeyEvent) bool { return true }

// MousePress: a click goes on (the left button), back (the right).
func (thisRef *showView) MousePress(ev widget.MouseEvent) bool {
	thisRef.RequestFocus()
	if ev.Button == platform.ButtonRight {
		thisRef.w.present(deckapi.ShowPrev)
	} else {
		thisRef.w.present(deckapi.ShowNext)
	}
	return true
}

// Describe names the show by its slide, for assistive technology: the
// slide's title, then the notes in the presenter view.
func (thisRef *showView) Describe(n *a11y.Node) {
	n.Role = a11y.RolePane
	s := thisRef.show
	n.Name = "Slide show, slide " + strconv.Itoa(s.Number) + " of " + strconv.Itoa(s.Total)
	if s.Title != "" {
		n.Name += ": " + s.Title
	}
	if thisRef.presenter && s.Notes != "" {
		n.Value = s.Notes
	}
	n.State |= a11y.StateFocusable
}

// keep deck imported for the cache's slides
var _ *deck.Slide
