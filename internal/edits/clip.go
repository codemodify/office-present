package edits

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/codemodify/office-shared/attr"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/doc"
	"github.com/codemodify/office-shared/media"
	"github.com/codemodify/office-shared/ops"
	"github.com/codemodify/office-shared/ops/deckops"
	pl "github.com/codemodify/office-shared/pagelayout"
	"github.com/codemodify/office-shared/render/image"
	"github.com/codemodify/office-shared/render/image/svg"
	render "github.com/codemodify/office-shared/render/slide"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// ClipMIME is the clipboard's type for shapes copied (the app's own form:
// pasted into another deck or the same, with their pictures).
const ClipMIME = "application/x-office-present-shapes+json"

// Clip is shapes copied: each a box's or a group's Djot as the deck writes
// it (a placeholder's text becomes a box where the placeholder was, as
// PowerPoint pastes it), the pictures they show by their name in the
// bundle, and the slide they came from (pasted there, they are put a
// little down and right of the originals).
type Clip struct {
	Slide string            `json:"slide,omitempty"`
	Boxes []string          `json:"boxes"`
	Media map[string][]byte `json:"media,omitempty"`
}

// Encode is the clip as the clipboard carries it.
func (thisRef *Clip) Encode() []byte {
	data, _ := json.Marshal(thisRef)
	return data
}

// DecodeClip reads a clip.
func DecodeClip(data []byte) (*Clip, error) {
	var c Clip
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("not shapes copied from Present: %w", err)
	}
	if len(c.Boxes) == 0 {
		return nil, errors.New("no shapes to paste")
	}
	return &c, nil
}

// mediaRef finds the bundle's pictures in Djot: ![alt](media/...).
var mediaRef = regexp.MustCompile(`\]\((media/[^)\s]+)\)`)

