package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestSaveAsStartsInDocuments: the names Save As, Export and Save a copy
// suggest for a deck never saved are in the user's Documents folder, as
// user-dirs.dirs names it in the user's language, else home; once saved,
// in the deck's own folder, as the GUI's dialogs (the owner, 2026-11-19).
// Its own HOME, never the owner's.
func TestSaveAsStartsInDocuments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows' Documents is the shell's Known Folder, not under HOME")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	d, app, _ := start(t, 110, nil, false)
	in := func(what, ext, want string) {
		t.Helper()
		got := app.suggested(ext)
		if filepath.Dir(got) != want || filepath.Ext(got) != ext && ext != "" {
			t.Errorf("%s: %q, want it in %q", what, got, want)
		}
	}
	in("no Documents folder", "", home)
	documents := filepath.Join(home, "Documents")
	if err := os.Mkdir(documents, 0o700); err != nil {
		t.Fatal(err)
	}
	in("Save As", "", documents)
	in("Export as PDF", ".pdf", documents)
	if runtime.GOOS != "darwin" { // macOS keeps ~/Documents whatever the language
		if err := os.MkdirAll(filepath.Join(home, ".config"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".config", "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/Documenti\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		italian := filepath.Join(home, "Documenti")
		if err := os.Mkdir(italian, 0o700); err != nil {
			t.Fatal(err)
		}
		in("Documenti", "", italian)
	}

	elsewhere := t.TempDir()
	app.saveAsPath(filepath.Join(elsewhere, "kept.xdeck"), false)
	wait(t, d, "saved", func() bool { return app.m() != nil && app.m().Session.Path != "" })
	in("a saved deck", "", elsewhere)
	in("a saved deck's PDF", ".pdf", elsewhere)
}
