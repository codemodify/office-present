package main

import (
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-shared/ops/deckops"
	"github.com/codemodify/office-shared/ui/docedit"
	"github.com/codemodify/office-shared/ui/slideedit"
	sgui "github.com/codemodify/office-shared/ui/slideedit/gui"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// slideView is office-shared's slide canvas whose edits go through the
// mirror: the keys and characters that change the deck are taken here
// and sent as deckapi's commands (applied to the editor at once and by
// the daemon); the rest (choosing slides and shapes, moving the caret,
// the mouse) is left to the canvas, and what the canvas changes itself
// (a drag: a move, a resize, a turn) is sent after it as the boxes' new
// geometry, or as the slide's text when no command names it. It
// re-initialises the canvas with itself, so that the window sends it the
// keys first.
type slideView struct {
	*sgui.Canvas
	w         *deckWindow
	clipboard clipboard
	// changed: the canvas changed the deck itself since it was handed an
	// event (the mirror's own commands are not counted).
	changed bool
}

func newSlideView(e *slideedit.Editor, w *deckWindow, clipboard clipboard) *slideView {
	inner := sgui.New(e)
	v := &slideView{Canvas: inner, w: w, clipboard: clipboard}
	inner.Init(v)
	inner.SetWantsFocus(true)
	inner.SetAccessibleName("Slide")
	e.OnChange(func(c slideedit.Change) {
		if c == slideedit.ChangeContent && !w.mirror.Doing() {
			v.changed = true
		}
	})
	return v
}

// reloaded is told the mirror took a snapshot: nothing the canvas did is
// pending.
func (thisRef *slideView) reloaded() {
	thisRef.changed = false
	thisRef.Invalidate()
}

func (thisRef *slideView) do(in deckapi.EditInput) bool {
	if m := thisRef.w.mirror; m != nil && m.Ready() {
		m.Do(in)
	}
	return true
}

// before is what the shown slide's shapes were before the canvas handled
// an event: their references and geometry, and the place.
type before struct {
	place deckapi.Place
	refs  []string
	boxes map[string]deckapi.Box
}

func (thisRef *slideView) snapshot() before {
	e := thisRef.Editor
	b := before{place: edits.PlaceOf(e), boxes: map[string]deckapi.Box{}}
	if e.Result == nil {
		return b
	}
	for i, p := range e.Result.Shapes {
		ref := e.Ref(i)
		b.refs = append(b.refs, ref)
		b.boxes[ref] = edits.Box(ref, p.Shape)
	}
	return b
}

// handled sends what the canvas changed while it handled an event: the
// boxes' new geometry, or the slide's text.
func (thisRef *slideView) handled(b before) {
	if !thisRef.changed {
		return
	}
	thisRef.changed = false
	e, m := thisRef.Editor, thisRef.w.mirror
	if e.Index() == b.place.Slide && e.Result != nil && len(e.Result.Shapes) == len(b.refs) {
		var boxes []deckapi.Box
		same := true
		for i, p := range e.Result.Shapes {
			ref := e.Ref(i)
			if ref != b.refs[i] {
				same = false
				break
			}
			if now := edits.Box(ref, p.Shape); now != b.boxes[ref] {
				boxes = append(boxes, now)
			}
		}
		if same && len(boxes) > 0 {
			m.Made(deckapi.EditInput{Command: deckapi.CommandGeometry, Boxes: boxes}, b.place)
			return
		}
	}
	m.Made(deckapi.EditInput{Command: deckapi.CommandSlide, Text: deckops.SlideText(e.Slide())}, b.place)
}

// KeyPress takes the editing keys (9.1, 9.4) and leaves the others to
// the canvas.
func (thisRef *slideView) KeyPress(k widget.KeyEvent) bool {
	e := thisRef.Editor
	shift, ctrl, alt := k.Mods.Shift(), k.Mods.Ctrl(), k.Mods.Alt()
	if ctrl && !alt && k.Key == platform.KeyTab { // the window's tabs, before the canvas takes Tab
		by := 1
		if shift {
			by = -1
		}
		thisRef.w.app.stepTab(by)
		return true
	}
	if ctrl && !alt && !shift {
		switch k.Rune {
		case 'c':
			thisRef.Copy()
			return true
		case 'x':
			thisRef.Cut()
			return true
		case 'v':
			thisRef.Paste()
			return true
		}
	}
	if e.Editing() {
		switch k.Key {
		case platform.KeyBackspace:
			if !ctrl && !alt {
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandBackspace})
			}
		case platform.KeyDelete:
			if !ctrl && !alt {
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandDelete})
			}
		case platform.KeyReturn:
			switch {
			case ctrl || alt:
			case shift:
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandLineBreak})
			default:
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandEnter})
			}
		case platform.KeyTab:
			if !ctrl && !alt && strings.Contains(e.Text.Caret().C, "/cell:") { // a table: the next cell, Shift the previous
				by := 1
				if shift {
					by = -1
				}
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandNextCell, By: by})
			}
			if !ctrl && !alt && !shift && e.Text.List() == docedit.ListNone {
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandTab})
			}
		}
	} else {
		step := 6.0
		if ctrl {
			step = 1
		}
		selected := len(e.Selected()) > 0
		switch k.Key {
		case platform.KeyLeft, platform.KeyRight, platform.KeyUp, platform.KeyDown:
			if ctrl && !selected && (k.Key == platform.KeyUp || k.Key == platform.KeyDown) {
				by := -1
				if k.Key == platform.KeyDown {
					by = 1
				}
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandMoveSlide, By: by})
			}
			if selected && !alt {
				dx, dy := 0.0, 0.0
				switch k.Key {
				case platform.KeyLeft:
					dx = -step
				case platform.KeyRight:
					dx = step
				case platform.KeyUp:
					dy = -step
				default:
					dy = step
				}
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandNudge, X: dx, Y: dy})
			}
		case platform.KeyDelete, platform.KeyBackspace:
			if selected && !ctrl && !alt {
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandShapes})
			}
		}
	}
	b := thisRef.snapshot()
	thisRef.changed = false
	taken := thisRef.Canvas.KeyPress(k)
	thisRef.handled(b)
	return taken
}

