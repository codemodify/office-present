package main

import (
	"os"

	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/templates"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheDefaultOriginsAreTheWebUIs(t *testing.T) {
	got, err := origins(WUI{Listen: "127.0.0.1:50211", Hosts: []string{"slides.lan:50211"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"http://127.0.0.1:50211", "http://localhost:50211", "http://slides.lan:50211"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
	if _, err := origins(WUI{Listen: "127.0.0.1:50211", Hosts: []string{"http://slides.lan"}}); err == nil {
		t.Error("a name that is not a Host value: no error")
	}
}

func TestConvertCommand(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "talk.xdeck")
	d, err := templates.New("plain")
	if err != nil {
		t.Fatal(err)
	}
	if err := formats.WriteFile(d, formats.XDeck, in); err != nil {
		t.Fatal(err)
	}
	if code := convert([]string{in, filepath.Join(dir, "talk.pptx")}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if code := convert([]string{"--handouts", "6", in, filepath.Join(dir, "handouts.pdf")}); code != 0 {
		t.Fatalf("handouts: exit %d", code)
	}
	out := filepath.Join(dir, "out")
	if code := convert([]string{"--to", "pdf", "--out", out, in, filepath.Join(dir, "talk.pptx")}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	data, err := os.ReadFile(filepath.Join(out, "talk.pdf"))
	if err != nil || !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("talk.pdf: %v", err)
	}
	if code := convert([]string{"--to", "png", "--out", out, in}); code != 0 {
		t.Fatalf("png: exit %d", code)
	}
	if pics, _ := filepath.Glob(filepath.Join(out, "talk", "talk-*.png")); len(pics) != 4 {
		t.Fatalf("pictures: %q", pics)
	}
	if code := convert([]string{in}); code != 2 {
		t.Errorf("one argument: exit %d", code)
	}
	if code := convert([]string{"--to", "xyz", in}); code != 2 {
		t.Errorf("an unknown format: exit %d", code)
	}
	if code := convert([]string{"--handouts", "x", in, "a.pdf"}); code != 2 {
		t.Errorf("a bad count: exit %d", code)
	}
	if code := convert([]string{filepath.Join(dir, "missing.pptx"), filepath.Join(dir, "x.pdf")}); code != 1 {
		t.Errorf("a missing input: exit %d", code)
	}
}
