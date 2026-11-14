package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/appui"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/mirror"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/deckbundle"
	"github.com/codemodify/office-shared/ui/commands"
	rgui "github.com/codemodify/office-shared/ui/ribbon/gui"
	"github.com/codemodify/office-shared/ui/slideedit"
	ui "goframework.io/desktop-ui"
	printing "goframework.io/desktop-ui-print"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// deckWindow is a window showing one deck: the ribbon over the canvas
// (thumbnails, the slide, the notes), the bars above it (compatibility,
// recovered decks, the first run's note, a show running elsewhere), the
// status bar below; and its slide show's window while one runs.
type deckWindow struct {
	app    *guiApp
	window *ui.Window
	// root is what the window shows while the deck's tab is selected
	root   widget.Component
	mirror *mirror.Mirror
	ui     *appui.App
	shell  *rgui.Shell
	body   *widgets.FlexBox
	// pick answers the file dialogs in tests (nil: the dialog)
	pick    func(options widgets.FileDialogOptions, picked func(path string))
	canvas  *widgets.FlexBox // the canvas's place
	view    *slideView
	status  *widgets.StatusBar
	notice  *widgets.Label
	bars    *widgets.FlexBox
	show    *showWindow
	setup   *setupPrompt  // Set Up Slide Show, while it is up
	chart   *chartPrompt  // Edit Data, while it is up
	sorter  *sorterView   // View > Slide Sorter, while it shows
	running *deckapi.Show // the daemon's show of this deck, when one runs
	// presenter is the presenter view's switch (Slide Show > Presenter
	// View), the settings' at first.
	compatDismissed bool
	closing         bool
}

func (thisRef *deckWindow) m() *mirror.Mirror { return thisRef.mirror }

// newDeckWindow makes a session's tab (in the window, made the first
// time).
func (thisRef *guiApp) newDeckWindow(session deckapi.Session) (*deckWindow, error) {
	if err := thisRef.host(); err != nil {
		return nil, err
	}
	window := thisRef.win
	w := &deckWindow{app: thisRef, window: window}
	app, err := appui.Build(w.m, w.hooks())
	if err != nil {
		return nil, err
	}
	w.ui = app
	w.status = widgets.NewStatusBar("Opening…", "", "")
	w.notice = widgets.NewLabel("")
	w.notice.SetVisible(false)
	w.bars = widgets.NewColumn()
	w.canvas = widgets.NewColumn(widgets.NewLabel("Opening " + session.Title + "…"))
	w.body = widgets.NewColumn()
	w.body.Add(w.bars)
	w.body.AddFlex(w.canvas, 1)
	w.body.Add(w.status)
	w.shell = rgui.NewShell(app.Ribbon, w.body, w.page)
	w.shell.OnPrefs = thisRef.prefsChanged
	thisRef.applyPrefs(app.Ribbon)
	// the quick access bar (Present among its buttons: play, R147) and
	// the command search above the ribbon (5.1: PowerPoint keeps them in
	// its title bar; the window's frame is the system's here)
	search := widgets.NewButton("Search (Alt+Q)", func() { w.shell.OpenSearch() })
	search.SetAccessibleName("Search commands")
	top := widgets.NewRow(rgui.NewQuickAccess(w.shell.Ribbon), widgets.NewStretch(), search).WithGap(8).WithPadding(4, 2, 8, 2)
	root := widgets.NewColumn(widgets.NewBox(widgets.BackgroundSurface, top))
	root.AddFlex(w.shell, 1)
	w.root = root
	w.mirror = mirror.Open(session, mirror.Options{
		API:  thisRef.api,
		Post: thisRef.application.Post,
		NewEditor: func(d *deckbundle.Document) (*slideedit.Editor, error) {
			return slideedit.New(d, edits.Options(d))
		},
		Loaded: func(first bool) { w.loaded(first) },
		Failed: func(err error) { w.toast(mirror.ErrorText(err), widgets.ToastError) },
	})
	return w, nil
}

