package main

import (
	"context"
	"path/filepath"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/ui/commands"
	rtui "github.com/codemodify/office-shared/ui/ribbon/tui"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
	disk "goframework.io/vfs-source-disk"
)

// fileMenu is File's menu, the GUI's (gui/titlebar.go, goframework R296)
// in cells, no backstage (the owner, 2026-11-15/17): New ▸ (Blank, then
// the templates), Open…, Save, Save as…, Export ▸ (PDF, handouts, notes
// pages, every slide as a picture, then every format a copy can be saved
// in), Print ▸ (slides, handouts, notes pages: printDialog), Settings….
// The open decks are the switcher's (Ctrl+F6).
func (thisRef *tuiApp) fileMenu() rtui.FileOptions {
	return rtui.FileOptions{
		Registry: thisRef.ui.Registry,
		Ribbon:   thisRef.ui.Ribbon,
		Blank:    "Blank presentation",
		Templates: func() []rtui.Choice {
			var out []rtui.Choice
			for _, t := range thisRef.templates {
				out = append(out, rtui.Choice{ID: t.ID, Title: t.Title, Description: t.Description})
			}
			return out
		},
		New: thisRef.newDeck,
		Formats: func() []rtui.Choice {
			var out []rtui.Choice
			for _, f := range exportFormats(thisRef.state.Formats) {
				out = append(out, rtui.Choice{ID: f.ID, Title: f.Name + " (" + f.Ext + ")"})
			}
			return out
		},
		Export: thisRef.export,
		// the GUI's Print menu (gui/titlebar.go)
		Prints: func() []rtui.Choice {
			return []rtui.Choice{{ID: "slides", Title: "Print slides"}, {ID: "handouts", Title: "Print handouts (3 slides a page, room for notes)"},
				{ID: "notes", Title: "Print notes pages"}}
		},
		PrintWhat: thisRef.printDialog,
		Settings:  thisRef.showSettings,
	}
}

// exportFormats are Export's rows, the GUI's (gui/titlebar.go): PDF,
// handouts, notes pages, the pictures, then every format a copy can be
// saved in.
func exportFormats(formats []deckapi.Format) []deckapi.Format {
	out := []deckapi.Format{{ID: "pdf", Name: "PDF", Ext: ".pdf"}, {ID: "handouts", Name: "Handouts, 3 slides a page", Ext: ".pdf"},
		{ID: "notespages", Name: "Notes pages", Ext: ".pdf"}, {ID: "pictures", Name: "Every slide as a picture", Ext: ".png"}}
	for _, f := range formats {
		if f.Save && f.ID != "pdf" {
			out = append(out, f)
		}
	}
	return out
}

// export writes what Export's menu chose (the deck's own file and format
// unchanged).
func (thisRef *tuiApp) export(id string) {
	switch id {
	case "pdf":
		thisRef.exportPDF(0, false)
		return
	case "handouts":
		thisRef.exportPDF(3, false)
		return
	case "notespages":
		thisRef.exportPDF(0, true)
		return
	case "pictures":
		thisRef.exportPictures()
		return
	}
	if thisRef.m() == nil {
		return
	}
	for _, f := range thisRef.state.Formats {
		if f.ID != id {
			continue
		}
		f := f
		thisRef.prompt("Save a copy as "+f.Name, "File name", thisRef.suggested(f.Ext), false, func(path string) {
			sid := thisRef.m().Session.ID
			thisRef.call(func(ctx context.Context) error {
				_, err := thisRef.api.Export(ctx, deckapi.ExportInput{Session: sid, Format: f.ID, Path: path})
				return err
			}, func() { thisRef.notify("Saved a copy: "+filepath.Base(path), widgets.Success) })
		})
		return
	}
}

