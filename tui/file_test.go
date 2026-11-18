package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestFileMenu: File is the GUI's File menu (goframework R296), no
// backstage: the same rows in its order (no Print: the GUI's), Alt+F drops
// it, Export lists the PDFs and the pictures, Settings… has General
// (the presenter view too) and Appearance.
func TestFileMenu(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	d, app, _ := start(t, 140, nil, false)
	if app.ui.Ribbon.Backstage != nil || app.shell.BackstageShown() {
		t.Fatal("a backstage")
	}
	var titles []string
	for _, it := range app.shell.Ribbon.FileMenu() {
		titles = append(titles, it.Title)
		if it.Title == "Export" {
			var subs []string
			for _, sub := range it.Submenu {
				subs = append(subs, sub.Title)
			}
			if len(subs) < 5 || !strings.HasPrefix(subs[0], "PDF") || !strings.HasPrefix(subs[1], "Handouts") || !strings.HasPrefix(subs[3], "Every slide") {
				t.Fatalf("Export %q", subs)
			}
		}
	}
	if want := []string{"New", "Open…", "Save", "Save as…", "Export", "Print", "", "Settings…"}; !slices.Equal(titles, want) {
		t.Fatalf("rows %q, want %q", titles, want)
	}
	d.Press("alt+f")
	d.Settle()
	screen := shot(t, d, "tui-file-menu")
	if len(d.App.Layers()) != 1 || !strings.Contains(screen, "Settings…") {
		t.Fatalf("Alt+F:\n%s", screen)
	}
	d.Press("escape")
	d.Advance(100 * time.Millisecond)
	d.Settle()
	// Print ▸ handouts: the PDF a viewer prints, a terminal having no
	// printer (as office-sheets' TUI)
	for _, it := range app.shell.Ribbon.FileMenu() {
		if it.Title == "Print" {
			if len(it.Submenu) != 3 || !strings.HasPrefix(it.Submenu[1].Title, "Print handouts") {
				t.Fatalf("Print %+v", it.Submenu)
			}
			it.Submenu[1].Run()
		}
	}
	d.Settle()
	if screen := shot(t, d, "tui-print"); !strings.Contains(screen, "the handouts") || !strings.Contains(screen, "Export as PDF…") {
		t.Fatalf("Print handouts:\n%s", screen)
	}
	pdf := filepath.Join(t.TempDir(), "handouts.pdf")
	d.Press("enter") // the dialog's first button, Export as PDF…
	d.Settle()
	d.Press("end", "ctrl+u")
	d.Type(pdf)
	d.Press("enter")
	wait(t, d, "the handouts printed", func() bool { _, err := os.Stat(pdf); return err == nil })
	for _, it := range app.shell.Ribbon.FileMenu() {
		if it.Title == "Settings…" {
			it.Run()
		}
	}
	d.Settle()
	screen = shot(t, d, "tui-settings")
	for _, want := range []string{"General", "Appearance", "Advanced", "menu bar", "Presenter view"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("no %q:\n%s", want, screen)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "office-present", themeFileName)); err == nil {
		t.Fatal("a theme file written with nothing picked")
	}
}
