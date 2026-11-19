package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	widgets "goframework.io/desktop-ui-widgets"
)

// TestSaveAsStartsInDocuments: Save As and Export of a deck never saved
// start in the user's Documents folder, as user-dirs.dirs names it in the
// user's language, else home; once saved, in the deck's own folder (the
// owner, 2026-11-19). Open is not a save: it keeps its folder. Its own
// HOME, never the owner's.
func TestSaveAsStartsInDocuments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows' Documents is the shell's Known Folder, not under HOME")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	application, app, _ := start(t)
	w := app.order[0]
	var asked []widgets.FileDialogOptions
	var answer string
	w.pick = func(o widgets.FileDialogOptions, picked func(string)) {
		asked = append(asked, o)
		if answer != "" {
			picked(answer)
		}
	}
	last := func() widgets.FileDialogOptions {
		t.Helper()
		if len(asked) == 0 {
			t.Fatal("no dialog")
		}
		return asked[len(asked)-1]
	}

	w.saveAs("")
	if o := last(); o.Title != "Save As" || o.Path != home {
		t.Errorf("no Documents folder: %q starts in %q, want home %q", o.Title, o.Path, home)
	}
	documents := filepath.Join(home, "Documents")
	if err := os.Mkdir(documents, 0o700); err != nil {
		t.Fatal(err)
	}
	w.saveAs("")
	if o := last(); o.Path != documents {
		t.Errorf("Save As starts in %q, want %q", o.Path, documents)
	}
	w.exportPDF(0, false)
	if o := last(); o.Path != documents {
		t.Errorf("%s starts in %q, want %q", o.Title, o.Path, documents)
	}
	if runtime.GOOS != "darwin" { // macOS keeps ~/Documents whatever the language
		config := os.Getenv("XDG_CONFIG_HOME") // start's own
		if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/Dokumente\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		german := filepath.Join(home, "Dokumente")
		if err := os.Mkdir(german, 0o700); err != nil {
			t.Fatal(err)
		}
		w.saveAs("")
		if o := last(); o.Path != german {
			t.Errorf("Dokumente: Save As starts in %q, want %q", o.Path, german)
		}
	}

	elsewhere := t.TempDir()
	answer = filepath.Join(elsewhere, "kept.xdeck")
	w.saveAs("")
	wait(t, application, "saved", func() bool { return w.mirror.Session.Path != "" && !w.mirror.Session.Dirty })
	answer = ""
	w.saveAs("")
	if o := last(); o.Path != elsewhere {
		t.Errorf("a saved deck: Save As starts in %q, want its folder %q", o.Path, elsewhere)
	}
	w.exportPDF(0, false)
	if o := last(); o.Path != elsewhere {
		t.Errorf("a saved deck: %s starts in %q, want %q", o.Title, o.Path, elsewhere)
	}
}
