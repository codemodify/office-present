package main

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/mirror"
	"github.com/codemodify/office-shared/present"
	"github.com/codemodify/office-shared/present/term"
	render "github.com/codemodify/office-shared/render/slide"
	colors "goframework.io/terminal-colors"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
	"goframework.io/terminal/input"
)

// ---- the show in this terminal ------------------------------------------------

// running is the daemon's show of the deck shown, nil when none runs.
func (thisRef *tuiApp) running() *deckapi.Show {
	m := thisRef.m()
	if m == nil {
		return nil
	}
	for i := range thisRef.state.Shows {
		if thisRef.state.Shows[i].Session == m.Session.ID {
			return &thisRef.state.Shows[i]
		}
	}
	return nil
}

// startShow starts the deck's show from a slide (-1: the beginning) and
// shows it here.
func (thisRef *tuiApp) startShow(from int) {
	m := thisRef.m()
	if m == nil || !m.Ready() {
		return
	}
	m.Present(deckapi.ShowStart, from, 0, func(show deckapi.Show, err error) {
		if err != nil {
			thisRef.notify(mirror.ErrorText(err), widgets.Failure)
			return
		}
		thisRef.openShow()
		thisRef.show.set(show)
	})
}

// present steps the show of the deck shown.
func (thisRef *tuiApp) present(action string, n int) {
	m := thisRef.m()
	if m == nil {
		return
	}
	m.Present(action, 0, n, func(show deckapi.Show, err error) {
		if err != nil {
			thisRef.notify(mirror.ErrorText(err), widgets.Warning)
			return
		}
		if action == deckapi.ShowEnd {
			thisRef.closeShow()
			return
		}
		if thisRef.show != nil {
			thisRef.show.set(show)
		}
	})
}

// openShow puts the show over the whole screen.
func (thisRef *tuiApp) openShow() {
	if thisRef.show != nil || thisRef.current == nil {
		return
	}
	// Slide Show › Presenter View on: the show starts in the presenter
	// view (the GUI's with one screen; V or Alt+F5 switches)
	s := &showScreen{t: thisRef, d: thisRef.current, presenter: thisRef.state.Settings.Presenter}
	s.SetFocusable(true)
	s.SetName("slide show")
	if run := thisRef.running(); run != nil {
		s.show, s.told = *run, time.Now()
	}
	s.layer = thisRef.app.Open(s, ui.Over(thisRef.root), ui.Popup)
	s.layer.OnClose(func() {
		if s.ticker != nil {
			s.ticker.Stop()
		}
		if thisRef.show == s {
			thisRef.show = nil
			thisRef.refresh()
		}
	})
	s.ticker = thisRef.app.Every(time.Second, s.Invalidate)
	s.Focus()
	thisRef.show = s
}

func (thisRef *tuiApp) closeShow() {
	if s := thisRef.show; s != nil {
		thisRef.show = nil
		s.layer.Close()
		thisRef.refresh()
	}
}

// showScreen is a slide show over the whole terminal (office-ux.md 5.4,
// Q13): the slide drawn as a picture where the terminal shows pictures
// (terminal-ui speaks kitty's protocol, sixel, iTerm2's or half blocks),
// else its text where it sits on the slide, titles large where the
// terminal sizes text (kitty); a status line under it. The keys are the
// show's.
type showScreen struct {
	ui.Node
	t      *tuiApp
	d      *deckView
	layer  *ui.Layer
	ticker *ui.Timer
	show   deckapi.Show
	told   time.Time
	digits string
	// presenter shows the presenter view in the show's place (the GUI's
	// with one screen: V or Alt+F5 switches)
	presenter bool
	// what was drawn for the key: the slide laid out, its picture
	key     string
	laid    *render.Result
	picture *ui.Picture
}

func (thisRef *showScreen) set(show deckapi.Show) {
	thisRef.show, thisRef.told = show, time.Now()
	thisRef.Invalidate()
}

// state takes the daemon's show from its state: gone, the screen closes.
func (thisRef *showScreen) state(state deckapi.State) {
	for _, s := range state.Shows {
		if s.Session == thisRef.d.mirror.Session.ID {
			thisRef.set(s)
			return
		}
	}
	thisRef.t.closeShow()
}

// Measure takes the screen.
func (thisRef *showScreen) Measure(c ui.Constraints) ui.Size { return c.Max }

func elapsed(show deckapi.Show, told time.Time) time.Duration {
	d := time.Duration(show.ElapsedMS) * time.Millisecond
	if !show.Paused {
		d += time.Since(told)
	}
	return d
}

