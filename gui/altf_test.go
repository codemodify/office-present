package main

import (
	"testing"

	"github.com/codemodify/office-shared/ui/commands"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/chrome"
	"goframework.io/desktop-ui/platform"
)

// altF holds Alt, presses F and lets both go, as a person does.
func altF(application *ui.Application, window *ui.Window) {
	window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyAlt, Mods: platform.ModAlt})
	window.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyF, Rune: 'f', Mods: platform.ModAlt})
	window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyF, Rune: 'f', Mods: platform.ModAlt})
	window.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyAlt})
	application.PumpOnce()
}

// TestAltFOpensTheFileMenu (the owner, 2026-11-17): Alt+F from the slide
// drops the ribbon's File menu, the title bar's file actions, without
// starting the key tips; again in Advanced with the classic menu bar on
// (no menu title there takes F); Escape closes it.
func TestAltFOpensTheFileMenu(t *testing.T) {
	application, app, _ := start(t)
	w := app.order[0]
	want := len(w.shell.Ribbon.FileMenu())
	for _, advanced := range []bool{false, true} {
		if advanced {
			w.ui.Ribbon.SetLayer(commands.Advanced)
			w.ui.Ribbon.SetMenuBar(true)
			wait(t, application, "the menu bar", func() bool { return w.shell.MenuBar() != nil })
		}
		w.window.RequestFocus(w.view)
		altF(application, w.window)
		wait(t, application, "the File menu", func() bool {
			pm, ok := w.window.Popup().(*chrome.PopupMenu)
			return ok && len(pm.Items) == want
		})
		if w.shell.Ribbon.KeyTips() != nil {
			t.Fatal("Alt+F started the key tips")
		}
		w.window.Press(platform.KeyEscape)
		wait(t, application, "the menu gone", func() bool { return w.window.Popup() == nil })
	}
}