// showSettings is File › Settings… (the GUI's Settings): General,
// Advanced, the classic menu bar and the presenter view; Appearance, the
// program's theme.
func (thisRef *tuiApp) showSettings() {
	settings := thisRef.state.Settings
	layer := widgets.NewCheckbox("Advanced: the full ribbon, every tool (Ctrl+Alt+A)", settings.Advanced, func(on bool) {
		if on {
			thisRef.ui.Ribbon.SetLayer(commands.Advanced)
		} else {
			thisRef.ui.Ribbon.SetLayer(commands.Basic)
		}
	})
	menuBar := widgets.NewCheckbox("A classic menu bar above the ribbon (in Advanced)", settings.MenuBar, func(on bool) { thisRef.ui.Ribbon.SetMenuBar(on) })
	presenter := widgets.NewCheckbox("Presenter view when a slide show starts (notes, next slide, timer)", settings.Presenter, func(on bool) {
		s := thisRef.state.Settings
		s.Presenter = on
		thisRef.setSettings(s)
	})
	rtui.ShowSettings(thisRef.app, ThemeFile(), ui.Column(layer, menuBar, presenter), func() {
		if thisRef.shell.Focus != nil {
			thisRef.shell.Focus()
		}
	})
}

// themeFileName is the program's own theme, in the app's settings folder.
const themeFileName = "office-present-tui-theme.json"

// ThemeFile is where Settings › Appearance keeps the theme picked:
// ~/.config/office-present/office-present-tui-theme.json on Linux; ""
// where the folder is unknown (the terminal's colours, nothing kept).
func ThemeFile() string {
	places, err := disk.UserPlaces("office-present")
	if err != nil {
		return ""
	}
	return filepath.Join(places.Config, themeFileName)
}

// printDialog is Print (Ctrl+P: the slides; File's Print ▸ the slides,
// handouts or notes pages): the GUI prints through the system's print
// dialog; a terminal has no printer, so the deck is written as the PDF
// the GUI prints, for a PDF viewer to print (as office-sheets' TUI does).
func (thisRef *tuiApp) printDialog(what string) {
	if thisRef.m() == nil {
		return
	}
	words := map[string]string{"slides": "the slides", "handouts": "the handouts (3 slides a page)", "notes": "the notes pages"}[what]
	if words == "" {
		what, words = "slides", "the slides"
	}
	note := widgets.NewLabel("A terminal has no printer: export " + words + " as a PDF, laid out as printed, and print it from a PDF viewer.")
	note.SetWrap(true)
	var dialog *widgets.Dialog
	export := widgets.NewButton("Export as PDF…", func() {
		dialog.Close()
		switch what {
		case "handouts":
			thisRef.exportPDF(3, false)
		case "notes":
			thisRef.exportPDF(0, true)
		default:
			thisRef.exportPDF(0, false)
		}
	})
	export.SetName("print-pdf")
	dialog = widgets.ShowDialog(thisRef.app, "Print", note, export, widgets.NewButton("Cancel", func() { dialog.Close() }))
	dialog.SetWidth(ui.Cells(64))
}

// setPresenter is Slide Show › Presenter View (the GUI's toggle, the
// daemon's Settings.Presenter): a show starts in the presenter view; a
// show running here switches to it, or back.
func (thisRef *tuiApp) setPresenter(on bool) {
	s := thisRef.state.Settings
	s.Presenter = on
	thisRef.setSettings(s)
	if thisRef.show != nil {
		thisRef.show.presenter = on
		thisRef.show.Invalidate()
	}
	thisRef.refresh()
}

// setUpShow is Slide Show › Set Up Slide Show (the GUI's dialog): where
// the slides show (this terminal) and the presenter view; another
// terminal takes the presenter view of its own (--presenter).
func (thisRef *tuiApp) setUpShow() {
	where := widgets.NewLabel("Show the slides on: this terminal, the whole of it.")
	where.SetWrap(true)
	view := widgets.NewCheckbox("Presenter view (the notes, the next slide, the timer)", thisRef.state.Settings.Presenter, nil)
	view.SetName("setup-presenter")
	hint := widgets.NewLabel("With one terminal the presenter view is a switch in the show (V or Alt+F5). For another screen: office-present-tui --presenter in a terminal there.")
	hint.SetWrap(true)
	var dialog *widgets.Dialog
	ok := widgets.NewButton("OK", func() {
		dialog.Close()
		if view.Checked() != thisRef.state.Settings.Presenter {
			thisRef.setPresenter(view.Checked())
		}
	})
	dialog = widgets.ShowDialog(thisRef.app, "Set Up Slide Show", ui.Column(where, view, hint), ok, widgets.NewButton("Cancel", func() { dialog.Close() }))
	dialog.SetWidth(ui.Cells(64))
}
