package main

import (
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
		if c.Name == "app.quit" && (len(c.Keys) != 1 || c.Keys[0] != "ctrl+q") {
			t.Fatalf("app.quit keys %v (Ctrl+Q kept, the owner's question)", c.Keys)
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
