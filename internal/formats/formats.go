// Package formats reads every format office-present opens into an .xdeck
// (office-shared's deckbundle.Document) and writes it back out: the
// native .xdeck, PowerPoint (.pptx) and OpenDocument presentations (.odp);
// PowerPoint 97-2003 (.ppt) and Keynote (.key) read only (they open as
// imported); an encrypted .ppt or .odp with its password; PDF (slides, handouts, notes pages), PNG and SVG as exports. It says,
// in words for the compatibility bar and the keep-format dialog
// (office-ux.md 2.7), what a file holds that cannot be written back
// exactly, and what a format cannot hold of a deck. Files are written
// atomically: a temporary file beside the target, synced, then renamed
// over it.
package formats

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/bundle"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/deckbundle"
	"github.com/codemodify/office-shared/doc"
	"github.com/codemodify/office-shared/ids"
	"github.com/codemodify/office-shared/iwork"
	"github.com/codemodify/office-shared/keep/report"
	"github.com/codemodify/office-shared/legacy/ppt"
	odfpackage "github.com/codemodify/office-shared/odf/package"
	odp "github.com/codemodify/office-shared/odf/presentation"
	"github.com/codemodify/office-shared/ooxml/opc"
	"github.com/codemodify/office-shared/ooxml/pptx"
	"github.com/codemodify/office-shared/render/image"
	"github.com/codemodify/office-shared/render/image/svg"
	"github.com/codemodify/office-shared/render/pdf"
	"github.com/codemodify/office-shared/render/pdf/deckpdf"
	"github.com/codemodify/office-shared/render/slide"
)

// The formats' IDs.
const (
	XDeck = "xdeck"
	PPTX  = "pptx"
	ODP   = "odp"
	PDF   = "pdf"
	PNG   = "png"
	SVG   = "svg"
	// PPT and Key are read only (office-shared's legacy/ppt and iwork):
	// they open as imported, and Save asks for another format.
	PPT = "ppt"
	Key = "key"
)

// List is every format, in Save As's order (office-ux.md 2.7's groups).
var List = []deckapi.Format{
	{ID: XDeck, Name: "Presentation", Ext: ".xdeck", Group: "native", Save: true, Open: true},
	{ID: PPTX, Name: "PowerPoint presentation", Ext: ".pptx", Group: "office", Save: true, Open: true},
	{ID: ODP, Name: "OpenDocument presentation", Ext: ".odp", Group: "opendocument", Save: true, Open: true},
	{ID: PDF, Name: "PDF", Ext: ".pdf", Group: "export"},
	{ID: PNG, Name: "PNG pictures", Ext: ".png", Group: "export"},
	{ID: SVG, Name: "SVG pictures", Ext: ".svg", Group: "export"},
}

// extensions maps more extensions to a format.
var extensions = map[string]string{
	".xdeck": XDeck, ".pptx": PPTX, ".pptm": PPTX, ".potx": PPTX, ".ppsx": PPTX, ".odp": ODP, ".otp": ODP, ".fodp": ODP,
	".pdf": PDF, ".png": PNG, ".svg": SVG, ".ppt": PPT, ".pps": PPT, ".pot": PPT, ".key": Key,
}

// ByID is a format by its ID.
func ByID(id string) (deckapi.Format, bool) {
	for _, f := range List {
		if f.ID == id {
			return f, true
		}
	}
	return deckapi.Format{}, false
}

// Of is the format a file's name says ("" when none).
func Of(name string) string { return extensions[strings.ToLower(filepath.Ext(name))] }

// ErrUnknown is returned for a name whose extension is no format's.
var ErrUnknown = errors.New("not a format office-present knows")

// ErrOOXMLEncrypted is returned for a .pptx protected by a password:
// office-shared's ooxml/opc does not decrypt Office's AES ("agile" or
// standard) encryption.
var ErrOOXMLEncrypted = errors.New("is protected by a password with Office's encryption, which this app can't open yet: open it in the program that made it, remove the password and save it again")

// MaxSize bounds what is read: larger files are refused.
const MaxSize = 512 << 20

// Opened is a file read into a deck.
type Opened struct {
	Deck *deckbundle.Document
	// Format is the format it was read from.
	Format string
	// Compat is what it holds that cannot be written back exactly.
	Compat []string
	// Protected: it was encrypted and opened with its password.
	Protected bool
}

// Protected is the compatibility bar's line for a file opened with its
// password: what is saved has none (office-shared writes no encryption).
const Protected = "Its password can't be kept: what is saved here opens without one"

