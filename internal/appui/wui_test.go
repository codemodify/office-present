package appui

import (
	"os"
	"strings"
	"testing"
)

// TestWUICommandsCurrent: the page's commands.ts is what the registry
// and the ribbon make now (go generate ./internal/appui writes it).
func TestWUICommandsCurrent(t *testing.T) {
	want, err := WUICommands()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../wui/web/src/commands.ts")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("wui/web/src/commands.ts is not current: go generate ./internal/appui, then wui/web/build.sh")
	}
}

// TestWUICommandsGUIs: the page knows the GUI's commands, not the
// terminal's own (its notes pane, its preview), and the GUI's key tips.
func TestWUICommandsGUIs(t *testing.T) {
	text, err := WUICommands()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{`"slideshow.setup"`, `"slideshow.presenter"`, `"home.cut"`, `"table.insertrow"`, `"home.newslidegallery":"E"`} {
		if !strings.Contains(text, id) {
			t.Errorf("no %s", id)
		}
	}
	for _, id := range []string{`"view.notes"`, `"view.preview"`} {
		if strings.Contains(text, id) {
			t.Errorf("the terminal's own %s", id)
		}
	}
}
