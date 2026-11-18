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
	if want := []string{"New", "Open…", "Save", "Save as…", "Export", "", "Settings…"}; !slices.Equal(titles, want) {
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
