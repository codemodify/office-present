package formats

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-shared/bundle"
	_ "github.com/codemodify/office-shared/fonts/noto"
	"github.com/codemodify/office-shared/keep/report"
)

func TestOf(t *testing.T) {
	for name, want := range map[string]string{"a.XDECK": XDeck, "b.pptx": PPTX, "c.potx": PPTX, "d.odp": ODP, "e.fodp": ODP,
		"f.ppt": PPT, "g.key": Key, "h.pdf": PDF, "i.txt": ""} {
		if got := Of(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	if _, err := Read("old.ppt", []byte("x")); !errors.Is(err, ErrNotYet) {
		t.Errorf(".ppt: %v", err)
	}
	if _, err := Read("talk.key", []byte("x")); !errors.Is(err, ErrNotYet) {
		t.Errorf(".key: %v", err)
	}
	if _, err := Read("notes.txt", []byte("x")); !errors.Is(err, ErrUnknown) {
		t.Errorf(".txt: %v", err)
	}
	if _, err := Read("a.pdf", []byte("%PDF")); err == nil {
		t.Error("a PDF opened")
	}
	b := bundle.New("xdoc", "d1")
	var buf bytes.Buffer
	_ = b.Write(&buf)
	if _, err := Read("doc.xdeck", buf.Bytes()); err == nil || !strings.Contains(err.Error(), "not a presentation") {
		t.Errorf("an .xdoc named .xdeck: %v", err)
	}
}

func TestRoundTrips(t *testing.T) {
	d, err := Blank()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range []string{XDeck, PPTX, ODP} {
		path := filepath.Join(dir, "blank."+f)
		if err := WriteFile(d, f, path); err != nil {
			t.Fatal(f, err)
		}
		data, _ := os.ReadFile(path)
		back, err := Read(path, data)
		if err != nil || len(back.Deck.Deck.Slides) != 1 {
			t.Fatalf("%s: %v", f, err)
		}
	}
	var pdf bytes.Buffer
	if n, err := WritePDF(d, &pdf, PDFOptions{}); err != nil || n != 1 {
		t.Fatalf("pdf: %d %v", n, err)
	}
	if _, err := WritePDF(d, &pdf, PDFOptions{Handouts: 5}); err == nil {
		t.Fatal("5 a page")
	}
}

func TestWords(t *testing.T) {
	var r report.Report
	r.Add(report.Kept, "SmartArt graphic")
	r.Add(report.Kept, "SmartArt graphic")
	r.Add(report.Lost, "comment")
	got := Words(&r)
	want := []string{"2 SmartArt graphics are kept as they are and can't be edited here", "1 comment can't be kept"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}

// FuzzRead reads any bytes under any of the names office-present opens:
// an error or a deck, never a panic.
func FuzzRead(f *testing.F) {
	d, _ := Blank()
	for _, format := range []string{XDeck, PPTX, ODP} {
		var buf bytes.Buffer
		if err := Write(d, format, &buf); err == nil {
			f.Add(uint8(len(f.Name())%3), buf.Bytes())
		}
	}
	f.Add(uint8(0), []byte("PK\x03\x04"))
	names := []string{"a.xdeck", "a.pptx", "a.odp", "a.fodp", "a", "a.ppt", "a.key"}
	f.Fuzz(func(t *testing.T, which uint8, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		opened, err := Read(names[int(which)%len(names)], data)
		if err == nil && opened.Deck == nil {
			t.Fatal("no deck and no error")
		}
	})
}
