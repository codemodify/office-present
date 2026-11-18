package main

import (
	"goframework.io/terminal-ui/uitest"
	"strings"
	"testing"
)

// TestKeys: the GUI's keys alone (the owner, 2026-11-18): Ctrl+M adds a
// slide (Alt+M only where the terminal can't send Ctrl+M), Ctrl+Q quits
// (kept until the owner decides; Ctrl+C copies), no key hints and no
// status-line hints (the GUI shows none), the title bar's tools in the tab
// row; no quick access key tips (the owner, 2026-11-15).
func TestKeys(t *testing.T) {
	d, app, _ := start(t, 160, nil, false)
	scr := d.Screen()
	if strings.Contains(scr, "Quit") || strings.Contains(scr, "new slide") || strings.Contains(scr, "Alt+Q") {
		t.Fatalf("hints the GUI has not:\n%s", scr)
	}
	if !strings.Contains(d.Lines()[0], "Undo Redo Present Search Advanced Settings") {
		t.Fatalf("the title bar's tools:\n%s", scr)
	}
	before := app.current.mirror.Editor.Count()
	d.Press("ctrl+m")
	wait(t, d, "a new slide by Ctrl+M", func() bool { return app.current.mirror.Editor.Count() == before+1 })
	for _, c := range d.App.Commands() {
		if c.Name == "app.quit" && strings.Join(c.Keys, " ") != "ctrl+q alt+x" {
			t.Fatalf("app.quit keys %v (Ctrl+Q kept and Alt+X, the owner 2026-11-18)", c.Keys)
		}
		if (c.Name == "app.redraw" || c.Name == "app.suspend") && len(c.Keys) > 0 {
			t.Fatalf("%s keeps the terminal's own %v", c.Name, c.Keys)
		}
		for _, k := range c.Keys {
			if k == "alt+m" || k == "alt+a" || k == "ctrl+alt+m" {
				t.Fatalf("%s keeps the TUI's own %s", c.Name, k)
			}
		}
	}
	for _, tip := range app.ui.Ribbon.TabTips() {
		if tip.At.Quick > 0 {
			t.Fatalf("a quick access key tip %q", tip.Text)
		}
	}
}

// TestAltXQuits: Alt+X quits the terminal UI from the slide (the owner,
// 2026-11-18: every TUI's quit; no GUI key of the app takes it), as
// Ctrl+Q; Ctrl+C does not.
func TestAltXQuits(t *testing.T) {
	d, _, _ := start(t, 160, nil, false)
	d.Press("ctrl+c")
	d.Settle()
	if quit(d) {
		t.Fatal("Ctrl+C quit")
	}
	d.Press("alt+x")
	d.Wait(func() bool { return quit(d) })
}

// quit tells the terminal UI has ended.
func quit(d *uitest.Driver) bool {
	select {
	case <-d.App.Done():
		return true
	default:
		return false
	}
}