// MouseRelease ends the canvas's drag; what it changed is sent.
func (thisRef *slideView) MouseRelease(ev widget.MouseEvent) bool {
	b := thisRef.snapshot()
	thisRef.changed = false
	taken := thisRef.Canvas.MouseRelease(ev)
	thisRef.handled(b)
	return taken
}

// MousePress: the canvas chooses; what it changed is sent (nothing,
// unless a future canvas edits on a press).
func (thisRef *slideView) MousePress(ev widget.MouseEvent) bool {
	b := thisRef.snapshot()
	thisRef.changed = false
	taken := thisRef.Canvas.MousePress(ev)
	thisRef.handled(b)
	return taken
}

// TextInput types a character: into the text, or into the selected
// shape's text (PowerPoint's way).
func (thisRef *slideView) TextInput(r rune) bool {
	if r < 32 || r == 127 {
		return false
	}
	e := thisRef.Editor
	if !e.Editing() && len(e.Selected()) != 1 {
		return false
	}
	return thisRef.do(deckapi.EditInput{Command: deckapi.CommandType, Text: string(r)})
}

// IMECommit types what was composed.
func (thisRef *slideView) IMECommit(s string) {
	thisRef.Canvas.IMEReset()
	if s != "" && thisRef.Editor.Editing() {
		thisRef.do(deckapi.EditInput{Command: deckapi.CommandType, Text: s})
	}
}

// Copy puts the selected text on the clipboard; with shapes selected
// (no caret in a text), the shapes: the app's own form (pasted here or
// in another deck, with their pictures), and PNG and SVG pictures of them
// for other programs.
func (thisRef *slideView) Copy() {
	e := thisRef.Editor
	if e.Editing() {
		if text := e.Text.SelectedText(); text != "" {
			thisRef.clipboard.Set(text)
		}
		return
	}
	clip, err := edits.CopyShapes(e)
	if err != nil {
		thisRef.w.toast(err.Error(), widgets.ToastError)
		return
	}
	if clip == nil {
		return
	}
	items := []platform.ClipboardItem{{Type: edits.ClipMIME, Data: clip.Encode()}}
	if data, err := edits.ShapesPicture(e, "png"); err == nil {
		items = append(items, platform.ClipboardItem{Type: "image/png", Data: data})
	}
	if data, err := edits.ShapesPicture(e, "svg"); err == nil {
		items = append(items, platform.ClipboardItem{Type: "image/svg+xml", Data: data})
	}
	thisRef.clipboard.SetItems(items...)
}

