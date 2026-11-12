package formats

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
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
	if _, err := Read("old.ppt", []byte("x"), nil); err == nil || !strings.Contains(err.Error(), "not a PowerPoint 97-2003") {
		t.Errorf(".ppt: %v", err)
	}
	if _, err := Read("talk.key", []byte("x"), nil); err == nil || !strings.Contains(err.Error(), "not a Pages, Numbers or Keynote") {
		t.Errorf(".key: %v", err)
	}
	if _, err := Read("notes.txt", []byte("x"), nil); !errors.Is(err, ErrUnknown) {
		t.Errorf(".txt: %v", err)
	}
	if _, err := Read("a.pdf", []byte("%PDF"), nil); err == nil {
		t.Error("a PDF opened")
	}
	b := bundle.New("xdoc", "d1")
	var buf bytes.Buffer
	_ = b.Write(&buf)
	if _, err := Read("doc.xdeck", buf.Bytes(), nil); err == nil || !strings.Contains(err.Error(), "not a presentation") {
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
		back, err := Read(path, data, nil)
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

// TestReadOnlyFormats: a .ppt (LibreOffice's, office-shared's legacy/ppt
// testdata) and a .key (built by office-shared's iwork test builder)
// open with their slides; they are not formats saved, and what was read
// writes as every format saved.
func TestReadOnlyFormats(t *testing.T) {
	for _, c := range []struct {
		file, format string
		slides       int
		want         []string
	}{
		{"plain.ppt", PPT, 2, []string{"A plain deck", "Another point", "The end"}},
		{"review.key", Key, 2, []string{"Quarterly review", "Revenue up", "Say hello first."}},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		opened, err := Read(c.file, data, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if opened.Format != c.format || opened.Protected {
			t.Errorf("%s: format %q, protected %v", c.file, opened.Format, opened.Protected)
		}
		if _, ok := ByID(c.format); ok {
			t.Errorf("%s is listed as saved", c.format)
		}
		if n := len(opened.Deck.Deck.Slides); n != c.slides {
			t.Errorf("%s: %d slides, want %d", c.file, n, c.slides)
		}
		text := string(opened.Deck.Deck.Canonical())
		for _, want := range c.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %q not in\n%s", c.file, want, text)
			}
		}
		t.Logf("%s: compatibility bar %q", c.file, opened.Compat)
		for _, line := range opened.Compat {
			if strings.HasPrefix(line, "1 ") && strings.Contains(line, "s ") {
				t.Errorf("%s: %q counts a plural", c.file, line)
			}
		}
		for _, f := range List {
			if f.Save {
				if err := Write(opened.Deck, f.ID, io.Discard); err != nil {
					t.Errorf("%s as %s: %v", c.file, f.ID, err)
				}
			}
		}
	}
}

// TestPasswords: an encrypted .odp (LibreOffice's, AES-256-GCM) and .ppt
// (CryptoAPI RC4, office-shared's legacy/ppt test builder: LibreOffice
// writes no encrypted .ppt) need their password ("secret"): none says
// ErrNeedsPassword, a wrong one ErrWrongPassword, each naming the file;
// the right one opens it, protected (the bar says the password isn't
// kept). An encrypted .pptx (Office's agile encryption, which
// office-shared does not decrypt) says so, password or not.
func TestPasswords(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"enc-plain.odp", "A plain deck"},
		{"enc-hand.ppt", "Hello deck"},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Read(c.file, data, nil); !errors.Is(err, deckapi.ErrNeedsPassword) || !strings.Contains(err.Error(), c.file) {
			t.Errorf("%s, no password: %v", c.file, err)
		}
		if _, err := Read(c.file, data, []byte("wrong")); !errors.Is(err, deckapi.ErrWrongPassword) || !strings.Contains(err.Error(), c.file) {
			t.Errorf("%s, a wrong password: %v", c.file, err)
		}
		opened, err := Read(c.file, data, []byte("secret"))
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if !opened.Protected || len(opened.Compat) == 0 || opened.Compat[len(opened.Compat)-1] != Protected {
			t.Errorf("%s: protected %v, compatibility %q", c.file, opened.Protected, opened.Compat)
		}
		if text := string(opened.Deck.Deck.Canonical()); !strings.Contains(text, c.want) {
			t.Errorf("%s: %q not in\n%s", c.file, c.want, text)
		}
	}
	data, err := os.ReadFile(filepath.Join("testdata", "enc-plain.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	for _, password := range [][]byte{nil, []byte("secret")} {
		if _, err := Read("enc-plain.pptx", data, password); !errors.Is(err, ErrOOXMLEncrypted) || errors.Is(err, deckapi.ErrNeedsPassword) {
			t.Errorf("an encrypted .pptx (%q): %v", password, err)
		}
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
	for which, file := range map[uint8]string{5: "plain.ppt", 6: "review.key", 2: "enc-plain.odp"} {
		if data, err := os.ReadFile(filepath.Join("testdata", file)); err == nil {
			f.Add(which, data)
		}
	}
	names := []string{"a.xdeck", "a.pptx", "a.odp", "a.fodp", "a", "a.ppt", "a.key"}
	f.Fuzz(func(t *testing.T, which uint8, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		opened, err := Read(names[int(which)%len(names)], data, nil)
		if err == nil && opened.Deck == nil {
			t.Fatal("no deck and no error")
		}
	})
}