// LegacyCharts is the compatibility bar's line for a deck saved before
// the owner's 2026-11-13 decision (no embedding): its charts, live from a
// workbook kept in the deck, open as their pictures, and the workbooks
// are left out of the next save.
const LegacyCharts = "Its charts are pictures now: a deck keeps no chart data (make charts in Sheets and paste them)"

// legacyEmbed finds such a chart: an embed div (office-shared's
// doc.LegacyEmbed).
var legacyEmbed = regexp.MustCompile(`(?m)^:::+ embed[ \t]*$`)

// Read reads a file's bytes, the format told by its name, into a deck.
// An encrypted .ppt or .odp needs its password (password; nil: none):
// without one the error is deckapi.ErrNeedsPassword, with a wrong one
// deckapi.ErrWrongPassword, each naming the file. The password is only
// read; the caller wipes it.
func Read(name string, data, password []byte) (*Opened, error) {
	format := Of(name)
	if format == "" && bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		format = XDeck // a zip of ours, else nothing known
	}
	opened := &Opened{Format: format}
	var err error
	var rep *report.Report
	switch format {
	case XDeck:
		var b *bundle.Bundle
		if b, err = bundle.Read(bytes.NewReader(data), int64(len(data))); err == nil {
			if b.Kind() != "xdeck" {
				return nil, fmt.Errorf("%s is a .%s, not a presentation", filepath.Base(name), b.Kind())
			}
			if text, terr := b.Text("deck.dj"); terr == nil && legacyEmbed.MatchString(text) {
				opened.Compat = append(opened.Compat, LegacyCharts)
			}
			opened.Deck, err = deckbundle.Open(b)
		}
	case PPTX:
		opened.Deck, rep, err = pptx.Import(bytes.NewReader(data), int64(len(data)), nil)
	case ODP:
		// office-shared's readers take the password as a string, which
		// can't be wiped (reported to office-shared)
		opened.Deck, rep, err = odp.Import(bytes.NewReader(data), int64(len(data)), &odp.Options{Password: string(password)})
	case PPT:
		opened.Deck, rep, err = ppt.Import(bytes.NewReader(data), int64(len(data)), &ppt.Options{Password: string(password)})
	case Key:
		opened.Deck, rep, err = iwork.ImportKeynote(bytes.NewReader(data), int64(len(data)), nil)
	case PDF, PNG, SVG:
		return nil, fmt.Errorf("%s: %s is written by Export; it can't be opened for editing", filepath.Base(name), strings.ToUpper(format))
	default:
		return nil, fmt.Errorf("%s: %w", filepath.Base(name), ErrUnknown)
	}
	if err != nil {
		return nil, passwordError(filepath.Base(name), err, len(password) > 0)
	}
	opened.Compat = append(opened.Compat, Words(rep)...)
	// a password is sent only after ErrNeedsPassword: the file was encrypted
	if len(password) > 0 && (format == ODP || format == PPT) {
		opened.Protected = true
		opened.Compat = append([]string{Protected}, opened.Compat...) // first: the bar says it
	}
	return opened, nil
}

// passwordError says a reader's error about a password in deckapi's
// errors (so a renderer asks for one), else as it is, naming the file.
func passwordError(name string, err error, given bool) error {
	switch {
	case errors.Is(err, ppt.ErrPassword), errors.Is(err, odfpackage.ErrPassword):
		return fmt.Errorf("%s: %w", name, deckapi.ErrWrongPassword)
	case !given && (errors.Is(err, ppt.ErrEncrypted) || errors.Is(err, odfpackage.ErrEncrypted)):
		return fmt.Errorf("%s %w", name, deckapi.ErrNeedsPassword)
	case errors.Is(err, opc.ErrEncrypted):
		return fmt.Errorf("%s %w", name, ErrOOXMLEncrypted)
	}
	return fmt.Errorf("%s: %w", name, err)
}

// NewID is a new bundle id.
func NewID() string {
	id, err := ids.New(nil)
	if err != nil {
		return "deck"
	}
	return id
}

// Blank is a new deck of one title slide on the default theme.
func Blank() (*deckbundle.Document, error) {
	b := bundle.New("xdeck", NewID())
	if err := b.Set("deck.dj", []byte("{#s1 layout=title}\n:::: slide\n# \n\n[]{}\n::::\n")); err != nil {
		return nil, err
	}
	return deckbundle.Open(b)
}

// FromBundle reads an .xdeck's bytes (a snapshot, a template).
func FromBundle(data []byte) (*deckbundle.Document, error) {
	b, err := bundle.Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return deckbundle.Open(b)
}

