package main

import (
	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/ui/commands"
	"github.com/codemodify/office-shared/ui/titlebar"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// The window's title bar (the owner, 2026-11-15, as office-documents'):
// desktop-ui's own frame with office-shared's title bar in its caption, in
// place of the File backstage: New (a menu of the themes), Open, Save
// (held: Save As), Export (a menu: PDF, handouts, notes pages, pictures,
// then each format a copy is saved in), Print (a menu: slides, handouts,
// notes pages, as the backstage's Print page offered), Settings, and the
// Advanced switch at the far end. Each deck's tab has its bar; the window
// shows the shown tab's (showTab). The keys stay the commands': Ctrl+N (a
// blank deck), Ctrl+O, Ctrl+S, F12, Ctrl+P (slides).

// titleBar makes a deck's title bar.
func (thisRef *deckWindow) titleBar() *titlebar.Bar {
	a := thisRef.app
	return titlebar.New(titlebar.Options{
		Registry: thisRef.ui.Registry,
		Ribbon:   thisRef.ui.Ribbon,
		Blank:    "Blank presentation",
		Thing:    "presentation",
		Templates: func() []titlebar.Template {
			var out []titlebar.Template
			for _, t := range a.templates {
				out = append(out, titlebar.Template{ID: t.ID, Title: t.Title, Description: t.Description})
			}
			return out
		},
		New:     a.newDeck,
		Formats: func() []titlebar.Format { return exportFormats(a.state.Formats) },
		Export:  thisRef.export,
		Prints: func() []titlebar.Format {
			return []titlebar.Format{{ID: "slides", Name: "Print slides"}, {ID: "handouts", Name: "Print handouts (3 slides a page, room for notes)"},
				{ID: "notes", Name: "Print notes pages"}}
		},
		PrintWhat: func(id string) {
			switch id {
			case "handouts":
				thisRef.print(3, false)
			case "notes":
				thisRef.print(0, true)
			default:
				thisRef.print(0, false)
			}
		},
		Settings: thisRef.showSettings,
		Search:   func() { thisRef.shell.OpenSearch() },
		More:     thisRef.presentButton(),
	})
}

// presentButton is Present (from the beginning, F5), which was in the
// quick access row: the title bar's after Redo.
func (thisRef *deckWindow) presentButton() []widget.Component {
	reg := thisRef.ui.Registry
	c := reg.Get("slideshow.frombeginning")
	if c == nil {
		return nil
	}
	tip := c.Label
	if k := c.Shortcut(commands.GUI); k != "" {
		tip += " (" + k + ")"
	}
	return []widget.Component{widgets.NewIconButton(style.IconPlay, tip, func() {
		_ = reg.Run("slideshow.frombeginning", commands.ViaButton)
	})}
}

// exportFormats are Export's rows: the backstage's Export page's, PDF and
// its handouts, notes pages, pictures, then every format a copy is saved
// in.
func exportFormats(formats []deckapi.Format) []titlebar.Format {
	out := []titlebar.Format{{ID: "pdf", Name: "PDF", Ext: ".pdf"}, {ID: "handouts", Name: "Handouts, 3 slides a page", Ext: ".pdf"},
		{ID: "notespages", Name: "Notes pages", Ext: ".pdf"}, {ID: "pictures", Name: "Every slide as a picture", Ext: ".png"}}
	for _, f := range formats {
		if f.Save && f.ID != "pdf" {
			out = append(out, titlebar.Format{ID: f.ID, Name: f.Name, Ext: f.Ext})
		}
	}
	return out
}

// export writes what Export's menu chose.
func (thisRef *deckWindow) export(id string) {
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
	for _, f := range thisRef.app.state.Formats {
		if f.ID == id {
			thisRef.exportCopy(f)
			return
		}
	}
}

// showSettings is Settings (the title bar's, and the search's Options):
// General, the backstage's Options page (Advanced, the classic menu bar,
// the presenter view), and Appearance.
func (thisRef *deckWindow) showSettings() {
	a := thisRef.app
	settings := a.state.Settings
	layer := widgets.NewCheckbox("Advanced: the full ribbon, every tool (Ctrl+Alt+A)", settings.Advanced, func(on bool) {
		if on {
			thisRef.ui.Ribbon.SetLayer(commands.Advanced)
		} else {
			thisRef.ui.Ribbon.SetLayer(commands.Basic)
		}
	})
	menuBar := widgets.NewCheckbox("A classic menu bar above the ribbon (in Advanced)", settings.MenuBar, func(on bool) {
		thisRef.ui.Ribbon.SetMenuBar(on)
	})
	presenter := widgets.NewCheckbox("Presenter view when a slide show starts (notes, next slide, timer)", settings.Presenter, func(on bool) {
		s := a.state.Settings
		s.Presenter = on
		a.setSettings(s)
	})
	general := widgets.NewColumn(layer, menuBar, presenter).WithGap(8)
	var shown *titlebar.Settings
	shown = titlebar.ShowSettings(thisRef.shell, a.application, a.themeFile, "Present", general, func() {
		if a.settings == shown {
			a.settings = nil
		}
	})
	a.settings = shown
}
