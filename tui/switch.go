package main

import (
	"github.com/codemodify/office-present/deckapi"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// The document switcher (the GUI's tabs, the owner 2026-11-13): View >
// Switch Windows lists the open presentations (a dot for changes not saved),
// Enter shows the one chosen; Ctrl+F6 and Ctrl+Shift+F6 show the next and
// the previous.

// switchTitle is a presentation's line in the switcher.
func switchTitle(s deckapi.Session) string {
	if s.Dirty {
		return "• " + s.Title
	}
	return s.Title
}

// shownIndex is the shown presentation's place among the daemon's sessions
// (-1 when none shows).
func (thisRef *tuiApp) shownIndex() int {
	m := thisRef.m()
	for i, s := range thisRef.state.Sessions {
		if m != nil && s.ID == m.Session.ID {
			return i
		}
	}
	return -1
}

// stepDocument shows the next presentation (by 1) or the previous (-1).
func (thisRef *tuiApp) stepDocument(by int) {
	n := len(thisRef.state.Sessions)
	if n < 2 {
		return
	}
	i := (thisRef.shownIndex() + by + n) % n
	thisRef.showDeck(thisRef.state.Sessions[i])
}

// switcher shows the list of open presentations.
func (thisRef *tuiApp) switcher() {
	sessions := append([]deckapi.Session(nil), thisRef.state.Sessions...)
	if len(sessions) == 0 {
		return
	}
	var titles []string
	for _, s := range sessions {
		titles = append(titles, switchTitle(s))
	}
	list := widgets.NewTextList(titles)
	list.SetSelected(max(thisRef.shownIndex(), 0))
	list.SetHeight(ui.Cells(min(len(titles), 12)))
	var dialog *widgets.Dialog
	show := func(i int) {
		dialog.Close()
		if i >= 0 && i < len(sessions) {
			thisRef.showDeck(sessions[i])
		}
	}
	list.OnActivate(show)
	dialog = widgets.ShowDialog(thisRef.app, "Switch Windows", list,
		widgets.NewButton("Show", func() { show(list.Selected()) }), widgets.NewButton("Cancel", func() { dialog.Close() }))
	thisRef.switching = list
	list.Focus()
}
