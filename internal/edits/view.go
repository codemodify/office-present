package edits

import (
	"strconv"
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/deckbundle"
	"github.com/codemodify/office-shared/djot"
	"github.com/codemodify/office-shared/doc"
	render "github.com/codemodify/office-shared/render/slide"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// The characters a View's runs hold for what is not a character: one
// position each, as in the deck.
const (
	ObjectChar = '￼'
	BreakChar  = '\u2028'
)

// View is a deck's slides and a slide's shapes and text, for the web UI:
// the shapes as render/slide places them (their indexes are the
// editor's), each with its text container's blocks.
func View(d *deckbundle.Document, slide int) (deckapi.View, error) {
	st := d.DeckStyles()
	w, h := st.Size()
	v := deckapi.View{Width: w, Height: h, Slides: []deckapi.SlideInfo{}, Shapes: []deckapi.Shape{}, Layouts: layouts(st),
		Theme: templates.Of(d.Styles), SlideSize: SlideSize(st)}
	for _, s := range d.Deck.Slides {
		v.Slides = append(v.Slides, deckapi.SlideInfo{ID: s.ID(), Title: s.Title(), Layout: s.Layout(), Hidden: s.Hidden(),
			Section: s.Section(), Transition: s.Attr.Value("transition")})
	}
	if len(d.Deck.Slides) == 0 {
		return v, nil
	}
	slide = min(max(slide, 0), len(d.Deck.Slides)-1)
	v.Slide = slide
	s := d.Deck.Slides[slide]
	res, err := render.Layout(s, st, Options(d))
	if err != nil {
		return v, err
	}
	for i, p := range res.Shapes {
		sh := p.Shape
		out := deckapi.Shape{Index: i, Name: shapeName(p), Kind: kind(sh), Ref: Ref(s, sh), X: p.Rect.X, Y: p.Rect.Y, W: p.Rect.W, H: p.Rect.H,
			Rotate: p.Rotate, Animation: Animation(s, sh)}
		if sh.Body != nil {
			name := ContainerName(s, sh)
			out.Text = deckapi.Text{C: name, Blocks: Reflow(name, sh.Body)}
			fonts(out.Text.Blocks, sh.Body, st, p.Base)
		}
		out.Table = TableOf(sh)
		if c, ok := ChartOf(sh); ok {
			out.Chart = &c
		}
		if sh.Kind == deck.Box {
			out.Fill, out.Outline = boxLook(sh)
		}
		v.Shapes = append(v.Shapes, out)
	}
	notes := "slide:" + s.ID() + "/notes"
	v.Notes = deckapi.Text{C: notes}
	if s.Notes != nil {
		v.Notes.Blocks = Reflow(notes, s.Notes)
		fonts(v.Notes.Blocks, s.Notes, st, slideedit.NotesBase)
	}
	return v, nil
}

// layouts are the layouts New slide offers: the deck's named ones, not
// the masters others are based on alone ("master", "master-2").
func layouts(st *deck.Styles) []string {
	var out []string
	for _, name := range st.Names() {
		if !strings.HasPrefix(name, "master") {
			out = append(out, name)
		}
	}
	return out
}

func kind(sh *deck.Shape) string {
	switch sh.Kind {
	case deck.Slot:
		return "slot"
	case deck.Group:
		return "group"
	case deck.Chart:
		return "chart"
	}
	return "box"
}

// path is a shape's path on its slide ("2", "3.1"); "" when not there.
func path(s *deck.Slide, sh *deck.Shape) string {
	var find func(list []*deck.Shape, prefix string) string
	find = func(list []*deck.Shape, prefix string) string {
		for i, x := range list {
			p := prefix + strconv.Itoa(i)
			if x == sh {
				return p
			}
			if r := find(x.Shapes, p+"."); r != "" {
				return r
			}
		}
		return ""
	}
	return find(s.Shapes, "")
}

// Ref is a shape's reference for the deck operations: its id, or its
// slide and path (slideedit's Ref).
func Ref(s *deck.Slide, sh *deck.Shape) string {
	if id := sh.ID(); id != "" {
		return id
	}
	return s.ID() + "/" + path(s, sh)
}

// ContainerName is a shape's text container's name (13.1, slideedit's).
func ContainerName(s *deck.Slide, sh *deck.Shape) string {
	switch {
	case sh.Kind == deck.Slot:
		return "slide:" + s.ID() + "/slot:" + sh.Name
	case sh.ID() != "":
		return "box:" + sh.ID()
	}
	return "slide:" + s.ID() + "/shape:" + path(s, sh)
}

// shapeName is a placed shape's name for a screen reader (slideedit's
// ShapeName).
func shapeName(p render.Placed) string {
	sh := p.Shape
	name := sh.Name
	if name == "" {
		name = sh.ID()
	}
	k := "box"
	switch sh.Kind {
	case deck.Slot:
		k = "placeholder"
	case deck.Group:
		k = "group"
	}
	if p.Preset != "" && p.Preset != "rect" {
		k = p.Preset
	}
	text := ""
	if sh.Body != nil {
		text = strings.TrimSpace(sh.Body.PlainText())
		if len([]rune(text)) > 40 {
			text = string([]rune(text)[:40]) + "…"
		}
	}
	return strings.TrimSpace(name + " " + k + ": " + text)
}

// Reflow is a container's blocks, for the web UI.
func Reflow(name string, c *doc.Container) []deckapi.Block {
	r := &reflower{numbers: map[*doc.Frame]int{}, items: map[*doc.Frame]*doc.Frame{}}
	return r.container(name, c)
}

type reflower struct {
	numbers map[*doc.Frame]int        // a list's last number given
	items   map[*doc.Frame]*doc.Frame // a list's item last numbered
}

func (thisRef *reflower) container(name string, c *doc.Container) []deckapi.Block {
	out := []deckapi.Block{}
	for _, at := range c.Blocks() {
		b := c.Items[at].Block
		end := c.BlockEnd(at)
		block := deckapi.Block{C: name, At: at, End: end, Type: b.Type, Align: declValue(b.Attr.Value("style"), "text-align")}
		depth := 0
		for _, f := range b.Parents {
			if f.Kind == doc.FrameList {
				depth++
				block.Depth = depth
				if f.List.Style == djot.Bullet {
					block.List = "bullet"
				} else {
					block.List = "number"
				}
			}
		}
		if block.List != "" {
			block.Number = thisRef.number(b)
		}
		block.Runs = runs(c, at+1, end)
		out = append(out, block)
	}
	return out
}

// number is a list item's number: its list's start, counted by items.
func (thisRef *reflower) number(b *doc.Block) int {
	var list, item *doc.Frame
	for i := len(b.Parents) - 1; i >= 0; i-- {
		f := b.Parents[i]
		if f.Kind == doc.FrameItem && item == nil && list == nil {
			item = f
		}
		if f.Kind == doc.FrameList {
			list = f
			break
		}
	}
	if list == nil {
		return 0
	}
	if thisRef.items[list] != item || item == nil {
		thisRef.items[list] = item
		if _, ok := thisRef.numbers[list]; !ok {
			start := list.List.Start
			if start == 0 {
				start = 1
			}
			thisRef.numbers[list] = start - 1
		}
		thisRef.numbers[list]++
	}
	return thisRef.numbers[list]
}

// runs are a block's positions [from, to) as runs of one formatting.
func runs(c *doc.Container, from, to int) []deckapi.Run {
	var out []deckapi.Run
	var cur deckapi.Run
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 || cur.Object != "" {
			cur.Text = text.String()
			out = append(out, cur)
		}
		text.Reset()
	}
	for p := from; p < to; p++ {
		run := deckapi.Run{}
		for _, m := range c.Marks {
			if m.From > p || m.To <= p {
				continue
			}
			switch m.Kind {
			case doc.Strong:
				run.Bold = true
			case doc.Emphasis:
				run.Italic = true
			case doc.Superscript:
				run.Sup = true
			case doc.Subscript:
				run.Sub = true
			case doc.CodeMark:
				run.Code = true
			case doc.Link:
				run.Link = m.Dest
			case doc.Delete:
				run.Strike = true
			case doc.Span:
				style := m.Attr.Value("style")
				if strings.Contains(declValue(style, "text-decoration"), "underline") || strings.Contains(declValue(style, "text-decoration-line"), "underline") {
					run.Underline = true
				}
				if v := declValue(style, "font-family"); v != "" {
					run.Font = firstFamily(v)
				}
				if v := declValue(style, "font-size"); v != "" {
					run.Size = points(v)
				}
				if v := declValue(style, "color"); v != "" {
					run.Color = v
				}
			}
		}
		it := c.Items[p]
		var ch rune
		switch {
		case it.IsChar():
			ch = it.Char
		case it.Object != nil && it.Object.Kind == doc.Break:
			ch = BreakChar
		case it.Object != nil:
			ch = ObjectChar
			run.Object = describe(it.Object)
		default:
			ch = ObjectChar
		}
		if run != cur || run.Object != "" {
			flush()
			cur = run
		}
		text.WriteRune(ch)
		if run.Object != "" {
			flush()
			cur = deckapi.Run{}
		}
	}
	flush()
	return out
}

