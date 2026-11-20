package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
)

// lossy is the daemon with a format that cannot hold all of the deck: its
// SaveAs, unconfirmed, says what would be lost, as the daemon does for
// one (formats.Lost).
type lossy struct {
	deckapi.Presentations
}

func (thisRef lossy) SaveAs(ctx context.Context, in deckapi.SaveAsInput) (deckapi.SaveResult, error) {
	if !in.Confirm && filepath.Ext(in.Path) == ".odp" {
		return deckapi.SaveResult{Path: in.Path, Format: "odp", Lost: []string{"1 picture inside text (left out)"}}, nil
	}
	return thisRef.Presentations.SaveAs(ctx, in)
}

// TestLossySaveOpensOnNo: Save As in a format that cannot hold all of the
// deck asks Yes, No, Cancel and opens on No (the owner, 2026-11-20: a
// lossy save is destructive): Enter keeps the Presentation format.
func TestLossySaveOpensOnNo(t *testing.T) {
	application, app, _ := start(t)
	app.api = lossy{app.api}
	w := app.order[0]
	dir := t.TempDir()
	out := filepath.Join(dir, "out.odp")
	w.saveAsPath(out, false, nil)
	wait(t, application, "the question", func() bool { return w.window.Overlay() != nil })
	focused, ok := w.window.Focus().(*widgets.Button)
	if !ok || focused.Text != "No" {
		t.Fatalf("the question opens on %T %+v, not No", w.window.Focus(), focused)
	}
	w.window.Press(platform.KeyReturn)
	wait(t, application, "kept as .xdeck", func() bool { _, err := os.Stat(filepath.Join(dir, "out.xdeck")); return err == nil })
	if _, err := os.Stat(out); err == nil {
		t.Fatal("Enter wrote the .odp")
	}
}
