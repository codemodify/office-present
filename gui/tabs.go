package main

import (
	widgets "goframework.io/desktop-ui-widgets"
	paint2d "goframework.io/graphics-paint2d"
)

// Presentations open as tabs of one window (the owner, 2026-11-13): the strip
// across the top names each presentation (a dot for changes not saved), its
// close button and a middle click close it as Ctrl+W does (asking to save
// a changed one), Ctrl+Tab and Ctrl+Shift+Tab (Ctrl+F6, Ctrl+Shift+F6)
// step through them, File > New and Open add a tab. A slide show keeps its own windows. Closing the window
// closes every tab, asking for each changed one; closing the last tab
// quits, as closing the last window did.

// host makes the window the tabs live in, once: the window made at start
// (else a new one), its content the strip over the shown presentation.
func (thisRef *guiApp) host() error {
	if thisRef.win != nil {
		return nil
	}
	window := thisRef.firstWindow
	thisRef.firstWindow, thisRef.waiting = nil, nil
	if window == nil {
		var err error
		if window, err = thisRef.application.NewWindow(thisRef.windowOptions()); err != nil {
			return err
		}
	}
	thisRef.win = window
	thisRef.tabs = widgets.NewBrowserTabs()
	thisRef.tabs.SetAccessibleName("Open presentations")
	thisRef.tabs.OnSelect = func(i int) {
		if w, ok := thisRef.tabs.Tab(i).Data.(*deckWindow); ok {
			thisRef.showTab(w)
		}
	}
	thisRef.tabs.OnClose = func(i int) {
		if w, ok := thisRef.tabs.Tab(i).Data.(*deckWindow); ok {
			thisRef.tabs.Select(i)
			w.requestClose()
		}
	}
	thisRef.tabs.OnNew = func() { thisRef.newDeck("") }
	thisRef.slot = widgets.NewColumn()
	root := widgets.NewColumn(thisRef.tabs)
	root.AddFlex(thisRef.slot, 1)
	window.SetContent(root)
	window.SetOnCloseRequest(func() bool { thisRef.closeAll(); return false })
	return nil
}

// addTab gives a presentation its tab and shows it.
func (thisRef *guiApp) addTab(w *deckWindow) {
	thisRef.tabs.Select(thisRef.tabs.AddTab(widgets.BrowserTab{Title: w.tabTitle(), Data: w}))
	thisRef.showTab(w)
}

// tabOf is a presentation's tab, -1 when it has none.
func (thisRef *guiApp) tabOf(w *deckWindow) int {
	if thisRef.tabs == nil {
		return -1
	}
	for i := 0; i < thisRef.tabs.Len(); i++ {
		if thisRef.tabs.Tab(i).Data == w {
			return i
		}
	}
	return -1
}

// showTab puts a presentation in the window, below the strip.
func (thisRef *guiApp) showTab(w *deckWindow) {
	if i := thisRef.tabOf(w); i >= 0 && thisRef.tabs.Selected() != i {
		thisRef.tabs.Select(i) // OnSelect comes back here
		return
	}
	if thisRef.current == w && thisRef.slot.Children() != nil {
		return
	}
	thisRef.current = w
	w.bar.Attach(thisRef.win) // the shown deck's title bar
	thisRef.slot.ClearChildren()
	thisRef.slot.AddFlex(w.root, 1)
	thisRef.slot.RequestLayout()
	w.refresh()
	if w.view != nil {
		thisRef.win.RequestFocus(w.view)
	}
}

// stepTab shows the next presentation's tab (by 1) or the previous (-1).
func (thisRef *guiApp) stepTab(by int) {
	if thisRef.tabs == nil || thisRef.tabs.Len() < 2 {
		return
	}
	if by < 0 {
		thisRef.tabs.SelectPrev()
	} else {
		thisRef.tabs.SelectNext()
	}
}

// retitle writes a presentation's tab: its title, a dot for changes.
func (thisRef *guiApp) retitle(w *deckWindow) {
	if i := thisRef.tabOf(w); i >= 0 {
		tab := thisRef.tabs.Tab(i)
		if title := w.tabTitle(); tab.Title != title {
			tab.Title, tab.Tip = title, w.mirror.Session.Path
			thisRef.tabs.SetTab(i, tab)
		}
	}
}

// removeTab takes a closed presentation's tab away and shows a neighbour.
func (thisRef *guiApp) removeTab(w *deckWindow) {
	i := thisRef.tabOf(w)
	if i < 0 {
		return
	}
	thisRef.tabs.RemoveTab(i)
	if thisRef.current == w {
		thisRef.current = nil
		thisRef.slot.ClearChildren()
		if n := thisRef.tabs.Len(); n > 0 {
			if next, ok := thisRef.tabs.Tab(thisRef.tabs.Selected()).Data.(*deckWindow); ok {
				thisRef.showTab(next)
			}
		}
	}
}

// closeAll closes every tab (the window's close button): the unchanged
// at once, then each changed one shown and asked about in turn; Cancel
// stops it.
func (thisRef *guiApp) closeAll() {
	thisRef.closingAll = true
	thisRef.closeNext()
}

func (thisRef *guiApp) closeNext() {
	if !thisRef.closingAll {
		return
	}
	if len(thisRef.order) == 0 {
		thisRef.closingAll = false
		return
	}
	for _, w := range thisRef.order {
		if !w.mirror.Session.Dirty && !w.closing {
			w.requestClose()
			return
		}
	}
	w := thisRef.order[0]
	thisRef.showTab(w)
	w.requestClose()
}

// switchMenu is View > Switch Windows: the open presentations in a menu
// under the strip, the shown one checked.
func (thisRef *guiApp) switchMenu() {
	if thisRef.tabs == nil {
		return
	}
	var items []*widgets.MenuItem
	for i := 0; i < thisRef.tabs.Len(); i++ {
		w, ok := thisRef.tabs.Tab(i).Data.(*deckWindow)
		if !ok {
			continue
		}
		items = append(items, &widgets.MenuItem{Text: w.tabTitle(), Subtitle: w.mirror.Session.Path, Checked: w == thisRef.current,
			RadioGroup: "presentations", OnClick: func() { thisRef.showTab(w) }})
	}
	r := thisRef.tabs.Bounds()
	thisRef.switching = widgets.ShowContextMenu(thisRef.tabs, paint2d.Point{X: r.Min.X + 8, Y: r.Max.Y}, items...)
}
