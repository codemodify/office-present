package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/ui/commands"
	"github.com/codemodify/office-shared/ui/problem"
	"github.com/codemodify/office-shared/ui/ribbon"
	"github.com/codemodify/office-shared/ui/titlebar"
	ui "goframework.io/desktop-ui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	paint2d "goframework.io/graphics-paint2d"
)

type paint2dPoint = paint2d.Point

// guiApp is the desktop UI: a window a deck, the daemon's state.
type guiApp struct {
	application *ui.Application
	api         deckapi.Presentations
	state       deckapi.State
	templates   []deckapi.Template
	windows     map[string]*deckWindow
	order       []*deckWindow
	// firstWindow is the window made at start, the first deck's.
	firstWindow *ui.Window
	// welcomeShown is the window that shows the recovered decks (the
	// first one).
	welcomeShown *deckWindow
	// files are the files to open at launch; launched once the first
	// state came and they were asked for (or a blank deck, Q6).
	files    []string
	launched bool
	// wanted are sessions asked for (opened, made) whose windows are to
	// come with the state that lists them.
	wanted    map[string]bool
	clipboard clipboard
	headless  bool
	quit      func()
	// prompt is the newest password dialog; waiting the empty content
	// of the window made at start while a dialog shows over it (no deck
	// yet)
	prompt  *passwordPrompt
	waiting *widgets.FlexBox
	// win is the window, tabs its strip of presentations, slot where the
	// shown one goes, current that one; closingAll: the window is
	// closing every tab (closeAll); switching is Switch Windows' menu
	win        *ui.Window
	tabs       *widgets.BrowserTabs
	slot       *widgets.FlexBox
	current    *deckWindow
	closingAll bool
	switching  *widgets.PopupMenu
	// themeFile keeps the theme picked in Settings › Appearance ("": none
	// kept); settings is the Settings dialog while it shows
	themeFile string
	settings  *titlebar.Settings
}

func newGUIApp(application *ui.Application, first *ui.Window, files []string, headless bool) *guiApp {
	a := &guiApp{application: application, firstWindow: first, windows: map[string]*deckWindow{}, files: files,
		wanted: map[string]bool{}, headless: headless, quit: application.Quit}
	if headless {
		a.clipboard = &memClipboard{}
	} else {
		a.clipboard = &platformClipboard{}
	}
	return a
}

func (thisRef *guiApp) windowOptions() platform.WindowOptions { return windowOptions(thisRef.headless) }

// windowOptions are a deck window's.
func windowOptions(headless bool) platform.WindowOptions {
	return platform.WindowOptions{Title: "Present", Width: 1200, Height: 700, MinWidth: 640, MinHeight: 480, Headless: headless}
}

// connected is told a connection was made: the templates read, and at
// the first one, the launch (Q6: straight into a blank deck, or the
// files given).
func (thisRef *guiApp) connected() {
	go func() {
		templates, err := thisRef.api.Templates(context.Background())
		if err == nil {
			thisRef.application.Post(func() { thisRef.templates = templates })
		}
	}()
}

// show is told the daemon's state.
func (thisRef *guiApp) show(state deckapi.State) {
	first := thisRef.state.Formats == nil
	thisRef.state = state
	for _, s := range state.Sessions {
		if thisRef.wanted[s.ID] && thisRef.windows[s.ID] == nil {
			delete(thisRef.wanted, s.ID)
			thisRef.openWindow(s)
		}
	}
	for _, w := range thisRef.order {
		w.mirror.State(state)
		thisRef.applyPrefs(w.ui.Ribbon)
		w.showState(state)
		w.refresh()
	}
	if first && !thisRef.launched {
		thisRef.launched = true
		thisRef.launch()
	}
}

// launch opens the files given, else a blank deck.
func (thisRef *guiApp) launch() {
	if len(thisRef.files) == 0 {
		thisRef.newDeck("")
		return
	}
	for _, f := range thisRef.files {
		thisRef.openPath(f)
	}
}

// openWindow opens a window for a session, or shows its window.
func (thisRef *guiApp) openWindow(s deckapi.Session) {
	if w := thisRef.windows[s.ID]; w != nil {
		thisRef.showTab(w)
		return
	}
	w, err := thisRef.newDeckWindow(s)
	if err != nil {
		thisRef.toast(err.Error())
		return
	}
	thisRef.windows[s.ID] = w
	thisRef.order = append(thisRef.order, w)
	if thisRef.welcomeShown == nil {
		thisRef.welcomeShown = w
	}
	w.mirror.State(thisRef.state)
	thisRef.addTab(w)
}

