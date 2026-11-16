package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/appui"
	"github.com/codemodify/office-present/internal/mirror"
	"github.com/codemodify/office-shared/ui/commands"
	"github.com/codemodify/office-shared/ui/problem"
	"github.com/codemodify/office-shared/ui/ribbon"
	rtui "github.com/codemodify/office-shared/ui/ribbon/tui"
	"github.com/codemodify/office-shared/ui/slideedit"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// tuiApp is the terminal UI: one ribbon over the deck shown, the other
// open decks a page of the backstage away; the show over everything
// while one runs; or, with --presenter, the presenter's screen alone.
type tuiApp struct {
	app       *ui.App
	api       deckapi.Presentations
	state     deckapi.State
	templates []deckapi.Template
	decks     map[string]*deckView
	current   *deckView
	ui        *appui.App
	shell     *rtui.Shell
	root      *ui.Flex
	bars      *ui.Flex
	canvas    *ui.Flex
	status    *widgets.Label
	files     []string
	launched  bool
	wanted    map[string]bool
	// asking is the newest password dialog
	asking    *passwordPrompt
	dismissed map[string]bool // compatibility bars dismissed
	// show is the show's screen while this terminal shows one; presenter
	// is the presenter's screen of --presenter.
	show          *showScreen
	presenterOnly bool
	presenter     *presenterScreen
	// switching is the newest switcher's list (switch.go)
	switching *widgets.List
}

// deckView is an open deck's mirror and its view.
type deckView struct {
	mirror *mirror.Mirror
	view   *slideView
	sorter *sorterView // View > Slide Sorter, while it shows
}

func newTUIApp(app *ui.App, files []string) *tuiApp {
	return &tuiApp{app: app, files: files, decks: map[string]*deckView{}, wanted: map[string]bool{}, dismissed: map[string]bool{}}
}

func (thisRef *tuiApp) m() *mirror.Mirror {
	if thisRef.current == nil {
		return nil
	}
	return thisRef.current.mirror
}

// build makes the screen: the ribbon shell over the bars, the deck and
// the status line, the key hints at the bottom; or the presenter's
// screen.
func (thisRef *tuiApp) build() ui.Widget {
	if thisRef.presenterOnly {
		thisRef.presenter = newPresenterScreen(thisRef)
		thisRef.root = ui.Column(thisRef.presenter)
		return thisRef.root
	}
	a, err := appui.Build(thisRef.m, thisRef.hooks())
	if err != nil {
		panic(err) // the ribbon's description is the app's own: a test fails first
	}
	thisRef.ui = a
	thisRef.bars = ui.Column()
	thisRef.canvas = ui.Column(widgets.NewLabel("Connecting to office-presentd…"))
	thisRef.canvas.SetHeight(ui.Fill(1))
	thisRef.status = widgets.NewLabel("")
	body := ui.Column(thisRef.bars, thisRef.canvas, thisRef.status)
	body.SetHeight(ui.Fill(1))
	thisRef.shell = rtui.NewShell(a.Ribbon, body, thisRef.page)
	thisRef.shell.OnPrefs = thisRef.prefsChanged
	thisRef.shell.SetHeight(ui.Fill(1))
	// closing File gives the keys back to the slide (the pre-try gate)
	thisRef.shell.Focus = func() {
		if d := thisRef.current; d != nil {
			if d.sorter != nil {
				d.sorter.Focus()
			} else if d.view != nil {
				d.view.Focus()
			}
		}
	}
	thisRef.shell.Install(thisRef.app)
	// Ctrl+Q quits, Ctrl+C only copies (the owner, 2026-11-15; as
	// office-sheets): terminal-ui's app.quit takes Ctrl+Q for Ctrl+C
	thisRef.app.Bind("app.quit", "ctrl+q")
	thisRef.root = ui.Column(thisRef.shell, widgets.NewKeyHints())
	return thisRef.root
}

// says words the errors a notice shows (no Go names: the owner,
// 2026-11-15); the terminal is the screen, so nothing is logged.
var says = problem.Words{Doc: "the presentation", Doing: map[string]string{"Edit": "edit the slide"}}