// Cut copies the selected text and deletes it; or the selected shapes.
func (thisRef *slideView) Cut() {
	e := thisRef.Editor
	if !e.Editing() {
		if len(e.Selected()) > 0 {
			thisRef.Copy()
			thisRef.do(deckapi.EditInput{Command: deckapi.CommandShapes})
		}
		return
	}
	if e.Text.Selection().Empty() {
		return
	}
	thisRef.Copy()
	thisRef.do(deckapi.EditInput{Command: deckapi.CommandCut})
}

// Paste pastes shapes copied (the app's own form) on the slide; with no
// caret in a text, a picture another program copied (PNG, JPEG, GIF)
// as a picture on the slide; else the clipboard's text, its lines as
// paragraphs, into the text or the selected shape's.
func (thisRef *slideView) Paste() {
	e := thisRef.Editor
	if !e.Editing() {
		if data, ok := thisRef.clipboard.GetItem(edits.ClipMIME); ok && len(data) > 0 {
			thisRef.do(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: data})
			return
		}
		for _, mime := range []string{"image/png", "image/jpeg", "image/gif"} {
			if data, ok := thisRef.clipboard.GetItem(mime); ok && len(data) > 0 {
				thisRef.do(deckapi.EditInput{Command: deckapi.CommandPicture, Data: data, Name: "pasted." + strings.TrimPrefix(mime, "image/"), Text: "Pasted picture"})
				return
			}
		}
	}
	if !e.Editing() && len(e.Selected()) != 1 {
		return
	}
	if text := thisRef.clipboard.Get(); text != "" {
		thisRef.do(deckapi.EditInput{Command: deckapi.CommandPaste, Text: text})
	}
}

// clipboard is the system's clipboard, or the process's own.
type clipboard interface {
	Set(string)
	Get() string
	SetItems(items ...platform.ClipboardItem)
	GetItem(mime string) ([]byte, bool)
}

// memClipboard is a clipboard of the process's own (headless runs).
type memClipboard struct {
	text  string
	items []platform.ClipboardItem
}

func (thisRef *memClipboard) Set(s string) { thisRef.text, thisRef.items = s, nil }
func (thisRef *memClipboard) Get() string  { return thisRef.text }

func (thisRef *memClipboard) SetItems(items ...platform.ClipboardItem) {
	thisRef.text, thisRef.items = "", append([]platform.ClipboardItem(nil), items...)
	for _, it := range items {
		if platform.IsTextMime(it.Type) {
			thisRef.text = string(it.Data)
		}
	}
}

func (thisRef *memClipboard) GetItem(mime string) ([]byte, bool) {
	for _, it := range thisRef.items {
		if it.Type == mime {
			return it.Data, true
		}
	}
	return nil, false
}

// platformClipboard is the system's clipboard (desktop-ui's platform).
type platformClipboard struct{ fallback memClipboard }

func (thisRef *platformClipboard) Set(s string) {
	thisRef.fallback.Set(s)
	platform.ClipboardSet(s)
}

func (thisRef *platformClipboard) Get() string {
	if s := platform.ClipboardGet(); s != "" {
		return strings.ReplaceAll(s, "\r\n", "\n")
	}
	return thisRef.fallback.Get()
}

func (thisRef *platformClipboard) SetItems(items ...platform.ClipboardItem) {
	thisRef.fallback.SetItems(items...)
	platform.ClipboardSetItems(items...)
}

func (thisRef *platformClipboard) GetItem(mime string) ([]byte, bool) {
	return platform.ClipboardGetItem(mime)
}