// want shows a session's window, now or when the state lists it.
func (thisRef *guiApp) want(id string) {
	if id == "" {
		return
	}
	for _, s := range thisRef.state.Sessions {
		if s.ID == id {
			thisRef.openWindow(s)
			return
		}
	}
	thisRef.wanted[id] = true
}

// says words the errors a toast shows (no Go names: the owner,
// 2026-11-15), their whole words on the standard error, the log.
var says = problem.Words{Doc: "the presentation", Doing: map[string]string{"Edit": "edit the slide"},
	Log: func(detail string) { fmt.Fprintln(os.Stderr, "office-present:", detail) }}

func (thisRef *guiApp) toast(text string) {
	if thisRef.current != nil {
		thisRef.current.toast(text, widgets.ToastError)
	} else if len(thisRef.order) > 0 {
		thisRef.order[0].toast(text, widgets.ToastError)
	}
}

func (thisRef *guiApp) newDeck(template string) {
	go func() {
		s, err := thisRef.api.New(context.Background(), deckapi.NewInput{Template: template})
		thisRef.application.Post(func() {
			if err != nil {
				thisRef.toast(err.Error())
				return
			}
			thisRef.want(s.ID)
		})
	}()
}

func (thisRef *guiApp) openPath(path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	thisRef.openFile(deckapi.OpenInput{Path: path}, nil)
}

func (thisRef *guiApp) recover(id string, discard bool) {
	go func() {
		state, err := thisRef.api.Recover(context.Background(), deckapi.RecoverInput{ID: id, Discard: discard})
		thisRef.application.Post(func() {
			if err != nil {
				thisRef.toast(err.Error())
				return
			}
			if !discard {
				// the recovered session is the newest
				if n := len(state.Sessions); n > 0 {
					thisRef.want(state.Sessions[n-1].ID)
				}
			}
		})
	}()
}

func (thisRef *guiApp) setSettings(settings deckapi.Settings) {
	thisRef.state.Settings = settings
	go func() {
		if _, err := thisRef.api.SetSettings(context.Background(), settings); err != nil {
			thisRef.application.Post(func() { thisRef.toast(err.Error()) })
		}
	}()
}

// prefsChanged keeps the layer and the menu bar (Q2: remembered, for
// every UI of the app: the daemon's settings).
func (thisRef *guiApp) prefsChanged(p ribbon.Prefs) {
	settings := thisRef.state.Settings
	advanced := p.Layer == commands.Advanced
	if settings.Advanced == advanced && settings.MenuBar == p.MenuBar {
		return
	}
	settings.Advanced, settings.MenuBar = advanced, p.MenuBar
	thisRef.setSettings(settings)
	for _, w := range thisRef.order {
		thisRef.applyPrefs(w.ui.Ribbon)
	}
}

// applyPrefs gives a ribbon the settings' layer and menu bar.
func (thisRef *guiApp) applyPrefs(r *ribbon.Ribbon) {
	want := ribbon.Prefs{Layer: commands.Basic, Collapsed: r.Prefs().Collapsed, MenuBar: thisRef.state.Settings.MenuBar}
	if thisRef.state.Settings.Advanced {
		want.Layer = commands.Advanced
	}
	if r.Prefs() != want {
		r.ApplyPrefs(want)
	}
}

// closed forgets a closed presentation and its tab; the last one quits
// (the window closes with it); while the window closes every tab, the
// next.
func (thisRef *guiApp) closed(w *deckWindow) {
	delete(thisRef.windows, w.mirror.Session.ID)
	for i, each := range thisRef.order {
		if each == w {
			thisRef.order = append(thisRef.order[:i], thisRef.order[i+1:]...)
			break
		}
	}
	if thisRef.welcomeShown == w {
		thisRef.welcomeShown = nil
		if len(thisRef.order) > 0 {
			thisRef.welcomeShown = thisRef.order[0]
		}
	}
	w.closeShow()
	w.mirror.Close()
	thisRef.removeTab(w)
	if len(thisRef.order) == 0 {
		thisRef.closingAll = false
		thisRef.quit()
		return
	}
	thisRef.closeNext()
}
