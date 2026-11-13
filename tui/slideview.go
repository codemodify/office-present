package main

import (
	"strings"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/mirror"
	"github.com/codemodify/office-shared/ops/deckops"
	"github.com/codemodify/office-shared/ui/slideedit"
	stui "github.com/codemodify/office-shared/ui/slideedit/tui"
	ui "goframework.io/terminal-ui"
	"goframework.io/terminal/input"
)

// slideView is office-shared's slide editor in cells whose edits go
// through the mirror: the keys that change the deck are taken here and
// sent as deckapi's commands (applied to the editor at once and by the
// daemon); choosing slides and shapes and moving the caret stay the
// view's, and what the view changes itself (a box grown with
// Ctrl+arrows) is sent after it as the boxes' geometry, or as the
// slide's text when no command names it.
type slideView struct {
	*stui.View
	m         *mirror.Mirror
	clipboard string
	// shapes are the shapes copied last (edits' clip), pasted by Ctrl+V
	// with no caret in a text while no text was copied after them
	shapes []byte
	changed   bool
}

func newSlideView(e *slideedit.Editor, m *mirror.Mirror) *slideView {
	v := &slideView{View: stui.New(e), m: m}
	v.SetFocusable(true)
	v.SetName("slides")
	v.SetWidth(ui.Fill(1))
	v.SetHeight(ui.Fill(1))
	e.OnChange(func(c slideedit.Change) {
		if c == slideedit.ChangeContent && !m.Doing() {
			v.changed = true
		}
	})
	return v
}

func (thisRef *slideView) reloaded() {
	thisRef.changed = false
	thisRef.Invalidate()
}

func (thisRef *slideView) do(in deckapi.EditInput) bool {
	if thisRef.m.Ready() {
		thisRef.m.Do(in)
	}
	return true
}

// Handle takes the editing keys and leaves the rest to the view.
func (thisRef *slideView) Handle(ev ui.Event) bool {
	e := thisRef.Editor
	switch k := ev.(type) {
	case ui.Key:
		shift := k.Modifiers&input.Shift != 0
		ctrl := k.Modifiers&input.Ctrl != 0
		alt := k.Modifiers&input.Alt != 0
		if ctrl && k.Code == input.KeyF6 {
			return false // the switcher's (Ctrl+F6, Ctrl+Shift+F6), not the notes' F6
		}
		if ctrl && !alt {
			switch k.Code {
			case 'c':
				thisRef.copy()
				return true
			case 'x':
				thisRef.cut()
				return true
			case 'v':
				thisRef.pasteKey()
				return true
			}
		}
		if e.Editing() {
			switch k.Code {
			case input.KeyBackspace:
				if !ctrl && !alt {
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandBackspace})
				}
			case input.KeyDelete:
				if !ctrl && !alt {
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandDelete})
				}
			case input.KeyTab:
				if !ctrl && !alt && strings.Contains(e.Text.Caret().C, "/cell:") { // a table: the next cell, Shift the previous
					by := 1
					if shift {
						by = -1
					}
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandNextCell, By: by})
				}
			case input.KeyEnter:
				if !ctrl && !alt {
					if shift {
						return thisRef.do(deckapi.EditInput{Command: deckapi.CommandLineBreak})
					}
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandEnter})
				}
			}
			if k.Text != "" && !ctrl && !alt {
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandType, Text: k.Text})
			}
		} else {
			selected := len(e.Selected()) > 0
			step := 6.0
			if shift {
				step = 24
			}
			switch k.Code {
			case input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown:
				if ctrl && !selected && (k.Code == input.KeyUp || k.Code == input.KeyDown) {
					by := -1
					if k.Code == input.KeyDown {
						by = 1
					}
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandMoveSlide, By: by})
				}
				if selected && !ctrl && !alt {
					dx, dy := 0.0, 0.0
					switch k.Code {
					case input.KeyLeft:
						dx = -step
					case input.KeyRight:
						dx = step
					case input.KeyUp:
						dy = -step
					default:
						dy = step
					}
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandNudge, X: dx, Y: dy})
				}
			case input.KeyDelete, input.KeyBackspace:
				if selected && !ctrl && !alt {
					return thisRef.do(deckapi.EditInput{Command: deckapi.CommandShapes})
				}
			}
			if k.Text != "" && !ctrl && !alt && len(e.Selected()) == 1 {
				return thisRef.do(deckapi.EditInput{Command: deckapi.CommandType, Text: k.Text})
			}
		}
	case ui.Paste:
		thisRef.paste(k.Text)
		return true
	}
	place, refs, boxes := thisRef.before()
	thisRef.changed = false
	taken := thisRef.View.Handle(ev)
	thisRef.after(place, refs, boxes)
	return taken
}