// loaded puts the canvas in the window once the deck came.
func (thisRef *deckWindow) loaded(first bool) {
	if first {
		e := thisRef.mirror.Editor
		thisRef.view = newSlideView(e, thisRef, thisRef.app.clipboard)
		e.OnChange(func(slideedit.Change) { thisRef.refresh() })
		thisRef.canvas.ClearChildren()
		thisRef.canvas.AddFlex(thisRef.view, 1)
		if thisRef.app.current == thisRef {
			thisRef.window.RequestFocus(thisRef.view)
		}
		thisRef.shell.RequestLayout()
	} else if thisRef.view != nil {
		thisRef.view.reloaded()
	}
	if thisRef.show != nil {
		thisRef.show.invalidate()
	}
	if thisRef.sorter != nil {
		thisRef.sorter.Invalidate()
	}
	thisRef.refresh()
}

// refresh shows the session's state: title, bars, status, the ribbon's
// commands.
func (thisRef *deckWindow) refresh() {
	m := thisRef.mirror
	s := m.Session
	title := s.Title
	if s.Imported != "" {
		title += " (imported from ." + s.Imported + ")"
	}
	if s.Dirty {
		title = "• " + title
	}
	if thisRef.app.current == thisRef {
		thisRef.window.SetTitle(title + " - Present")
	}
	thisRef.app.retitle(thisRef)
	thisRef.bars.ClearChildren()
	// the compatibility bar, once (Q1)
	if (len(s.Compat) > 0 || s.Imported != "") && !thisRef.compatDismissed {
		thisRef.bars.Add(thisRef.compatBar(s.Compat, s.Imported))
	}
	if s.Notice != "" {
		thisRef.notice.SetText(s.Notice)
		thisRef.notice.SetVisible(true)
		thisRef.bars.Add(widgets.NewBox(widgets.BackgroundSurfaceAlt, widgets.NewPad(6, thisRef.notice)))
	}
	if bar := thisRef.recoveredBar(); bar != nil {
		thisRef.bars.Add(bar)
	}
	if !thisRef.app.state.Settings.Welcomed && thisRef.app.welcomeShown == thisRef {
		thisRef.bars.Add(thisRef.welcomeBar())
	}
	if thisRef.running != nil && thisRef.show == nil {
		thisRef.bars.Add(thisRef.showBar())
	}
	if m.Ready() {
		e := m.Editor
		layout := e.Slide().Layout()
		for _, l := range appui.Layouts {
			if l.ID == layout {
				layout = l.Label
			}
		}
		theme := ""
		for _, t := range templates.List {
			if t.ID == templates.Of(e.Doc.Styles) {
				theme = "   " + t.Title
			}
		}
		hidden := ""
		if e.Slide().Hidden() {
			hidden = " (hidden)"
		}
		thisRef.status.SetParts("Slide "+strconv.Itoa(e.Index()+1)+" of "+strconv.Itoa(e.Count())+hidden,
			layout+theme, thisRef.formatName(s))
		thisRef.ui.Refresh()
	}
	thisRef.shell.RequestLayout()
	thisRef.shell.Invalidate()
}