func (thisRef *tuiApp) notify(text string, kind widgets.Kind) {
	if kind != widgets.Info {
		text = says.Say(text)
	}
	widgets.Notify(thisRef.app, text, kind)
}

func (thisRef *tuiApp) connected() {
	go func() {
		templates, err := thisRef.api.Templates(context.Background())
		if err == nil {
			thisRef.app.Do(func() { thisRef.templates = templates })
		}
	}()
}

// show is told the daemon's state.
func (thisRef *tuiApp) showState(state deckapi.State) {
	first := thisRef.state.Formats == nil
	thisRef.state = state
	if thisRef.presenterOnly {
		thisRef.presenter.set(state)
		return
	}
	for _, s := range state.Sessions {
		if thisRef.wanted[s.ID] {
			delete(thisRef.wanted, s.ID)
			thisRef.showDeck(s)
		}
	}
	// decks closed elsewhere
	for id, d := range thisRef.decks {
		found := false
		for _, s := range state.Sessions {
			found = found || s.ID == id
		}
		if !found {
			d.mirror.Close()
			delete(thisRef.decks, id)
			if thisRef.current == d {
				thisRef.current = nil
				if len(state.Sessions) > 0 {
					thisRef.showDeck(state.Sessions[0])
				}
			}
		}
	}
	for _, d := range thisRef.decks {
		d.mirror.State(state)
	}
	if thisRef.show != nil {
		thisRef.show.state(state)
	}
	thisRef.applyPrefs()
	if first && !thisRef.launched {
		thisRef.launched = true
		if len(thisRef.files) == 0 {
			thisRef.newDeck("")
		}
		for _, f := range thisRef.files {
			thisRef.openPath(f)
		}
	}
	thisRef.refresh()
}

// showDeck shows a session, opening its mirror the first time.
func (thisRef *tuiApp) showDeck(s deckapi.Session) {
	d := thisRef.decks[s.ID]
	if d == nil {
		d = &deckView{}
		d.mirror = mirror.Open(s, mirror.Options{API: thisRef.api, Post: thisRef.app.Do,
			Loaded: func(first bool) {
				if first {
					d.view = newSlideView(d.mirror.Editor, d.mirror)
					d.mirror.Editor.OnChange(func(slideedit.Change) { thisRef.refresh() })
					if thisRef.current == d {
						thisRef.place(d)
					}
				} else if d.view != nil {
					d.view.reloaded()
				}
				if thisRef.show != nil {
					thisRef.show.Invalidate()
				}
				thisRef.refresh()
			},
			Failed: func(err error) { thisRef.notify(mirror.ErrorText(err), widgets.Failure) },
		})
		d.mirror.State(thisRef.state)
		thisRef.decks[s.ID] = d
	}
	thisRef.current = d
	if d.view != nil {
		thisRef.place(d)
	}
	thisRef.refresh()
}

// place puts a deck's view in the canvas and the focus on it.
func (thisRef *tuiApp) place(d *deckView) {
	thisRef.canvas.Clear()
	if d.sorter != nil {
		thisRef.canvas.Add(d.sorter)
		d.sorter.Focus()
		return
	}
	thisRef.canvas.Add(d.view)
	d.view.Focus()
}

// setSorter shows the slide sorter in the deck's place, or its Normal
// view again on the slide the sorter showed.
func (thisRef *tuiApp) setSorter(on bool) {
	d := thisRef.current
	if d == nil || d.view == nil || on == (d.sorter != nil) {
		return
	}
	if on {
		d.mirror.Editor.Select()
		d.sorter = newSorterView(d.mirror, func() { thisRef.setSorter(false) })
	} else {
		d.sorter = nil
	}
	thisRef.place(d)
	thisRef.refresh()
}