func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// Paint draws the slide and the status line.
func (thisRef *showScreen) Paint(p *ui.Painter) {
	if thisRef.presenter {
		s := thisRef.show
		paintPresenter(p, &s, thisRef.d.mirror.Session.Title, thisRef.told, thisRef.digits)
		return
	}
	size := p.Size()
	black := ui.Style{Foreground: colors.RGB(230, 230, 230), Background: colors.RGB(0, 0, 0)}
	p.Fill(ui.Rect{Width: size.Width, Height: size.Height}, black)
	s := thisRef.show
	status := "Slide " + strconv.Itoa(s.Number) + "/" + strconv.Itoa(s.Total) + "  " + clock(elapsed(s, thisRef.told)) +
		"   Space next  Backspace back  B black  W white  Esc end"
	if thisRef.digits != "" {
		status = "Go to slide " + thisRef.digits + " (Enter)"
	}
	p.Text(0, size.Height-1, status, ui.Style{Foreground: colors.RGB(150, 150, 150), Background: colors.RGB(0, 0, 0)})
	m := thisRef.d.mirror
	if !m.Ready() || s.Slide < 0 || s.Slide >= m.Editor.Count() {
		return
	}
	if s.Ended {
		p.Text(2, size.Height/2, "End of slide show. Press Escape to exit.", black)
		return
	}
	app := thisRef.App()
	e := m.Editor
	sw, sh := e.Size()
	cell := app.CellSize()
	x, y, w, h := term.Fit(sw, sh, size.Width, size.Height-1, cell.Width, cell.Height)
	key := fmt.Sprintf("%d/%d/%d/%s/%d/%d", m.Rev(), s.Slide, s.Done, s.Screen, w, h)
	if key != thisRef.key {
		thisRef.key, thisRef.picture = key, nil
		opts := edits.Options(e.Doc)
		opts.Building, opts.Done = true, s.Done
		r, err := render.Layout(e.Doc.Deck.Slides[s.Slide], e.Styles, opts)
		if err != nil {
			return
		}
		thisRef.laid = r
	}
	if thisRef.laid == nil {
		return
	}
	if app.Graphics() != input.GraphicsOff {
		if thisRef.picture == nil {
			px := app.PictureSize(w, h)
			screen := present.Normal
			switch s.Screen {
			case "black":
				screen = present.Black
			case "white":
				screen = present.White
			}
			var img image.Image
			img, err := term.Picture(thisRef.laid, max(px.Width, 1), max(px.Height, 1), screen)
			if err != nil {
				return
			}
			thisRef.picture = ui.NewPicture(img, w, h)
		}
		p.Picture(x, y, thisRef.picture)
		return
	}
	// no pictures here: the slide's text where it sits, titles large
	if s.Screen != "" {
		return
	}
	lines := term.Text(thisRef.laid, w, h)
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if line.Text == "" {
			continue
		}
		if line.Heading && p.ScalesText() && i+2 <= len(lines) {
			p.ScaledText(x, y+i, strings.TrimSpace(line.Text), ui.Style{Foreground: colors.RGB(255, 255, 255), Background: colors.RGB(0, 0, 0),
				Attributes: colors.Bold}, 2)
			i++
			continue
		}
		style := black
		if line.Heading {
			style.Attributes = colors.Bold
		}
		p.Text(x, y+i, line.Text, style)
	}
}

// Handle steps the show (5.4's keys).
func (thisRef *showScreen) Handle(ev ui.Event) bool {
	k, ok := ev.(ui.Key)
	if !ok {
		if m, ok := ev.(ui.Mouse); ok && m.Action == input.MousePress {
			thisRef.t.present(deckapi.ShowNext, 0)
			return true
		}
		return false
	}
	if mods := k.Modifiers &^ input.Locks; k.Code == 'v' && mods == 0 || k.Code == input.KeyF5 && mods == input.Alt {
		thisRef.presenter = !thisRef.presenter // the GUI's V and Alt+F5
		thisRef.key, thisRef.picture = "", nil
		thisRef.Invalidate()
		return true
	}
	return showKey(k, &thisRef.digits, thisRef.show, thisRef.Invalidate, func(action string, n int) { thisRef.t.present(action, n) })
}

// showKey is the show's keys, for the show's screen and the presenter's.
func showKey(k ui.Key, digits *string, show deckapi.Show, changed func(), present func(action string, n int)) bool {
	switch k.Code {
	case ' ', input.KeyRight, input.KeyDown, input.KeyPageDown:
		present(deckapi.ShowNext, 0)
	case input.KeyEnter:
		if *digits != "" {
			n, _ := strconv.Atoi(*digits)
			*digits = ""
			present(deckapi.ShowGoTo, n)
		} else {
			present(deckapi.ShowNext, 0)
		}
	case input.KeyBackspace, input.KeyLeft, input.KeyUp, input.KeyPageUp:
		if *digits != "" && k.Code == input.KeyBackspace {
			*digits = (*digits)[:len(*digits)-1]
			changed()
			return true
		}
		present(deckapi.ShowPrev, 0)
	case input.KeyHome:
		present(deckapi.ShowGoTo, 1)
	case input.KeyEnd:
		present(deckapi.ShowGoTo, show.Total)
	case input.KeyEscape:
		if *digits != "" {
			*digits = ""
			changed()
			return true
		}
		present(deckapi.ShowEnd, 0)
	case 'n':
		present(deckapi.ShowNext, 0)
	case 'p':
		if show.Paused {
			present(deckapi.ShowResume, 0)
		} else {
			present(deckapi.ShowPause, 0)
		}
	case 'r':
		present(deckapi.ShowReset, 0)
	case 'b', '.':
		present(deckapi.ShowBlack, 0)
	case 'w', ',':
		present(deckapi.ShowWhite, 0)
	default:
		if k.Code >= '0' && k.Code <= '9' {
			*digits += string(rune(k.Code))
			changed()
			return true
		}
		return false
	}
	return true
}

