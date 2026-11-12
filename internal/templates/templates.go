// Package templates is File > New's and Design > Themes' small original
// set (office-ux.md Q8, 5.6): six deck themes, each an .xdeck written
// here (xdeck/<id>.xdeck) from its sources in src/<id> (deck.dj: a title
// slide, an agenda, a comparison and a section header, so the gallery
// previews its layouts; styles.css: the slide size, the theme's colours
// and fonts, its layouts title, title-content, two-content,
// section-header, title-only and blank) by Build. The test checks the
// .xdeck files are their sources'; OFFICE_PRESENT_UPDATE=1 go test
// ./internal/templates writes them again.
package templates

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-shared/bundle"
	"github.com/codemodify/office-shared/css"
	"github.com/codemodify/office-shared/deckbundle"
)

//go:embed src xdeck
var files embed.FS

// List is the set, in File > New's order.
var List = []deckapi.Template{
	{ID: "plain", Title: "Plain", Description: "White slides, dark text and a blue accent: for anything", Colors: []string{"#ffffff", "#1a1a1a", "#2b6cb0", "#dd6b20"}},
	{ID: "harbour", Title: "Harbour", Description: "Navy title slides and teal accents", Colors: []string{"#12304f", "#ffffff", "#1d8a8a", "#e3a33b"}},
	{ID: "paper", Title: "Paper", Description: "Warm cream pages and a serif face, for talks and lectures", Colors: []string{"#f7f1e3", "#3b2f2a", "#b5542d", "#5d7a4f"}},
	{ID: "slate", Title: "Slate", Description: "Dark slides with amber accents, for dim rooms", Colors: []string{"#16191d", "#f2f3f5", "#f2b134", "#5aa9e6"}},
	{ID: "meadow", Title: "Meadow", Description: "Fresh greens on a pale ground", Colors: []string{"#3c8d40", "#ffffff", "#3c8d40", "#c9a227"}},
	{ID: "ember", Title: "Ember", Description: "Charcoal and orange, a serif for titles", Colors: []string{"#2a2523", "#fbe9df", "#e8622c", "#7a5c99"}},
}

// ids are the templates' bundle ids: fixed, so that Build is the same
// each time; New gives each deck its own.
var ids = map[string]string{"plain": "tpl7pla1", "harbour": "tpl7har1", "paper": "tpl7pap1", "slate": "tpl7sla1", "meadow": "tpl7mea1", "ember": "tpl7emb1"}

// Build makes a template's .xdeck from its sources.
func Build(id string) ([]byte, error) {
	bundleID, ok := ids[id]
	if !ok {
		return nil, fmt.Errorf("no theme %q", id)
	}
	b := bundle.New("xdeck", bundleID)
	folder := path.Join("src", id)
	entries, err := fs.ReadDir(files, folder)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		data, err := fs.ReadFile(files, path.Join(folder, name))
		if err != nil {
			return nil, err
		}
		if err := b.Set(name, data); err != nil {
			return nil, fmt.Errorf("%s/%s: %w", id, name, err)
		}
	}
	var buf bytes.Buffer
	if err := b.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// XDeck is a template's .xdeck as shipped.
func XDeck(id string) ([]byte, error) {
	if _, ok := ids[id]; !ok {
		return nil, fmt.Errorf("no theme %q", id)
	}
	return files.ReadFile(path.Join("xdeck", id+".xdeck"))
}

// New is a new deck from a template: its files, a bundle id of its own.
func New(id string) (*deckbundle.Document, error) {
	data, err := XDeck(id)
	if err != nil {
		return nil, err
	}
	from, err := bundle.Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	b := bundle.New("xdeck", formats.NewID())
	for _, name := range from.Names() {
		if name == bundle.ManifestName {
			continue
		}
		data, err := from.Bytes(name)
		if err != nil {
			return nil, err
		}
		if err := b.Set(name, data); err != nil {
			return nil, err
		}
	}
	return deckbundle.Open(b)
}

// Styles is a theme's styles.css (Design > Themes applies its rules to a
// deck).
func Styles(id string) (*css.Stylesheet, error) {
	if _, ok := ids[id]; !ok {
		return nil, fmt.Errorf("no theme %q", id)
	}
	data, err := files.ReadFile(path.Join("src", id, "styles.css"))
	if err != nil {
		return nil, err
	}
	return css.Parse(data)
}

// Of is the theme a deck's styles hold: the one whose :root they carry
// ("" when none).
func Of(styles *css.Stylesheet) string {
	if styles == nil {
		return ""
	}
	for _, t := range List {
		theme, err := Styles(t.ID)
		if err != nil {
			continue
		}
		want, _ := theme.Get(":root")
		have, ok := styles.Get(":root")
		if !ok || len(want) != len(have) {
			continue
		}
		same := true
		for i := range want {
			same = same && want[i].Property == have[i].Property && want[i].Value == have[i].Value
		}
		if same {
			return t.ID
		}
	}
	return ""
}