// before is the shown slide's shapes' references and geometry.
func (thisRef *slideView) before() (deckapi.Place, []string, map[string]deckapi.Box) {
	e := thisRef.Editor
	boxes := map[string]deckapi.Box{}
	var refs []string
	if e.Result != nil {
		for i, p := range e.Result.Shapes {
			ref := e.Ref(i)
			refs = append(refs, ref)
			boxes[ref] = edits.Box(ref, p.Shape)
		}
	}
	return edits.PlaceOf(e), refs, boxes
}

// after sends what the view changed itself.
func (thisRef *slideView) after(place deckapi.Place, refs []string, boxes map[string]deckapi.Box) {
	if !thisRef.changed {
		return
	}
	thisRef.changed = false
	e := thisRef.Editor
	if e.Index() == place.Slide && e.Result != nil && len(e.Result.Shapes) == len(refs) {
		var changed []deckapi.Box
		same := true
		for i, p := range e.Result.Shapes {
			ref := e.Ref(i)
			if ref != refs[i] {
				same = false
				break
			}
			if now := edits.Box(ref, p.Shape); now != boxes[ref] {
				changed = append(changed, now)
			}
		}
		if same && len(changed) > 0 {
			thisRef.m.Made(deckapi.EditInput{Command: deckapi.CommandGeometry, Boxes: changed}, place)
			return
		}
	}
	thisRef.m.Made(deckapi.EditInput{Command: deckapi.CommandSlide, Text: deckops.SlideText(e.Slide())}, place)
}

// copy puts the selected text on the terminal's clipboard (OSC 52 where
// the terminal takes it) and the view's own; with shapes selected (no
// caret in a text), the shapes, in the view's own clipboard (a terminal's
// clipboard carries text only).
func (thisRef *slideView) copy() {
	e := thisRef.Editor
	if !e.Editing() {
		if clip, err := edits.CopyShapes(e); err == nil && clip != nil {
			thisRef.shapes = clip.Encode()
		}
		return
	}
	text := e.Text.SelectedText()
	if text == "" {
		return
	}
	thisRef.clipboard, thisRef.shapes = text, nil
	if app := thisRef.App(); app != nil {
		app.Clipboard().Copy(text)
	}
}

func (thisRef *slideView) cut() {
	e := thisRef.Editor
	if !e.Editing() {
		if len(e.Selected()) > 0 {
			thisRef.copy()
			thisRef.do(deckapi.EditInput{Command: deckapi.CommandShapes})
		}
		return
	}
	if e.Text.Selection().Empty() {
		return
	}
	thisRef.copy()
	thisRef.do(deckapi.EditInput{Command: deckapi.CommandCut})
}

// pasteKey is Ctrl+V: the shapes copied last, else the text.
func (thisRef *slideView) pasteKey() {
	if !thisRef.Editor.Editing() && thisRef.shapes != nil {
		thisRef.do(deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: thisRef.shapes})
		return
	}
	thisRef.paste(thisRef.clipboard)
}

func (thisRef *slideView) paste(text string) {
	e := thisRef.Editor
	if !e.Editing() && len(e.Selected()) != 1 {
		return
	}
	if text = strings.ReplaceAll(text, "\r\n", "\n"); text != "" {
		thisRef.clipboard = text
		thisRef.do(deckapi.EditInput{Command: deckapi.CommandPaste, Text: text})
	}
}