// refresh shows the deck's state: the bars, the status line, the
// ribbon's commands.
func (thisRef *tuiApp) refresh() {
	if thisRef.status == nil {
		return
	}
	m := thisRef.m()
	thisRef.bars.Clear()
	if m == nil {
		return
	}
	s := m.Session
	if (len(s.Compat) > 0 || s.Imported != "") && !thisRef.dismissed[s.ID] {
		id := s.ID
		thisRef.bars.Add(ui.Row(widgets.NewLabel(compatText(s.Compat, s.Imported)+" "),
			widgets.NewButton("Details", func() { thisRef.details(s.Compat, s.Imported) }),
			widgets.NewButton("Dismiss", func() { thisRef.dismissed[id] = true; thisRef.refresh() })))
	}
	if s.Notice != "" {
		thisRef.bars.Add(widgets.NewLabel(s.Notice))
	}
	if len(thisRef.state.Recovered) > 0 {
		r := thisRef.state.Recovered[0]
		thisRef.bars.Add(ui.Row(widgets.NewLabel("Recovered: "+r.Title+" had unsaved changes "),
			widgets.NewButton("Open", func() { thisRef.recover(r.ID, false) }),
			widgets.NewButton("Discard", func() { thisRef.recover(r.ID, true) })))
	}
	if run := thisRef.running(); run != nil && thisRef.show == nil {
		thisRef.bars.Add(ui.Row(widgets.NewLabel("A slide show runs (slide "+strconv.Itoa(run.Number)+" of "+strconv.Itoa(run.Total)+") "),
			widgets.NewButton("Show it here", func() { thisRef.openShow() }),
			widgets.NewButton("End it", func() { thisRef.present(deckapi.ShowEnd, 0) })))
	}
	title := s.Title
	if s.Imported != "" {
		title += " (imported from ." + s.Imported + ")"
	}
	dirty := ""
	if s.Dirty {
		dirty = " •"
	}
	layer := "Basic"
	if thisRef.ui.Ribbon.Layer() == commands.Advanced {
		layer = "Advanced"
	}
	line := title + dirty
	if m.Ready() {
		e := m.Editor
		line += "   Slide " + strconv.Itoa(e.Index()+1) + "/" + strconv.Itoa(e.Count()) + "   " + e.Slide().Layout()
		thisRef.ui.Refresh()
	}
	thisRef.status.SetText(line + "   " + layer + "   Alt+M new slide   F5 present   Alt+Q search")
}

func moreOf(lines []string) string {
	if len(lines) > 1 {
		return " (and " + strconv.Itoa(len(lines)-1) + " more)"
	}
	return ""
}

// compatText is the compatibility bar's line: for a file of a format
// only read (imported: .ppt, .key), that it opens read only.
func compatText(lines []string, imported string) string {
	text := ""
	if len(lines) > 0 {
		text = lines[0] + moreOf(lines)
	}
	switch {
	case imported != "" && text == "":
		return "This ." + imported + " file opens read only (Save As writes another format)"
	case imported != "":
		return "This ." + imported + " file opens read only (Save As writes another format): " + text
	}
	return "Can't be saved back exactly: " + text
}

func (thisRef *tuiApp) details(lines []string, imported string) {
	intro := "Saving keeps the file's format. What it holds that can't be edited or written exactly:"
	if imported != "" {
		intro = "A ." + imported + " file is only read here: Save As writes another format, the original is never written over."
		if len(lines) > 0 {
			intro += " What it holds that can't be read or edited exactly:"
		}
	}
	text := intro
	if len(lines) > 0 {
		text += "\n- " + strings.Join(lines, "\n- ")
	}
	widgets.Confirm(thisRef.app, "Compatibility", text, []string{"OK"}, nil)
}

// ---- the daemon's calls ------------------------------------------------------

// call runs a call of the daemon's after the deck's edits, then done on
// the UI goroutine; errors are told.
func (thisRef *tuiApp) call(call func(ctx context.Context) error, done func()) {
	finish := func(err error) {
		if err != nil {
			thisRef.notify(mirror.ErrorText(err), widgets.Failure)
			return
		}
		if done != nil {
			done()
		}
	}
	if m := thisRef.m(); m != nil {
		m.Call(call, finish)
		return
	}
	go func() {
		err := call(context.Background())
		thisRef.app.Do(func() { finish(err) })
	}()
}

func (thisRef *tuiApp) want(id string) {
	if id == "" {
		return
	}
	for _, s := range thisRef.state.Sessions {
		if s.ID == id {
			thisRef.showDeck(s)
			return
		}
	}
	thisRef.wanted[id] = true
}