// copyable are the selected shapes, top-level ones and group members
// alike; placeholders with no text are left out.
func copyable(e *slideedit.Editor) []render.Placed {
	var out []render.Placed
	if e.Result == nil {
		return nil
	}
	for _, i := range e.Selected() {
		if i < 0 || i >= len(e.Result.Shapes) {
			continue
		}
		p := e.Result.Shapes[i]
		if p.Shape.Kind == deck.Slot && blank(p.Shape.Body) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// blank tells a placeholder holds nothing to copy.
func blank(c *doc.Container) bool {
	if c == nil {
		return true
	}
	for _, n := range doc.BuildBlocks(c) {
		if strings.Trim(doc.Writer.Block(n), " \n\t#-*") != "" {
			return false
		}
	}
	return true
}

// shapeBox is a placed shape's Djot as a box at its place: a box keeps
// its attributes with its geometry written in points as laid out; a
// placeholder becomes a box of its text there; a group is kept whole.
func shapeBox(p render.Placed) (string, error) {
	sh := p.Shape
	if sh.Kind == deck.Group {
		return deckops.ShapeText(sh), nil
	}
	a := sh.Attr.Clone()
	if sh.Kind == deck.Slot {
		a = attr.Attributes{}
	}
	for _, kv := range [][2]string{{"x", length(p.Rect.X)}, {"y", length(p.Rect.Y)}, {"w", length(p.Rect.W)}, {"h", length(p.Rect.H)}} {
		a.Set(kv[0], strings.Trim(kv[1], `"`))
	}
	box := &deck.Shape{Kind: deck.Box, Attr: a, Body: sh.Body}
	text := deckops.ShapeText(box)
	if text == "" {
		return "", errors.New("the shape does not write back")
	}
	return text, nil
}

// CopyShapes are the selected shapes as a clip (nil when none is selected or
// the caret is in a text: the text is copied then).
func CopyShapes(e *slideedit.Editor) (*Clip, error) {
	if e.Editing() {
		return nil, nil
	}
	placed := copyable(e)
	if len(placed) == 0 {
		return nil, nil
	}
	c := &Clip{Slide: e.Slide().ID()}
	for _, p := range placed {
		text, err := shapeBox(p)
		if err != nil {
			return nil, err
		}
		c.Boxes = append(c.Boxes, text)
		for _, m := range mediaRef.FindAllStringSubmatch(text, -1) {
			if data, err := e.Doc.Bundle.Bytes(m[1]); err == nil {
				if c.Media == nil {
					c.Media = map[string][]byte{}
				}
				c.Media[m[1]] = data
			}
		}
	}
	return c, nil
}

// digestSuffix is the digest 12.1's media names end with, before the
// extension, which naming the picture again adds anew.
var digestSuffix = regexp.MustCompile(`-[0-9a-f]{8,64}(\.[A-Za-z0-9]+)$`)

// idAttr finds a block attribute's id: {#b3 ...}.
var idAttr = regexp.MustCompile(`\{#([A-Za-z_][\w-]*)`)

// PasteShapes adds a clip's shapes on the shown slide, on top, as one undo
// step, and selects them: every id new, the pictures added where the deck
// lacks them, a little down and right of the originals when pasted on
// the slide they came from (again further for each paste there).
func PasteShapes(e *slideedit.Editor, data []byte) error {
	c, err := DecodeClip(data)
	if err != nil {
		return err
	}
	var list []ops.Op
	// the pictures: named as add-media will name them
	existing := map[string][]byte{}
	for _, name := range e.Doc.Bundle.Names() {
		if strings.HasPrefix(name, "media/") {
			if b, err := e.Doc.Bundle.Bytes(name); err == nil {
				existing[name] = b
			}
		}
	}
	rename := map[string]string{}
	for _, old := range sortedKeys(c.Media) {
		b := c.Media[old]
		original := digestSuffix.ReplaceAllString(strings.TrimPrefix(old, "media/"), "$1")
		name, reused, err := media.Name(original, "", b, existing)
		if err != nil {
			return fmt.Errorf("a picture of the shapes: %w", err)
		}
		if !reused {
			existing[name] = b
			list = append(list, &ops.AddMedia{Bytes: b, Original: original})
		}
		rename[old] = name
	}
	// new ids, numbered past every id the deck uses
	used := e.Doc.Deck.IDsInUse()
	n := len(e.Doc.Deck.Slides)
	fresh := func(prefix string) string {
		for n++; used[prefix+strconv.Itoa(n)]; n++ {
		}
		id := prefix + strconv.Itoa(n)
		used[id] = true
		return id
	}
	// the offset: pasted on the slide they came from, a step further
	// for each copy already there
	offset := 0.0
	s := e.Slide()
	if c.Slide == s.ID() {
		at := map[[2]string]bool{}
		for _, sh := range s.Shapes {
			at[[2]string{sh.Attr.Value("x"), sh.Attr.Value("y")}] = true
		}
		first := firstGeometry(c.Boxes)
		for k := 1; k < 50; k++ {
			offset = 12 * float64(k)
			if !at[[2]string{shift(first[0], offset), shift(first[1], offset)}] {
				break
			}
		}
	}
	var ids []string
	at := len(s.Shapes)
	for _, text := range c.Boxes {
		for old, name := range rename {
			text = strings.ReplaceAll(text, "]("+old+")", "]("+name+")")
		}
		top := ""
		text = idAttr.ReplaceAllStringFunc(text, func(m string) string {
			id := fresh("b")
			if top == "" {
				top = id
			}
			return "{#" + id
		})
		if top == "" { // a box with no id: give it one, to select it
			top = fresh("b")
			text = strings.Replace(text, "{", "{#"+top+" ", 1)
			if !strings.HasPrefix(text, "{") {
				text = "{#" + top + "}\n" + text
			}
		}
		if offset != 0 {
			text = offsetBox(text, offset)
		}
		ids = append(ids, top)
		list = append(list, &deckops.AddBox{Slide: s.ID(), At: at, Box: text})
		at++
	}
	if err := batch(e, list); err != nil {
		return err
	}
	var sel []int
	for i, p := range e.Result.Shapes {
		for _, id := range ids {
			if p.Shape.ID() == id {
				sel = append(sel, i)
			}
		}
	}
	e.Select(sel...)
	return nil
}

func sortedKeys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// xyAttr finds a box's first line's x and y.
var xyAttr = regexp.MustCompile(`\b([xy])=("?)([0-9.]+)pt("?)`)

func firstGeometry(boxes []string) [2]string {
	var out [2]string
	if len(boxes) == 0 {
		return out
	}
	line, _, _ := strings.Cut(boxes[0], "\n")
	for _, m := range xyAttr.FindAllStringSubmatch(line, -1) {
		if m[1] == "x" {
			out[0] = m[3] + "pt"
		} else {
			out[1] = m[3] + "pt"
		}
	}
	return out
}

// shift is a length in points moved by d.
func shift(v string, d float64) string {
	f, err := strconv.ParseFloat(strings.TrimSuffix(v, "pt"), 64)
	if err != nil {
		return v
	}
	return strings.Trim(length(f+d), `"`)
}

// offsetBox moves a box's x and y (its first line's, in points) by d.
func offsetBox(text string, d float64) string {
	line, rest, _ := strings.Cut(text, "\n")
	line = xyAttr.ReplaceAllStringFunc(line, func(m string) string {
		p := xyAttr.FindStringSubmatch(m)
		f, err := strconv.ParseFloat(p[3], 64)
		if err != nil {
			return m
		}
		return p[1] + "=" + length(f+d)
	})
	return line + "\n" + rest
}

// ShapesPicture is the selected shapes drawn as PNG (at twice 96 per inch) or
// SVG, cut to them, on a transparent ground: what other programs paste.
func ShapesPicture(e *slideedit.Editor, format string) ([]byte, error) {
	c, err := CopyShapes(e)
	if err != nil || c == nil {
		return nil, err
	}
	s := e.Slide()
	layout := s.Layout()
	head := "{#s1"
	if layout != "" {
		head += " layout=" + layout
	}
	head += "}\n:::: slide\n"
	empty := deck.Parse(head + "::::\n")
	full := deck.Parse(head + strings.Join(c.Boxes, "\n") + "\n::::\n")
	if len(empty.Slides) != 1 || len(full.Slides) != 1 {
		return nil, errors.New("the shapes do not read back")
	}
	opts := Options(e.Doc)
	bg, err := render.Layout(empty.Slides[0], e.Styles, opts)
	if err != nil {
		return nil, err
	}
	r, err := render.Layout(full.Slides[0], e.Styles, opts)
	if err != nil {
		return nil, err
	}
	items := r.Page.Items
	if n := len(bg.Page.Items); n <= len(items) {
		items = items[n:]
	}
	if len(items) == 0 {
		return nil, errors.New("nothing to draw")
	}
	g := &pl.Group{Matrix: pl.Identity, Items: items}
	x, y, w, h := g.Bounds()
	if w <= 0 || h <= 0 {
		return nil, errors.New("nothing to draw")
	}
	g.Matrix = pl.Matrix{A: 1, D: 1, E: -x, F: -y}
	page := &pl.Page{Width: w, Height: h, Items: []pl.Item{g}}
	var out bytes.Buffer
	switch format {
	case "svg":
		err = svg.Write(&out, page, svg.Options{Transparent: true})
	default:
		err = image.PNG(&out, page, image.Options{Scale: 8.0 / 3, Transparent: true})
	}
	return out.Bytes(), err
}