// fonts gives each block the font, size and colour its text is drawn in
// where no run sets its own (its style over its shape's base).
func fonts(blocks []deckapi.Block, c *doc.Container, st *deck.Styles, base map[string]string) {
	for i := range blocks {
		b, _ := c.BlockAt(blocks[i].At)
		blocks[i].Font = firstFamily(slideedit.ResolveText(st, base, b, "font-family"))
		blocks[i].Size = points(slideedit.ResolveText(st, base, b, "font-size"))
		blocks[i].Color = slideedit.ResolveText(st, base, b, "color")
	}
}

// firstFamily is a font-family list's first name, unquoted.
func firstFamily(v string) string {
	first, _, _ := strings.Cut(v, ",")
	return strings.Trim(strings.TrimSpace(first), `"'`)
}

// points is a font size in points ("24"), halves kept.
func points(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasSuffix(v, "pt") {
		return strings.TrimSuffix(v, "pt")
	}
	if pts, ok := deck.Length(v, 0); ok {
		return strconv.FormatFloat(float64(int(pts*2+0.5))/2, 'f', -1, 64)
	}
	return v
}

// boxLook is a box's own fill and outline (slideedit's ShapeFill and
// ShapeOutline).
func boxLook(sh *deck.Shape) (fill, outline string) {
	style := sh.Attr.Value("style")
	for _, p := range []string{"fill", "background-color", "background"} {
		if fill = declValue(style, p); fill != "" {
			break
		}
	}
	for _, p := range []string{"stroke", "border"} {
		if outline = declValue(style, p); outline != "" {
			break
		}
	}
	return fill, outline
}

// describe names an object shown in a character's place.
func describe(o *doc.Object) string {
	switch o.Kind {
	case doc.Image:
		alt := djotText(o.Alt)
		if alt == "" {
			alt = o.Dest
		}
		return "picture: " + alt
	case doc.Math:
		return "equation: " + o.Text
	}
	return o.Kind
}

func djotText(nodes []*djot.Node) string {
	var b strings.Builder
	var walk func([]*djot.Node)
	walk = func(ns []*djot.Node) {
		for _, n := range ns {
			b.WriteString(n.Text)
			walk(n.Children)
		}
	}
	walk(nodes)
	return b.String()
}

// declValue is a CSS declaration's value in a style attribute's text.
func declValue(style, prop string) string {
	for _, decl := range strings.Split(style, ";") {
		name, value, ok := strings.Cut(decl, ":")
		if ok && strings.TrimSpace(name) == prop {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// NotesText is a slide's notes as text, paragraphs on lines.
func NotesText(s *deck.Slide) string {
	if s == nil || s.Notes == nil {
		return ""
	}
	var lines []string
	for _, at := range s.Notes.Blocks() {
		lines = append(lines, strings.TrimRight(s.Notes.Text(at+1, s.Notes.BlockEnd(at)), " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