func (thisRef *tuiApp) newDeck(template string) {
	var s deckapi.Session
	thisRef.call(func(ctx context.Context) (err error) {
		s, err = thisRef.api.New(ctx, deckapi.NewInput{Template: template})
		return err
	}, func() { thisRef.want(s.ID) })
}

func (thisRef *tuiApp) openPath(path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	thisRef.openFile(deckapi.OpenInput{Path: path}, nil)
}

func (thisRef *tuiApp) recover(id string, discard bool) {
	var state deckapi.State
	thisRef.call(func(ctx context.Context) (err error) {
		state, err = thisRef.api.Recover(ctx, deckapi.RecoverInput{ID: id, Discard: discard})
		return err
	}, func() {
		if !discard && len(state.Sessions) > 0 {
			thisRef.want(state.Sessions[len(state.Sessions)-1].ID)
		}
	})
}

func (thisRef *tuiApp) setSettings(settings deckapi.Settings) {
	thisRef.state.Settings = settings
	thisRef.call(func(ctx context.Context) error {
		_, err := thisRef.api.SetSettings(ctx, settings)
		return err
	}, nil)
}

// prefsChanged keeps the layer and the menu bar in the daemon's settings
// (Q2: remembered, for every UI).
func (thisRef *tuiApp) prefsChanged(p ribbon.Prefs) {
	settings := thisRef.state.Settings
	advanced := p.Layer == commands.Advanced
	if settings.Advanced == advanced && settings.MenuBar == p.MenuBar {
		return
	}
	settings.Advanced, settings.MenuBar = advanced, p.MenuBar
	thisRef.setSettings(settings)
	thisRef.refresh()
}

func (thisRef *tuiApp) applyPrefs() {
	r := thisRef.ui.Ribbon
	want := ribbon.Prefs{Layer: commands.Basic, Collapsed: r.Prefs().Collapsed, MenuBar: thisRef.state.Settings.MenuBar}
	if thisRef.state.Settings.Advanced {
		want.Layer = commands.Advanced
	}
	if r.Prefs() != want {
		r.ApplyPrefs(want)
	}
}

// ---- the hooks ----------------------------------------------------------------

func (thisRef *tuiApp) hooks() appui.Hooks {
	always := func() bool { return true }
	withView := func(f func(*slideView)) func() {
		return func() {
			if thisRef.current != nil && thisRef.current.view != nil {
				f(thisRef.current.view)
			}
		}
	}
	return appui.Hooks{
		Fonts:    func() []string { return thisRef.state.Fonts },
		Generics: func() map[string]string { return thisRef.state.Generics },
		Run: map[string]func(){
			"file.new":        func() { thisRef.newDeck("") },
			"file.open":       thisRef.open,
			"file.save":       thisRef.save,
			"file.saveas":     thisRef.saveAs,
			"file.exportpdf":  func() { thisRef.exportPDF(0, false) },
			"file.handouts":   func() { thisRef.exportPDF(3, false) },
			"file.notespages": func() { thisRef.exportPDF(0, true) },
			"file.pictures":   thisRef.exportPictures,
			"file.close":      thisRef.closeDeck,
			"file.options": func() {
				thisRef.shell.ShowBackstage(false)
				thisRef.shell.Backstage.Show("options")
			},
			"home.cut":                withView((*slideView).cut),
			"home.copy":               withView((*slideView).copy),
			"home.paste":              withView((*slideView).pasteKey),
			"home.section":            thisRef.section,
			"insert.picture":          thisRef.insertPicture,
			"insert.link":             thisRef.insertLink,
			"chart.editdata":          func() { thisRef.editChart() },
			"slideshow.frombeginning": func() { thisRef.startShow(-1) },
			"slideshow.fromcurrent": func() {
				if m := thisRef.m(); m != nil && m.Ready() {
					thisRef.startShow(m.Editor.Index())
				}
			},
			"view.menubar":        func() { thisRef.ui.Ribbon.SetMenuBar(!thisRef.ui.Ribbon.Prefs().MenuBar) },
			"view.switchwindows":  thisRef.switcher,
			"view.nextwindow":     func() { thisRef.stepDocument(1) },
			"view.previouswindow": func() { thisRef.stepDocument(-1) },
			"view.sorter":         func() { thisRef.setSorter(thisRef.current == nil || thisRef.current.sorter == nil) },
			"view.normal":         func() { thisRef.setSorter(false) },
		},
		Checked: map[string]func() bool{"view.menubar": func() bool { return thisRef.ui.Ribbon.Prefs().MenuBar },
			"view.sorter": func() bool { return thisRef.current != nil && thisRef.current.sorter != nil },
			"view.normal": func() bool { return thisRef.current == nil || thisRef.current.sorter == nil }},
		Enabled: map[string]func() bool{"file.new": always, "file.open": always, "file.options": always, "view.menubar": always,
			"view.switchwindows": always, "view.nextwindow": always, "view.previouswindow": always,
			"chart.editdata": func() bool { _, ok := thisRef.selectedChart(); return ok }},
	}
}

