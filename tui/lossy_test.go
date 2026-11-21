package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// lossy is the daemon with a format that cannot hold all of the deck:
// its SaveAs, unconfirmed, says what would be lost, as the daemon does.
type lossy struct {
	deckapi.Presentations
}

func (thisRef lossy) SaveAs(ctx context.Context, in deckapi.SaveAsInput) (deckapi.SaveResult, error) {
	if !in.Confirm && filepath.Ext(in.Path) == ".odp" {
		return deckapi.SaveResult{Path: in.Path, Format: "odp", Lost: []string{"1 picture inside text (left out)"}}, nil
	}
	return thisRef.Presentations.SaveAs(ctx, in)
}

// TestLossySaveOpensOnKeep: Save As in a format that cannot hold all of the
// document asks, and opens on keeping the Presentation format (the owner,
// 2026-11-20: a lossy save is destructive): Enter saves the .xdeck.
func TestLossySaveOpensOnKeep(t *testing.T) {
	d, app, _ := start(t, 120, nil, false)
	app.api = lossy{app.api}
	dir := t.TempDir()
	d.App.Do(func() { app.saveAsPath(filepath.Join(dir, "out.odp"), false) })
	wait(t, d, "the question", func() bool { d.Settle(); return strings.Contains(d.Screen(), "Save as .odp?") })
	if b, ok := d.App.Focused().(*widgets.Button); !ok || b.Title() != "Keep .xdeck" {
		t.Fatalf("the question opens on %T", d.App.Focused())
	}
	// "Save as" keeps its accent (R363: PrimaryButton beside DefaultButton)
	var save *widgets.Button
	var walk func(w ui.Widget)
	walk = func(w ui.Widget) {
		if b, ok := w.(*widgets.Button); ok && strings.HasPrefix(b.Title(), "Save as") {
			save = b
		}
		for _, child := range ui.NodeOf(w).Children() {
			walk(child)
		}
	}
	layers := d.App.Layers()
	walk(layers[len(layers)-1].Widget())
	if save == nil || !save.Primary() {
		t.Fatalf("Save as drawn plain (found %v)", save != nil)
	}
	d.Press("enter")
	wait(t, d, "kept as .xdeck", func() bool { _, err := os.Stat(filepath.Join(dir, "out.xdeck")); return err == nil })
}