func (thisRef *deckWindow) formatName(s deckapi.Session) string {
	for _, f := range thisRef.app.state.Formats {
		if f.ID == s.Format {
			return f.Name + " (" + f.Ext + ")"
		}
	}
	return s.Format
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// compatBar says what the file holds that can't be written back
// exactly; for a file of a format only read (imported: .ppt, .key), that
// it opens read only, and what wasn't read exactly.
func (thisRef *deckWindow) compatBar(lines []string, imported string) widget.Component {
	text := compatText(lines, imported)
	intro := "Saving keeps the file's format. What it holds that this app can't edit or write exactly:"
	if imported != "" {
		intro = "A ." + imported + " file is only read here: Save As writes another format. What it holds that this app can't read or edit exactly:"
	}
	label := widgets.NewLabel(text)
	details := widgets.NewButton("Details", func() {
		message := intro + "\n\n- " + strings.Join(lines, "\n- ")
		if len(lines) == 0 {
			message = "A ." + imported + " file is only read here: Save As writes another format; the original is never written over."
		}
		widgets.ShowMessageBox(thisRef.shell, widgets.MessageBoxOptions{Title: "Compatibility", Kind: widgets.MessageInfo,
			Message: message, Buttons: widgets.ButtonsOK})
	})
	dismiss := widgets.NewButton("Dismiss", func() {
		thisRef.compatDismissed = true
		thisRef.refresh()
	})
	row := widgets.NewRow(label, widgets.NewStretch(), details, dismiss).WithGap(8)
	return widgets.NewBox(widgets.BackgroundSurfaceAlt, widgets.NewPad(6, row))
}

// compatText is the compatibility bar's line: "This .ppt file opens read
// only (Save As writes another format)" for an imported file, with what
// it holds that can't be kept.
func compatText(lines []string, imported string) string {
	text := ""
	if len(lines) > 0 {
		text = lines[0]
		if len(lines) > 1 {
			text += " (and " + strconv.Itoa(len(lines)-1) + " more)"
		}
	}
	switch {
	case imported != "" && text == "":
		return "This ." + imported + " file opens read only (Save As writes another format)."
	case imported != "":
		return "This ." + imported + " file opens read only (Save As writes another format): " + text + "."
	}
	return "This file holds what can't be saved back exactly: " + text + "."
}

// welcomeBar is the first run's note (5.6), shown once.
func (thisRef *deckWindow) welcomeBar() widget.Component {
	label := widgets.NewLabel("This is the simple view. Turn on Advanced (top right) for transitions and animations. Press Alt+Q to find any command, F5 to present.")
	dismiss := widgets.NewButton("Got it", func() {
		settings := thisRef.app.state.Settings
		settings.Welcomed = true
		thisRef.app.setSettings(settings)
	})
	return widgets.NewBox(widgets.BackgroundSurfaceAlt, widgets.NewPad(6, widgets.NewRow(label, widgets.NewStretch(), dismiss).WithGap(8)))
}

// showBar says a show of this deck runs (started in another window, a
// terminal or a browser) and offers it here.
func (thisRef *deckWindow) showBar() widget.Component {
	label := widgets.NewLabel("A slide show of this presentation is running (slide " + strconv.Itoa(thisRef.running.Number) + " of " +
		strconv.Itoa(thisRef.running.Total) + ").")
	join := widgets.NewButton("Show it here", func() { thisRef.openShow() })
	end := widgets.NewButton("End it", func() { thisRef.present(deckapi.ShowEnd) })
	return widgets.NewBox(widgets.BackgroundSurfaceAlt, widgets.NewPad(6, widgets.NewRow(label, widgets.NewStretch(), join, end).WithGap(8)))
}

// recoveredBar lists the decks a crash left (2.8), in the first window.
func (thisRef *deckWindow) recoveredBar() widget.Component {
	list := thisRef.app.state.Recovered
	if len(list) == 0 || thisRef.app.welcomeShown != thisRef {
		return nil
	}
	column := widgets.NewColumn(widgets.NewLabel("Recovered: these presentations had changes that were not saved when the app stopped.")).WithGap(4)
	for _, r := range list {
		r := r
		at := r.At
		if t, err := time.Parse(time.RFC3339, r.At); err == nil {
			at = t.Local().Format("2 Jan 15:04")
		}
		column.Add(widgets.NewRow(widgets.NewLabel(r.Title+"   "+at), widgets.NewStretch(),
			widgets.NewButton("Open", func() { thisRef.app.recover(r.ID, false) }),
			widgets.NewButton("Discard", func() { thisRef.app.recover(r.ID, true) })).WithGap(8))
	}
	return widgets.NewBox(widgets.BackgroundSurfaceAlt, widgets.NewPad(6, column))
}

func (thisRef *deckWindow) toast(text string, kind widgets.ToastKind) {
	widgets.ShowToast(thisRef.shell, text, kind, 5*time.Second)
}

// call runs a call of the daemon's after the edits sent before it.
func (thisRef *deckWindow) call(call func(ctx context.Context) error, done func()) {
	thisRef.mirror.Call(call, func(err error) {
		if err != nil {
			thisRef.toast(mirror.ErrorText(err), widgets.ToastError)
			return
		}
		if done != nil {
			done()
		}
	})
}

// ---- the hooks: the window's own actions -----------------------------------

func (thisRef *deckWindow) hooks() appui.Hooks {
	always := func() bool { return true }
	return appui.Hooks{
		Fonts:    func() []string { return thisRef.app.state.Fonts },
		Generics: func() map[string]string { return thisRef.app.state.Generics },
		Run: map[string]func(){
			"file.new":                func() { thisRef.app.newDeck("") },
			"file.open":               thisRef.open,
			"file.save":               thisRef.save,
			"file.saveas":             func() { thisRef.saveAs("") },
			"file.exportpdf":          func() { thisRef.exportPDF(0, false) },
			"file.handouts":           func() { thisRef.exportPDF(3, false) },
			"file.notespages":         func() { thisRef.exportPDF(0, true) },
			"file.pictures":           thisRef.exportPictures,
			"file.print":              func() { thisRef.print(0, false) },
			"file.close":              thisRef.requestClose,
			"view.switchwindows":      thisRef.app.switchMenu,
			"view.nextwindow":         func() { thisRef.app.stepTab(1) },
			"view.previouswindow":     func() { thisRef.app.stepTab(-1) },
			"file.options":            func() { thisRef.shell.ShowBackstage(false); thisRef.shell.Backstage.Show("options", false) },
			"home.cut":                thisRef.either((*slideView).Cut, (*sorterView).Cut),
			"home.copy":               thisRef.either((*slideView).Copy, (*sorterView).Copy),
			"home.paste":              thisRef.either((*slideView).Paste, (*sorterView).Paste),
			"home.section":            thisRef.section,
			"insert.picture":          thisRef.insertPicture,
			"insert.link":             thisRef.insertLink,
			"slideshow.frombeginning": func() { thisRef.startShow(-1) },
			"slideshow.setup":         func() { thisRef.setUpShow() },
			"chart.editdata":          func() { thisRef.editChart() },
			"view.sorter":             func() { thisRef.setSorter(thisRef.sorter == nil) },
			"view.normal":             func() { thisRef.setSorter(false) },
			"slideshow.fromcurrent": func() {
				if thisRef.mirror.Ready() {
					thisRef.startShow(thisRef.mirror.Editor.Index())
				}
			},
			"slideshow.presenter": func() {
				settings := thisRef.app.state.Settings
				settings.Presenter = !settings.Presenter
				thisRef.app.setSettings(settings)
				if thisRef.show != nil {
					thisRef.show.view.presenter = settings.Presenter
					thisRef.show.arrange() // with two screens, the presenter view's window comes or goes
					thisRef.show.invalidate()
				}
				thisRef.refresh()
			},
			"view.menubar": func() { thisRef.ui.Ribbon.SetMenuBar(!thisRef.ui.Ribbon.Prefs().MenuBar) },
		},
		Checked: map[string]func() bool{
			"slideshow.presenter": func() bool { return thisRef.app.state.Settings.Presenter },
			"view.sorter":         func() bool { return thisRef.sorter != nil },
			"view.normal":         func() bool { return thisRef.sorter == nil },
			"view.menubar":        func() bool { return thisRef.ui.Ribbon.Prefs().MenuBar },
		},
		Enabled: map[string]func() bool{"view.switchwindows": always, "view.nextwindow": always, "view.previouswindow": always, "view.sorter": always, "view.normal": always, "file.new": always, "file.open": always, "file.options": always, "view.menubar": always,
			"slideshow.presenter": always, "slideshow.setup": always,
			"chart.editdata": func() bool { _, ok := thisRef.selectedChart(); return ok }},
	}
}

// setSorter shows the slide sorter in the canvas's place, or the Normal
// view again on the slide the sorter showed.
func (thisRef *deckWindow) setSorter(on bool) {
	if thisRef.view == nil || on == (thisRef.sorter != nil) {
		return
	}
	thisRef.canvas.ClearChildren()
	if on {
		thisRef.mirror.Editor.Select()
		thisRef.sorter = newSorterView(thisRef)
		thisRef.canvas.AddFlex(thisRef.sorter, 1)
		thisRef.window.RequestFocus(thisRef.sorter)
	} else {
		thisRef.sorter = nil
		thisRef.canvas.AddFlex(thisRef.view, 1)
		thisRef.window.RequestFocus(thisRef.view)
	}
	thisRef.shell.RequestLayout()
	thisRef.refresh()
}

// either runs a clipboard command in the view shown: the sorter's on
// slides, the Normal view's on shapes and text.
func (thisRef *deckWindow) either(normal func(*slideView), sorter func(*sorterView)) func() {
	return func() {
		if thisRef.sorter != nil {
			sorter(thisRef.sorter)
			return
		}
		thisRef.withView(normal)
	}
}

func (thisRef *deckWindow) withView(f func(*slideView)) {
	if thisRef.view != nil {
		f(thisRef.view)
	}
}

// deckFilter is the Open dialog's filter: the formats saved and those
// only read (.ppt, .key: they open as imported).
const deckFilter = "*.xdeck *.pptx *.pptm *.potx *.ppsx *.odp *.otp *.fodp *.ppt *.pps *.pot *.key"

func (thisRef *deckWindow) open() {
	thisRef.fileDialog(widgets.FileDialogOptions{Title: "Open", Mode: widgets.FileOpen, Filter: deckFilter, Path: thisRef.folder()},
		func(path string) { thisRef.app.openPath(path) })
}

// folder is where the dialogs start: the deck's folder, else home.
func (thisRef *deckWindow) folder() string {
	if p := thisRef.mirror.Session.Path; p != "" {
		return filepath.Dir(p)
	}
	home, _ := os.UserHomeDir()
	return home
}

// fileDialog asks for a file: the desktop's own dialog where there is
// one, else the toolkit's.
func (thisRef *deckWindow) fileDialog(options widgets.FileDialogOptions, picked func(path string)) {
	if thisRef.pick != nil { // a test answers it
		thisRef.pick(options, picked)
		return
	}
	options.Native = true
	options.OnPick = func(path string) {
		thisRef.app.application.Post(func() { picked(path) })
	}
	widgets.ShowFileDialog(thisRef.shell, options)
}

func (thisRef *deckWindow) save() {
	id := thisRef.mirror.Session.ID
	var result deckapi.SaveResult
	thisRef.call(func(ctx context.Context) (err error) {
		result, err = thisRef.app.api.Save(ctx, deckapi.SessionRef{Session: id})
		return err
	}, func() {
		if result.NeedsSaveAs {
			thisRef.saveAs("")
			return
		}
		thisRef.toast("Saved "+filepath.Base(result.Path), widgets.ToastSuccess)
	})
}

// saveAs asks for a name, then saves; a format that loses part of the
// deck asks first (the keep-format dialog, 2.7).
func (thisRef *deckWindow) saveAs(format string) { thisRef.saveAsThen(format, nil) }

// saveAsThen asks for a name and saves there; then runs once saved (a
// canceled dialog or a failed save runs nothing).
func (thisRef *deckWindow) saveAsThen(format string, then func()) {
	s := thisRef.mirror.Session
	name := strings.TrimSuffix(s.Title, filepath.Ext(s.Title))
	ext := ".xdeck"
	if s.Imported == "" && s.Format != "" {
		format = s.Format
	}
	for _, f := range thisRef.app.state.Formats {
		if f.ID == format {
			ext = f.Ext
		}
	}
	thisRef.fileDialog(widgets.FileDialogOptions{Title: "Save As", Mode: widgets.FileSave, Path: thisRef.folder(), Name: name + ext,
		Filter: "*.xdeck *.pptx *.odp"}, func(path string) { thisRef.saveAsPath(path, false, then) })
}

func (thisRef *deckWindow) saveAsPath(path string, confirm bool, then func()) {
	id := thisRef.mirror.Session.ID
	var result deckapi.SaveResult
	thisRef.call(func(ctx context.Context) (err error) {
		result, err = thisRef.app.api.SaveAs(ctx, deckapi.SaveAsInput{Session: id, Path: path, Confirm: confirm})
		return err
	}, func() {
		if result.Saved {
			thisRef.toast("Saved "+filepath.Base(result.Path), widgets.ToastSuccess)
			if then != nil {
				then()
			}
			return
		}
		if len(result.Lost) > 0 {
			format := thisRef.formatName(deckapi.Session{Format: result.Format})
			widgets.ShowMessageBox(thisRef.shell, widgets.MessageBoxOptions{
				Title: "Save as " + format + "?", Kind: widgets.MessageWarning, Buttons: widgets.ButtonsYesNoCancel,
				Message: format + " can't hold some of this presentation:\n\n- " + strings.Join(result.Lost, "\n- ") +
					"\n\nYes saves as " + format + "; No keeps the Presentation format (.xdeck).",
				OnResult: func(r widgets.MessageResult) {
					switch r {
					case widgets.ResultYes:
						thisRef.saveAsPath(result.Path, true, then)
					case widgets.ResultNo:
						thisRef.saveAsPath(strings.TrimSuffix(result.Path, filepath.Ext(result.Path))+".xdeck", true, then)
					}
				}})
		}
	})
}

// exportPDF writes the slides, handouts (slides a page) or notes pages
// as PDF.
func (thisRef *deckWindow) exportPDF(handouts int, notes bool) {
	s := thisRef.mirror.Session
	stem := strings.TrimSuffix(s.Title, filepath.Ext(s.Title))
	title := "Export as PDF"
	switch {
	case handouts > 0:
		stem += " handouts"
		title = "Export handouts"
	case notes:
		stem += " notes"
		title = "Export notes pages"
	}
	thisRef.fileDialog(widgets.FileDialogOptions{Title: title, Mode: widgets.FileSave, Path: thisRef.folder(), Name: stem + ".pdf", Filter: "*.pdf"},
		func(path string) {
			id := thisRef.mirror.Session.ID
			var result deckapi.ExportResult
			thisRef.call(func(ctx context.Context) (err error) {
				result, err = thisRef.app.api.Export(ctx, deckapi.ExportInput{Session: id, Format: "pdf", Path: path, Handouts: handouts, Notes: notes})
				return err
			}, func() {
				thisRef.toast("Exported "+filepath.Base(result.Path)+", "+plural(result.Pages, "page", "pages"), widgets.ToastSuccess)
			})
		})
}

// exportPictures writes every slide shown as PNG into a folder.
func (thisRef *deckWindow) exportPictures() {
	thisRef.fileDialog(widgets.FileDialogOptions{Title: "Export slides as pictures (PNG) into", Mode: widgets.FileOpenFolder, Path: thisRef.folder()},
		func(path string) {
			id := thisRef.mirror.Session.ID
			var result deckapi.ExportResult
			thisRef.call(func(ctx context.Context) (err error) {
				result, err = thisRef.app.api.Export(ctx, deckapi.ExportInput{Session: id, Format: "png", All: true, Path: path})
				return err
			}, func() {
				thisRef.toast("Exported "+plural(len(result.Files), "picture", "pictures"), widgets.ToastSuccess)
			})
		})
}

// print prints the slides, handouts or notes pages through the system's
// print dialog (desktop-ui-print).
func (thisRef *deckWindow) print(handouts int, notes bool) {
	id, title := thisRef.mirror.Session.ID, thisRef.mirror.Session.Title
	var result deckapi.ExportResult
	thisRef.call(func(ctx context.Context) (err error) {
		result, err = thisRef.app.api.Export(ctx, deckapi.ExportInput{Session: id, Format: "pdf", Handouts: handouts, Notes: notes})
		return err
	}, func() {
		printing.Print(thisRef.window, printing.Job{Title: title, PDF: result.Data, Pages: result.Pages}, func(err error) {
			switch {
			case err == nil:
				thisRef.toast("Sent to the printer", widgets.ToastSuccess)
			case errors.Is(err, printing.ErrCancelled):
			default:
				thisRef.toast("Printing: "+err.Error(), widgets.ToastError)
			}
		})
	})
}

// requestClose closes the window; unsaved changes ask first.
// tabTitle is the deck's tab's words: its title, a dot before it for
// changes not saved.
func (thisRef *deckWindow) tabTitle() string {
	s := thisRef.mirror.Session
	if s.Dirty {
		return "• " + s.Title
	}
	return s.Title
}

func (thisRef *deckWindow) requestClose() {
	if thisRef.closing {
		return
	}
	s := thisRef.mirror.Session
	if !s.Dirty {
		thisRef.close(false)
		return
	}
	widgets.ShowMessageBox(thisRef.shell, widgets.MessageBoxOptions{Title: "Present", Kind: widgets.MessageQuestion,
		Message: "Save changes to “" + s.Title + "”?", Buttons: widgets.ButtonsYesNoCancel,
		OnResult: func(r widgets.MessageResult) {
			switch r {
			case widgets.ResultYes:
				thisRef.saveThenClose()
			case widgets.ResultNo:
				thisRef.close(true)
			default: // Cancel: the window, closing every tab, stays
				thisRef.app.closingAll = false
			}
		}})
}

func (thisRef *deckWindow) saveThenClose() {
	id := thisRef.mirror.Session.ID
	var result deckapi.SaveResult
	thisRef.call(func(ctx context.Context) (err error) {
		result, err = thisRef.app.api.Save(ctx, deckapi.SessionRef{Session: id})
		return err
	}, func() {
		if result.NeedsSaveAs { // a name first; the window closes once saved
			thisRef.saveAsThen("", func() { thisRef.close(false) })
			return
		}
		thisRef.close(false)
	})
}

// close closes the session and the window.
func (thisRef *deckWindow) close(discard bool) {
	thisRef.closing = true
	id := thisRef.mirror.Session.ID
	thisRef.mirror.Call(func(ctx context.Context) error {
		_, err := thisRef.app.api.Close(ctx, deckapi.CloseInput{Session: id, Discard: discard})
		return err
	}, func(err error) {
		if err != nil {
			thisRef.closing = false
			thisRef.toast(mirror.ErrorText(err), widgets.ToastError)
			return
		}
		thisRef.app.closed(thisRef)
	})
}

func (thisRef *deckWindow) insertPicture() {
	thisRef.fileDialog(widgets.FileDialogOptions{Title: "Insert Picture", Mode: widgets.FileOpen, Path: thisRef.folder(), Filter: "*.png *.jpg *.jpeg *.gif"},
		func(path string) {
			data, err := os.ReadFile(path)
			if err != nil {
				thisRef.toast(err.Error(), widgets.ToastError)
				return
			}
			alt := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			thisRef.mirror.Do(deckapi.EditInput{Command: deckapi.CommandPicture, Data: data, Name: filepath.Base(path), Text: alt})
		})
}

func (thisRef *deckWindow) insertLink() {
	if !thisRef.mirror.Ready() || !thisRef.mirror.Editor.Editing() {
		thisRef.toast("Select the text to link first", widgets.ToastWarning)
		return
	}
	widgets.Prompt(thisRef.shell, "Insert Link", "Address", "https://", func(text string, ok bool) {
		if ok && strings.TrimSpace(text) != "" {
			thisRef.mirror.Do(deckapi.EditInput{Command: deckapi.CommandLink, Text: strings.TrimSpace(text)})
		}
	})
}

// section names the section starting at the shown slide ("" removes it).
func (thisRef *deckWindow) section() {
	if !thisRef.mirror.Ready() {
		return
	}
	widgets.Prompt(thisRef.shell, "Section", "The section starting at this slide (empty: none)", thisRef.mirror.Editor.Slide().Section(),
		func(text string, ok bool) {
			if ok {
				thisRef.mirror.Do(deckapi.EditInput{Command: deckapi.CommandSection, Text: strings.TrimSpace(text)})
			}
		})
}

// ---- the backstage's pages --------------------------------------------------

func (thisRef *deckWindow) page(id string) widget.Component {
	title := func(text string) widget.Component { return widgets.NewTitle(text) }
	column := widgets.NewColumn().WithGap(10).WithPad(24)
	switch id {
	case "home", "new":
		column.Add(title("New"))
		column.Add(thisRef.templateButtons())
		if id == "home" {
			column.Add(title("Open presentations"))
			column.Add(thisRef.openList())
		}
	case "open":
		column.Add(title("Open"))
		column.Add(widgets.NewButton("Browse…", thisRef.open))
		column.Add(title("Open presentations"))
		column.Add(thisRef.openList())
	case "info":
		s := thisRef.mirror.Session
		column.Add(title("Info"))
		path := s.Path
		if path == "" {
			path = "not saved yet"
		}
		column.Add(widgets.NewLabel("Title: " + s.Title))
		column.Add(widgets.NewLabel("Location: " + path))
		column.Add(widgets.NewLabel("Format: " + thisRef.formatName(s)))
		column.Add(widgets.NewLabel(plural(s.Slides, "slide", "slides")))
		if len(s.Compat) > 0 {
			column.Add(widgets.NewTitle("Compatibility"))
			for _, line := range s.Compat {
				column.Add(widgets.NewLabel("• " + line))
			}
		}
	case "export":
		column.Add(title("Export"))
		column.Add(widgets.NewButton("Export as PDF…", func() { thisRef.exportPDF(0, false) }))
		column.Add(widgets.NewButton("Handouts, 3 slides a page (PDF)…", func() { thisRef.exportPDF(3, false) }))
		column.Add(widgets.NewButton("Notes pages (PDF)…", func() { thisRef.exportPDF(0, true) }))
		column.Add(widgets.NewButton("Every slide as a picture (PNG)…", thisRef.exportPictures))
		column.Add(widgets.NewLabel("Save a copy in another format, without changing this presentation's own:"))
		for _, f := range thisRef.app.state.Formats {
			if !f.Save {
				continue
			}
			f := f
			column.Add(widgets.NewButton(f.Name+" ("+f.Ext+")…", func() { thisRef.exportCopy(f) }))
		}
	case "print":
		column.Add(title("Print"))
		column.Add(widgets.NewLabel("The system's print dialog chooses the printer, the copies, the pages and the paper, with a preview."))
		column.Add(widgets.NewButton("Print slides…", func() { thisRef.print(0, false) }))
		column.Add(widgets.NewButton("Print handouts (3 slides a page, room for notes)…", func() { thisRef.print(3, false) }))
		column.Add(widgets.NewButton("Print notes pages…", func() { thisRef.print(0, true) }))
	case "options":
		column.Add(title("Options"))
		settings := thisRef.app.state.Settings
		column.Add(widgets.NewCheckbox("Advanced: the full ribbon, every tool (Ctrl+Alt+A)", settings.Advanced, func(on bool) {
			if on {
				thisRef.ui.Ribbon.SetLayer(commands.Advanced)
			} else {
				thisRef.ui.Ribbon.SetLayer(commands.Basic)
			}
		}))
		column.Add(widgets.NewCheckbox("A classic menu bar above the ribbon (in Advanced)", settings.MenuBar, func(on bool) {
			thisRef.ui.Ribbon.SetMenuBar(on)
		}))
		column.Add(widgets.NewCheckbox("Presenter view when a slide show starts (notes, next slide, timer)", settings.Presenter, func(on bool) {
			s := thisRef.app.state.Settings
			s.Presenter = on
			thisRef.app.setSettings(s)
		}))
	default:
		return nil
	}
	return widgets.NewScrollView(column)
}

// templateButtons are Blank and the themes, Blank first (5.6: themes
// first, Keynote's way).
func (thisRef *deckWindow) templateButtons() widget.Component {
	column := widgets.NewColumn().WithGap(6)
	blank := widgets.NewButton("Blank presentation", func() {
		thisRef.shell.HideBackstage()
		thisRef.app.newDeck("")
	})
	column.Add(widgets.NewRow(blank, widgets.NewLabel("One empty title slide (Ctrl+N)"), widgets.NewStretch()).WithGap(10))
	for _, t := range thisRef.app.templates {
		t := t
		column.Add(widgets.NewRow(widgets.NewButton(t.Title, func() {
			thisRef.shell.HideBackstage()
			thisRef.app.newDeck(t.ID)
		}), widgets.NewLabel(t.Description), widgets.NewStretch()).WithGap(10))
	}
	return column
}

// openList are the decks open, each a button to its window.
func (thisRef *deckWindow) openList() widget.Component {
	column := widgets.NewColumn().WithGap(4)
	for _, s := range thisRef.app.state.Sessions {
		s := s
		label := s.Title
		if s.Path != "" {
			label += "   " + filepath.Dir(s.Path)
		}
		column.Add(widgets.NewRow(widgets.NewButton(label, func() {
			thisRef.shell.HideBackstage()
			thisRef.app.want(s.ID)
		}), widgets.NewStretch()))
	}
	return column
}

// exportCopy saves a copy in a format (File > Export).
func (thisRef *deckWindow) exportCopy(f deckapi.Format) {
	s := thisRef.mirror.Session
	name := strings.TrimSuffix(s.Title, filepath.Ext(s.Title)) + f.Ext
	thisRef.fileDialog(widgets.FileDialogOptions{Title: "Save a copy as " + f.Name, Mode: widgets.FileSave, Path: thisRef.folder(), Name: name, Filter: "*" + f.Ext},
		func(path string) {
			id := thisRef.mirror.Session.ID
			thisRef.call(func(ctx context.Context) error {
				_, err := thisRef.app.api.Export(ctx, deckapi.ExportInput{Session: id, Format: f.ID, Path: path})
				return err
			}, func() { thisRef.toast("Saved a copy: "+filepath.Base(path), widgets.ToastSuccess) })
		})
}
