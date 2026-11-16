package main

import (
	"strings"
	"testing"
)

// TestKeys: Ctrl+Q quits (the hints say ^Q Quit), Ctrl+C only copies;
// Alt+M (shown), Ctrl+Alt+M and Ctrl+M add a slide; no quick access key tips (the owner,
// 2026-11-15).
func TestKeys(t *testing.T) {
	d, app, _ := start(t, 160, nil, false)
	if !strings.Contains(d.Screen(), "^Q Quit") {
		t.Fatalf("the key hints do not say ^Q Quit:\n%s", d.Screen())
	}
	if !strings.Contains(d.Screen(), "Alt+M new slide") {
		t.Fatalf("the status line does not show Alt+M for New slide:\n%s", d.Screen())
	}
	// Alt+M, the key shown; Ctrl+Alt+M and Ctrl+M bound too
	for _, key := range []string{"alt+m", "ctrl+alt+m", "ctrl+m"} {
		before := app.current.mirror.Editor.Count()
		d.Press(key)
		wait(t, d, "a new slide by "+key, func() bool { return app.current.mirror.Editor.Count() == before+1 })
	}
	for _, tip := range app.ui.Ribbon.TabTips() {
		if tip.At.Quick > 0 {
			t.Fatalf("a quick access key tip %q", tip.Text)
		}
	}
}
