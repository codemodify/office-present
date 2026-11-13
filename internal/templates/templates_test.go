package templates

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/codemodify/office-present/internal/formats"
	_ "github.com/codemodify/office-shared/fonts/fontstest"
)

// TestShipped checks every template's .xdeck is its sources' (written
// again with OFFICE_PRESENT_UPDATE=1), opens, lays out and draws.
func TestShipped(t *testing.T) {
	update := os.Getenv("OFFICE_PRESENT_UPDATE") == "1"
	for _, tpl := range List {
		built, err := Build(tpl.ID)
		if err != nil {
			t.Fatal(tpl.ID, err)
		}
		if update {
			if err := os.WriteFile(filepath.Join("xdeck", tpl.ID+".xdeck"), built, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		shipped, err := XDeck(tpl.ID)
		if err != nil {
			t.Fatal(tpl.ID, err)
		}
		if !bytes.Equal(built, shipped) {
			t.Errorf("%s: xdeck/%s.xdeck is not its sources' (OFFICE_PRESENT_UPDATE=1 go test ./internal/templates)", tpl.ID, tpl.ID)
		}
		d, err := New(tpl.ID)
		if err != nil {
			t.Fatal(tpl.ID, err)
		}
		if len(d.Deck.Slides) != 4 {
			t.Errorf("%s: %d slides", tpl.ID, len(d.Deck.Slides))
		}
		if Of(d.Styles) != tpl.ID {
			t.Errorf("%s: the theme reads as %q", tpl.ID, Of(d.Styles))
		}
		for _, s := range d.Deck.Slides {
			var out bytes.Buffer
			if _, _, err := formats.Picture(d, s, formats.PNG, 320, &out); err != nil {
				t.Errorf("%s %s: %v", tpl.ID, s.ID(), err)
			}
		}
		if dir := os.Getenv("OFFICE_PRESENT_SHOTS"); dir != "" {
			if _, err := formats.Pictures(d, formats.PNG, dir, "theme-"+tpl.ID, 960); err != nil {
				t.Error(err)
			}
		}
	}
}