// prompt asks for a line of text in a dialog; empty lines are taken
// when empty is.
func (thisRef *tuiApp) prompt(title, label, initial string, empty bool, done func(string)) {
	field := widgets.NewInput("")
	field.SetText(initial)
	var dialog *widgets.Dialog
	ok := func() {
		text := strings.TrimSpace(field.Text())
		dialog.Close()
		if text != "" || empty {
			done(text)
		}
	}
	field.OnSubmit(func(string) { ok() })
	dialog = widgets.ShowDialog(thisRef.app, title, ui.Column(widgets.NewLabel(label), field),
		widgets.NewButton("OK", ok), widgets.NewButton("Cancel", func() { dialog.Close() }))
	dialog.SetWidth(ui.Cells(64))
	field.Focus()
}

// pick asks for a file (or a folder) in the terminal's file picker.
func (thisRef *tuiApp) pick(title string, mode widgets.FileChoice, done func(path string)) {
	folder := thisRef.folder()
	root := filepath.VolumeName(folder) + string(filepath.Separator)
	rel, err := filepath.Rel(root, folder)
	if err != nil {
		rel = "."
	}
	picker := widgets.NewFilePicker(os.DirFS(root), filepath.ToSlash(rel), mode)
	widgets.ShowFilePicker(thisRef.app, title, picker, func(paths []string) {
		if len(paths) == 1 {
			done(filepath.Join(root, filepath.FromSlash(paths[0])))
		}
	})
}