// ---- the presenter's terminal (--presenter) -------------------------------------

// presenterScreen is a second terminal's presenter view (Q13): the show
// running (the first one the daemon tells), its slide's title and
// number, the next slide's title, the notes, the clock and the times;
// the keys step the show for every screen.
type presenterScreen struct {
	ui.Node
	t      *tuiApp
	show   *deckapi.Show
	title  string
	told   time.Time
	digits string
}

func newPresenterScreen(t *tuiApp) *presenterScreen {
	p := &presenterScreen{t: t}
	p.SetFocusable(true)
	p.SetName("presenter view")
	p.SetHeight(ui.Fill(1))
	t.app.Every(time.Second, p.Invalidate)
	return p
}

func (thisRef *presenterScreen) set(state deckapi.State) {
	thisRef.show = nil
	if len(state.Shows) > 0 {
		show := state.Shows[0]
		thisRef.show, thisRef.told = &show, time.Now()
		for _, s := range state.Sessions {
			if s.ID == show.Session {
				thisRef.title = s.Title
			}
		}
	}
	thisRef.Focus()
	thisRef.Invalidate()
}

// Measure takes the screen.
func (thisRef *presenterScreen) Measure(c ui.Constraints) ui.Size { return c.Max }

func (thisRef *presenterScreen) Paint(p *ui.Painter) {
	paintPresenter(p, thisRef.show, thisRef.title, thisRef.told, thisRef.digits)
}

// paintPresenter draws the presenter view of a show (nil: none runs):
// the presenter's terminal's (--presenter) and the show's own in the
// presenter view (V, Alt+F5).
func paintPresenter(p *ui.Painter, s *deckapi.Show, title string, told time.Time, digits string) {
	size := p.Size()
	th := p.Theme()
	p.Fill(ui.Rect{Width: size.Width, Height: size.Height}, th.Background)
	if s == nil {
		p.Text(1, 1, "Presenter view", th.Title)
		p.Text(1, 3, "Waiting for a slide show to start: F5 in any office-present window.", th.Text)
		return
	}
	paused := ""
	if s.Paused {
		paused = " (paused)"
	}
	top := title + "   " + time.Now().Format("15:04") + "   " + clock(elapsed(*s, told)) + paused
	p.Text(1, 0, top, th.Title)
	where := "Slide " + strconv.Itoa(s.Number) + " of " + strconv.Itoa(s.Total)
	if s.ClicksLeft > 0 {
		where += "   " + strconv.Itoa(s.ClicksLeft) + " builds left"
	}
	if s.Screen != "" {
		where += "   screen: " + s.Screen
	}
	p.Text(1, 1, where, th.Text)
	y := 3
	current := s.Title
	if current == "" {
		current = "(no title)"
	}
	if s.Ended {
		current = "End of slide show"
	}
	if p.ScalesText() && size.Height > 12 {
		p.ScaledText(1, y, current, th.Title, 2)
		y += 2
	} else {
		p.Text(1, y, current, th.Title)
		y++
	}
	next := "Next: end of slide show"
	if s.Next >= 0 {
		next = "Next: " + s.NextTitle
		if s.Next == s.Slide {
			next = "Next: a build on this slide"
		}
	}
	p.Text(1, y+1, next, th.Muted)
	y += 3
	p.Line(0, y, size.Width, false, ui.LineLight, th.Border)
	p.Text(1, y, " notes ", th.Title)
	y++
	notes := s.Notes
	if notes == "" {
		notes = "(no notes)"
	}
	width := max(size.Width-2, 10)
	for _, para := range strings.Split(notes, "\n") {
		for _, line := range wrap(para, width) {
			if y >= size.Height-1 {
				break
			}
			p.Text(1, y, line, th.Text)
			y++
		}
	}
	help := "Space next  Backspace back  B black  W white  P pause  R reset  Esc end"
	if digits != "" {
		help = "Go to slide " + digits + " (Enter)"
	}
	p.Text(1, size.Height-1, help, th.Muted)
}

// wrap breaks text into lines of at most width cells, at spaces.
func wrap(text string, width int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) <= width:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
	}
	return append(out, line)
}

func (thisRef *presenterScreen) Handle(ev ui.Event) bool {
	k, ok := ev.(ui.Key)
	if !ok || thisRef.show == nil {
		if ok && k.Code == 'q' {
			thisRef.t.app.Quit()
			return true
		}
		return false
	}
	id := thisRef.show.Session
	return showKey(k, &thisRef.digits, *thisRef.show, thisRef.Invalidate, func(action string, n int) {
		go func() {
			_, err := thisRef.t.api.Present(context.Background(), deckapi.PresentInput{Session: id, Action: action, N: n})
			if err != nil {
				thisRef.t.app.Do(func() { widgets.Notify(thisRef.t.app, says.Say(mirror.ErrorText(err)), widgets.Warning) })
			}
		}()
	})
}