// Tidy leaves out empty notes until the function it returns puts them
// back: a deck is written, compared and exported without them.
// Workaround, for what is left (laying out no longer adds notes since
// office-shared 14f319e): notes typed then undone leave an empty notes
// block (deckbundle makes the container on the first edit; undo takes
// the typing back, not the container), and the caret put in a slide's
// missing notes makes them (slideedit's EditNotes asks deckbundle for
// the container). Kept pending the owner's choice
// (handover.md's questions): office-shared's undo taking the container
// back, or empty notes left out when written.
func Tidy(d *deckbundle.Document) func() {
	var emptied []*deck.Slide
	for _, s := range d.Deck.Slides {
		if s.Notes != nil && s.NotesAttr.Empty() && s.Notes.Len() <= 1 {
			emptied = append(emptied, s)
		}
	}
	notes := make([]*doc.Container, len(emptied))
	for i, s := range emptied {
		notes[i], s.Notes = s.Notes, nil
	}
	return func() {
		for i, s := range emptied {
			if s.Notes == nil {
				s.Notes = notes[i]
			}
		}
	}
}

// Bundle is a deck's .xdeck bytes.
func Bundle(d *deckbundle.Document) ([]byte, error) {
	defer Tidy(d)()
	if err := d.Save(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := d.Bundle.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write writes a deck in a format (PDF with its defaults: a page a
// slide; pictures: see Picture).
func Write(d *deckbundle.Document, format string, w io.Writer) error {
	_, err := write(d, format, w)
	return err
}

// write writes a deck and returns the converter's report.
func write(d *deckbundle.Document, format string, w io.Writer) (*report.Report, error) {
	defer Tidy(d)()
	switch format {
	case XDeck:
		if err := d.Save(); err != nil {
			return nil, err
		}
		return nil, d.Bundle.Write(w)
	case PPTX:
		return pptx.Export(d, w)
	case ODP:
		return odp.Export(d, w)
	case PDF:
		_, err := WritePDF(d, w, PDFOptions{})
		return nil, err
	}
	if f, ok := ByID(format); ok && !f.Save {
		return nil, fmt.Errorf("%s is not written here", f.Name)
	}
	return nil, fmt.Errorf("%q: %w", format, ErrUnknown)
}

// SlideOptions are how a deck's slides are laid out for export: its
// media, the bundled faces alone (installed fonts: an open question for
// the owner, office-shared's handover).
func SlideOptions(d *deckbundle.Document) slide.Options {
	return slide.Options{Media: d.Media}
}

// PDFOptions are a PDF's: handouts (slides a page) and notes.
type PDFOptions struct {
	Handouts int
	Notes    bool
}

// WritePDF writes a deck as PDF, tagged: a page a slide, handouts or
// notes pages; it returns the pages' count.
func WritePDF(d *deckbundle.Document, w io.Writer, o PDFOptions) (int, error) {
	opts := deckpdf.Options{Slide: SlideOptions(d), Handouts: o.Handouts, Notes: o.Notes, Title: d.Title(), Lang: d.Lang()}
	laid, err := deckpdf.Layout(d.Deck, d.DeckStyles(), opts)
	if err != nil {
		return 0, err
	}
	return len(laid.Pages), pdf.Write(w, laid, pdf.Options{})
}

// Picture writes a slide as PNG or SVG at a width in pixels (0: 1920),
// as after all its build steps, and returns its size.
func Picture(d *deckbundle.Document, s *deck.Slide, format string, width int, w io.Writer) (int, int, error) {
	return PictureAt(d, s, format, width, false, 0, w)
}

// PictureAt is Picture as a show draws a slide: after done build steps
// when building.
func PictureAt(d *deckbundle.Document, s *deck.Slide, format string, width int, building bool, done int, w io.Writer) (int, int, error) {
	if width <= 0 {
		width = 1920
	}
	width = min(max(width, 16), 3840)
	opts := SlideOptions(d)
	opts.Building, opts.Done = building, done
	r, err := slide.Layout(s, d.DeckStyles(), opts)
	if err != nil {
		return 0, 0, err
	}
	height := int(float64(width)*r.Page.Height/max(r.Page.Width, 1) + 0.5)
	switch format {
	case PNG, "":
		return width, height, image.PNG(w, r.Page, image.Options{Width: width})
	case SVG:
		return width, height, svg.Write(w, r.Page, svg.Options{Width: width, Title: s.Title()})
	}
	return 0, 0, fmt.Errorf("%q: %w", format, ErrUnknown)
}

// Shown are the slides a show shows, by index: every one but the hidden.
func Shown(d *deckbundle.Document) []int {
	var out []int
	for i, s := range d.Deck.Slides {
		if !s.Hidden() {
			out = append(out, i)
		}
	}
	return out
}

// Pictures writes every slide shown into a folder as <stem>-NN.png (or
// .svg) and returns the files written.
func Pictures(d *deckbundle.Document, format, folder, stem string, width int) ([]string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	var files []string
	shown := Shown(d)
	digits := len(fmt.Sprint(len(shown)))
	for n, i := range shown {
		path := filepath.Join(folder, fmt.Sprintf("%s-%0*d.%s", stem, max(digits, 2), n+1, format))
		err := Atomic(path, func(w io.Writer) error {
			_, _, err := Picture(d, d.Deck.Slides[i], format, width, w)
			return err
		})
		if err != nil {
			return files, err
		}
		files = append(files, path)
	}
	return files, nil
}

// WriteFile writes a deck to a file in a format, atomically.
func WriteFile(d *deckbundle.Document, format, path string) error {
	if format == XDeck {
		defer Tidy(d)()
		if err := d.Save(); err != nil {
			return err
		}
		return d.Bundle.Save(path)
	}
	return Atomic(path, func(w io.Writer) error { return Write(d, format, w) })
}

// Lost lists what a format cannot hold of a deck, in words, from the
// converter's own report of a trial export (nothing for the native
// format).
func Lost(d *deckbundle.Document, format string) []string {
	if format == XDeck {
		return nil
	}
	rep, err := write(d, format, io.Discard)
	if err != nil || rep == nil {
		return nil
	}
	var lost report.Report
	for _, item := range rep.Items() {
		if item.Kind == report.Lost {
			for range item.Count {
				lost.Add(report.Lost, item.Feature)
			}
		}
	}
	return Words(&lost)
}

// Atomic writes a file through a temporary one beside it, synced, then
// renamed over it: a crash or a full disk leaves the old file whole. An
// existing file's permissions are kept.
func Atomic(path string, write func(w io.Writer) error) (err error) {
	dir := filepath.Dir(path)
	mode := os.FileMode(0o644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".saving-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(temp)
		}
	}()
	if err = write(f); err != nil {
		return err
	}
	if err = f.Chmod(mode); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		err = nil // Windows ignores most of a mode; a failure there is not fatal
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

// Words are a conversion's report in words for the compatibility bar,
// one line a feature: "2 SmartArt graphics are kept as they are and can't
// be edited here".
func Words(rep *report.Report) []string {
	if rep == nil {
		return nil
	}
	var out []string
	for _, item := range rep.Items() {
		if uncounted[item.Feature] {
			out = append(out, uncountedWords(item))
			continue
		}
		what := plural(item.Count, item.Feature)
		switch item.Kind {
		case report.Kept:
			out = append(out, what+" "+be(item.Count)+" kept as "+pronoun(item.Count)+" "+be(item.Count)+" and can't be edited here")
		case report.Approximated:
			out = append(out, what+" "+be(item.Count)+" shown as closely as this app can")
		case report.Lost:
			out = append(out, what+" can't be kept")
		}
	}
	return out
}

// uncounted are features named in the plural or as a mass noun
// ("skipped slides", "builds and transitions"): office-shared's iwork
// names its so, where its other converters name one thing ("chart"), so
// plural would write "1 skipped slides". Workaround (office-documents'
// too, reported to office-shared): said without a count until iwork
// names one thing.
var uncounted = map[string]bool{
	iwork.FeaturePreview: true, iwork.FeatureComponents: true, iwork.FeatureSlideObjects: true, iwork.FeatureBuilds: true,
	iwork.FeatureMasters: true, iwork.FeatureHiddenSlides: true, iwork.FeatureSlideLimit: true,
}

// uncountedWords are an uncounted feature's words: "Builds and
// transitions: can't be kept".
func uncountedWords(item report.Item) string {
	what := item.Feature
	if what != "" {
		what = strings.ToUpper(what[:1]) + what[1:]
	}
	switch item.Kind {
	case report.Kept:
		return what + ": kept as they are, can't be edited here"
	case report.Approximated:
		return what + ": shown as closely as this app can"
	}
	return what + ": can't be kept"
}

func be(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func pronoun(n int) string {
	if n == 1 {
		return "it"
	}
	return "they"
}

// plural is "2 charts", "1 chart", "3 tracked moves (kept as ...)".
func plural(n int, feature string) string {
	if n == 1 {
		return "1 " + feature
	}
	head, tail, _ := strings.Cut(feature, " (")
	if tail != "" {
		tail = " (" + tail
	}
	switch {
	case strings.HasSuffix(head, "s"), strings.HasSuffix(head, "x"), strings.HasSuffix(head, "ch"):
		head += "es"
	case strings.HasSuffix(head, "y") && !strings.HasSuffix(head, "ey"):
		head = head[:len(head)-1] + "ies"
	default:
		head += "s"
	}
	return fmt.Sprint(n) + " " + head + tail
}