func (thisRef *tuiApp) folder() string {
	if m := thisRef.m(); m != nil && m.Session.Path != "" {
		return filepath.Dir(m.Session.Path)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	home, _ := os.UserHomeDir()
	return home
}

func (thisRef *tuiApp) open() { thisRef.pick("Open", widgets.ChooseFile, thisRef.openPath) }

func (thisRef *tuiApp) save() {
	m := thisRef.m()
	if m == nil {
		return
	}
	id := m.Session.ID
	var result deckapi.SaveResult
	thisRef.call(func(ctx context.Context) (err error) {
		result, err = thisRef.api.Save(ctx, deckapi.SessionRef{Session: id})
		return err
	}, func() {
		if result.NeedsSaveAs {
			thisRef.saveAs()
			return
		}
		thisRef.notify("Saved "+filepath.Base(result.Path), widgets.Success)
	})
}

func (thisRef *tuiApp) suggested(ext string) string {
	m := thisRef.m()
	name := strings.TrimSuffix(m.Session.Title, filepath.Ext(m.Session.Title))
	if ext == "" {
		ext = ".xdeck"
		if m.Session.Imported == "" {
			for _, f := range thisRef.state.Formats {
				if f.ID == m.Session.Format {
					ext = f.Ext
				}
			}
		}
	}
	return filepath.Join(thisRef.folder(), name+ext)
}

func (thisRef *tuiApp) saveAs() {
	if thisRef.m() == nil {
		return
	}
	thisRef.prompt("Save As", "File name (its extension picks the format: .xdeck .pptx .odp)", thisRef.suggested(""), false,
		func(path string) { thisRef.saveAsPath(path, false) })
}

func (thisRef *tuiApp) saveAsPath(path string, confirm bool) {
	id := thisRef.m().Session.ID
	var result deckapi.SaveResult
	thisRef.call(func(ctx context.Context) (err error) {
		result, err = thisRef.api.SaveAs(ctx, deckapi.SaveAsInput{Session: id, Path: path, Confirm: confirm})
		return err
	}, func() {
		if result.Saved {
			thisRef.notify("Saved "+filepath.Base(result.Path), widgets.Success)
			return
		}
		if len(result.Lost) > 0 {
			widgets.Confirm(thisRef.app, "Save as ."+result.Format+"?", "This format can't hold some of the presentation:\n- "+strings.Join(result.Lost, "\n- "),
				[]string{"Save as ." + result.Format, "Keep .xdeck", "Cancel"}, func(i int) {
					switch i {
					case 0:
						thisRef.saveAsPath(result.Path, true)
					case 1:
						thisRef.saveAsPath(strings.TrimSuffix(result.Path, filepath.Ext(result.Path))+".xdeck", true)
					}
				})
		}
	})
}

func (thisRef *tuiApp) exportPDF(handouts int, notes bool) {
	if thisRef.m() == nil {
		return
	}
	title, suffix := "Export as PDF", ""
	switch {
	case handouts > 0:
		title, suffix = "Export handouts (3 slides a page)", " handouts"
	case notes:
		title, suffix = "Export notes pages", " notes"
	}
	name := strings.TrimSuffix(thisRef.suggested(".pdf"), ".pdf") + suffix + ".pdf"
	thisRef.prompt(title, "File name", name, false, func(path string) {
		id := thisRef.m().Session.ID
		var result deckapi.ExportResult
		thisRef.call(func(ctx context.Context) (err error) {
			result, err = thisRef.api.Export(ctx, deckapi.ExportInput{Session: id, Format: "pdf", Path: path, Handouts: handouts, Notes: notes})
			return err
		}, func() {
			thisRef.notify("Exported "+filepath.Base(result.Path)+", "+strconv.Itoa(result.Pages)+" pages", widgets.Success)
		})
	})
}

func (thisRef *tuiApp) exportPictures() {
	if thisRef.m() == nil {
		return
	}
	folder := strings.TrimSuffix(thisRef.suggested(".png"), ".png")
	thisRef.prompt("Export slides as pictures", "Folder (a PNG a slide)", folder, false, func(path string) {
		id := thisRef.m().Session.ID
		var result deckapi.ExportResult
		thisRef.call(func(ctx context.Context) (err error) {
			result, err = thisRef.api.Export(ctx, deckapi.ExportInput{Session: id, Format: "png", All: true, Path: path})
			return err
		}, func() { thisRef.notify("Exported "+strconv.Itoa(len(result.Files))+" pictures", widgets.Success) })
	})
}

// closeDeck closes the deck shown; unsaved changes ask first.
func (thisRef *tuiApp) closeDeck() {
	m := thisRef.m()
	if m == nil {
		return
	}
	id := m.Session.ID
	closeIt := func(discard bool) {
		thisRef.call(func(ctx context.Context) error {
			_, err := thisRef.api.Close(ctx, deckapi.CloseInput{Session: id, Discard: discard})
			return err
		}, func() {
			if d := thisRef.decks[id]; d != nil {
				d.mirror.Close()
				delete(thisRef.decks, id)
			}
			thisRef.current = nil
			for _, s := range thisRef.state.Sessions {
				if s.ID != id {
					thisRef.showDeck(s)
					return
				}
			}
			thisRef.app.Quit() // the last deck closed
		})
	}
	if !m.Session.Dirty {
		closeIt(false)
		return
	}
	widgets.Confirm(thisRef.app, "Present", "Save changes to “"+m.Session.Title+"”?", []string{"Save", "Don't save", "Cancel"}, func(i int) {
		switch i {
		case 0:
			thisRef.save()
		case 1:
			closeIt(true)
		}
	})
}

func (thisRef *tuiApp) insertLink() {
	m := thisRef.m()
	if m == nil || !m.Ready() || !m.Editor.Editing() {
		thisRef.notify("Select the text to link first", widgets.Warning)
		return
	}
	thisRef.prompt("Insert Link", "Address", "https://", false, func(text string) {
		thisRef.m().Do(deckapi.EditInput{Command: deckapi.CommandLink, Text: text})
	})
}

func (thisRef *tuiApp) insertPicture() {
	if thisRef.m() == nil {
		return
	}
	thisRef.pick("Insert Picture (PNG, JPEG, GIF)", widgets.ChooseFile, func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			thisRef.notify(err.Error(), widgets.Failure)
			return
		}
		alt := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		thisRef.m().Do(deckapi.EditInput{Command: deckapi.CommandPicture, Data: data, Name: filepath.Base(path), Text: alt})
	})
}

func (thisRef *tuiApp) section() {
	m := thisRef.m()
	if m == nil || !m.Ready() {
		return
	}
	thisRef.prompt("Section", "The section starting at this slide (empty: none)", m.Editor.Slide().Section(), true, func(text string) {
		thisRef.m().Do(deckapi.EditInput{Command: deckapi.CommandSection, Text: text})
	})
}

// ---- the backstage's pages ------------------------------------------------------

func (thisRef *tuiApp) page(id string) ui.Widget {
	column := ui.Column()
	add := func(w ui.Widget) { column.Add(w) }
	switch id {
	case "home", "new":
		add(widgets.NewLabel("New"))
		add(widgets.NewButton("Blank presentation", func() { thisRef.shell.HideBackstage(); thisRef.newDeck("") }))
		for _, t := range thisRef.templates {
			t := t
			add(widgets.NewButton(t.Title+" — "+t.Description, func() { thisRef.shell.HideBackstage(); thisRef.newDeck(t.ID) }))
		}
		if id == "home" {
			add(widgets.NewLabel(""))
			add(widgets.NewLabel("Open presentations"))
			thisRef.openList(add)
		}
	case "open":
		add(widgets.NewButton("Browse…", func() { thisRef.shell.HideBackstage(); thisRef.open() }))
		add(widgets.NewLabel("Open presentations"))
		thisRef.openList(add)
	case "info":
		m := thisRef.m()
		if m == nil {
			return nil
		}
		s := m.Session
		path := s.Path
		if path == "" {
			path = "not saved yet"
		}
		add(widgets.NewLabel("Title: " + s.Title))
		add(widgets.NewLabel("Location: " + path))
		add(widgets.NewLabel("Format: ." + s.Format))
		add(widgets.NewLabel(strconv.Itoa(s.Slides) + " slides"))
		for _, line := range s.Compat {
			add(widgets.NewLabel("• " + line))
		}
	case "export":
		add(widgets.NewButton("Export as PDF…", func() { thisRef.shell.HideBackstage(); thisRef.exportPDF(0, false) }))
		add(widgets.NewButton("Handouts, 3 slides a page (PDF)…", func() { thisRef.shell.HideBackstage(); thisRef.exportPDF(3, false) }))
		add(widgets.NewButton("Notes pages (PDF)…", func() { thisRef.shell.HideBackstage(); thisRef.exportPDF(0, true) }))
		add(widgets.NewButton("Every slide as a picture (PNG)…", func() { thisRef.shell.HideBackstage(); thisRef.exportPictures() }))
	case "print":
		add(widgets.NewLabel("Printing is the desktop UI's (its system print dialog); here, export a PDF (slides, handouts or notes pages) and print the file."))
	case "options":
		settings := thisRef.state.Settings
		add(widgets.NewCheckbox("Advanced: the full ribbon (Alt+A)", settings.Advanced, func(on bool) {
			if on {
				thisRef.ui.Ribbon.SetLayer(commands.Advanced)
			} else {
				thisRef.ui.Ribbon.SetLayer(commands.Basic)
			}
		}))
		add(widgets.NewCheckbox("A classic menu bar (in Advanced)", settings.MenuBar, func(on bool) { thisRef.ui.Ribbon.SetMenuBar(on) }))
	default:
		return nil
	}
	return column
}

func (thisRef *tuiApp) openList(add func(ui.Widget)) {
	for _, s := range thisRef.state.Sessions {
		s := s
		add(widgets.NewButton(s.Title, func() { thisRef.shell.HideBackstage(); thisRef.showDeck(s) }))
	}
}
