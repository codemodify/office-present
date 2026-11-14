package service

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	_ "github.com/codemodify/office-shared/fonts/fontstest"
	"github.com/codemodify/office-shared/ui/slideedit"
)

var _ deckapi.Presentations = (*Service)(nil)

// mirror is a renderer's copy: a slideedit editor over the snapshot,
// applying the same commands.
type mirror struct {
	e   *slideedit.Editor
	reg *edits.Commands
	rev int
}

func newMirror(t *testing.T, s *Service, id string) *mirror {
	t.Helper()
	snap, err := s.Snapshot(context.Background(), deckapi.SessionRef{Session: id})
	if err != nil {
		t.Fatal(err)
	}
	d, err := formats.FromBundle(snap.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	e, err := slideedit.New(d, edits.Options(d))
	if err != nil {
		t.Fatal(err)
	}
	return &mirror{e: e, reg: edits.For(e), rev: snap.Session.Rev}
}

// edit applies a command to the mirror and the service, and checks both
// stayed alike.
func (thisRef *mirror) edit(t *testing.T, s *Service, id string, in deckapi.EditInput) deckapi.EditResult {
	t.Helper()
	in.Session, in.Rev, in.Place = id, thisRef.rev, edits.PlaceOf(thisRef.e)
	in.Reselect = true
	if err := edits.Apply(thisRef.e, thisRef.reg, in); err != nil {
		t.Fatalf("%s locally: %v", in.Command, err)
	}
	thisRef.rev++
	got, err := s.Edit(context.Background(), in)
	if err != nil {
		t.Fatalf("%s: %v", in.Command, err)
	}
	if got.Rev != thisRef.rev || got.Hash != edits.Hash(thisRef.e.Doc) {
		t.Fatalf("%s: the mirror and the daemon differ: %+v, mirror %s", in.Command, got, edits.Hash(thisRef.e.Doc))
	}
	return got
}

func newService(t *testing.T, recovery string) (*Service, *[]deckapi.State) {
	var states []deckapi.State
	s := New(Options{Recovery: recovery, Home: t.TempDir(), RecoveryDelay: 20 * time.Millisecond,
		Publish: func(state deckapi.State) { states = append(states, state) }})
	t.Cleanup(s.Shutdown)
	return s, &states
}

func TestEditUndoSave(t *testing.T) {
	ctx := context.Background()
	s, states := newService(t, "")
	session, err := s.New(ctx, deckapi.NewInput{})
	if err != nil {
		t.Fatal(err)
	}
	if session.Title != "Presentation 1" || session.Format != formats.XDeck || session.Dirty || session.Slides != 1 {
		t.Fatalf("new: %+v", session)
	}
	m := newMirror(t, s, session.ID)
	m.e.Select(0)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Quarterly review"})
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: "title-content"})
	m.e.Select(0)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Where the money went"})
	m.e.Select(1)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Rent flat"})
	m.edit(t, s, session.ID, deckapi.EditInput{Command: "home.bullets"})
	m.e.EditNotes()
	got := m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Point at the travel line."})
	if got.Place.Slide != 1 || !got.Place.Notes {
		t.Fatalf("the daemon's place: %+v", got.Place)
	}
	if _, err := s.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: 1, Command: deckapi.CommandType, Text: "x"}); err == nil || !strings.HasPrefix(err.Error(), deckapi.Stale) {
		t.Fatalf("an old revision: %v", err)
	}
	if _, err := s.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: m.rev, Command: "edit.undo"}); err == nil {
		t.Fatal("undo as an edit")
	}
	st, _ := s.State(ctx)
	if !st.Sessions[0].Dirty || !st.Sessions[0].CanUndo || st.Sessions[0].Slides != 2 || len(*states) == 0 {
		t.Fatalf("state: %+v", st.Sessions[0])
	}
	r, err := s.Undo(ctx, deckapi.SessionRef{Session: session.ID})
	if err != nil || !r.CanRedo {
		t.Fatalf("undo: %+v %v", r, err)
	}
	if _, err := s.Redo(ctx, deckapi.SessionRef{Session: session.ID}); err != nil {
		t.Fatal(err)
	}
	// Save asks for a name; Save As .pptx, then Ctrl+S keeps .pptx
	if r, _ := s.Save(ctx, deckapi.SessionRef{Session: session.ID}); !r.NeedsSaveAs {
		t.Fatalf("save of a new deck: %+v", r)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "review.pptx")
	saved, err := s.SaveAs(ctx, deckapi.SaveAsInput{Session: session.ID, Path: path, Confirm: true})
	if err != nil || !saved.Saved || saved.Format != formats.PPTX {
		t.Fatalf("save as: %+v %v", saved, err)
	}
	st, _ = s.State(ctx)
	if st.Sessions[0].Dirty || st.Sessions[0].Title != "review.pptx" {
		t.Fatalf("after save as: %+v", st.Sessions[0])
	}
	m = newMirror(t, s, session.ID)
	m.e.Go(0)
	m.e.Select(0)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "!"})
	if r, err := s.Save(ctx, deckapi.SessionRef{Session: session.ID}); err != nil || r.Format != formats.PPTX {
		t.Fatalf("save: %+v %v", r, err)
	}
	data, _ := os.ReadFile(path)
	again, err := formats.Read(path, data, nil)
	if err != nil || len(again.Deck.Deck.Slides) != 2 || again.Deck.Deck.Slides[0].Title() != "Quarterly review!" ||
		!strings.Contains(edits.NotesText(again.Deck.Deck.Slides[1]), "travel line") {
		t.Fatalf("read back: %v %s", err, again.Deck.Deck.Canonical())
	}
	// a file open is not opened twice
	if o, _ := s.Open(ctx, deckapi.OpenInput{Path: path}); o.ID != session.ID {
		t.Fatalf("opened twice: %+v", o)
	}
	// close asks, then discards
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "?"})
	if _, err := s.Close(ctx, deckapi.CloseInput{Session: session.ID}); err == nil || !strings.HasPrefix(err.Error(), deckapi.Unsaved) {
		t.Fatalf("close with changes: %v", err)
	}
	if st, err := s.Close(ctx, deckapi.CloseInput{Session: session.ID, Discard: true}); err != nil || len(st.Sessions) != 0 {
		t.Fatalf("close: %v", err)
	}
}

func TestExports(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, "")
	session, err := s.New(ctx, deckapi.NewInput{Template: "paper"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pdf, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: formats.PDF, Path: filepath.Join(dir, "deck.pdf")})
	if err != nil || pdf.Pages != 4 {
		t.Fatalf("pdf: %+v %v", pdf, err)
	}
	handouts, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: formats.PDF, Handouts: 3, Notes: true})
	if err != nil || handouts.Pages != 2 || !bytes.HasPrefix(handouts.Data, []byte("%PDF")) {
		t.Fatalf("handouts: pages %d %v", handouts.Pages, err)
	}
	notes, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: formats.PDF, Notes: true})
	if err != nil || notes.Pages != 4 {
		t.Fatalf("notes pages: %d %v", notes.Pages, err)
	}
	one, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: formats.PNG, Slide: 1, Width: 640})
	if err != nil || !bytes.HasPrefix(one.Data, []byte("\x89PNG")) || one.Name != "Presentation 1-02.png" {
		t.Fatalf("png: %s %v", one.Name, err)
	}
	all, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: formats.SVG, All: true, Path: filepath.Join(dir, "svg")})
	if err != nil || len(all.Files) != 4 {
		t.Fatalf("svg: %+v %v", all, err)
	}
	if data, _ := os.ReadFile(all.Files[0]); !bytes.Contains(data, []byte("<svg")) {
		t.Fatal("not an svg")
	}
	for _, f := range []string{formats.PPTX, formats.ODP, formats.XDeck} {
		out, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: f})
		if err != nil || len(out.Data) == 0 {
			t.Fatalf("%s: %v", f, err)
		}
		back, err := formats.Read(out.Name, out.Data, nil)
		if err != nil || len(back.Deck.Deck.Slides) != 4 {
			t.Fatalf("%s read back: %v", f, err)
		}
	}
	pic, err := s.Picture(ctx, deckapi.PictureInput{Session: session.ID, Slide: 0, Width: 320})
	if err != nil || pic.Width != 320 || pic.Height != 180 || pic.Type != "image/png" {
		t.Fatalf("picture: %+v %v", pic.Width, err)
	}
	v, err := s.View(ctx, deckapi.ViewInput{Session: session.ID, Slide: 1})
	if err != nil || v.Slide != 1 || len(v.Shapes) != 2 || v.Theme != "paper" {
		t.Fatalf("view: %+v %v", v, err)
	}
}

func TestConvert(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, "")
	session, _ := s.New(ctx, deckapi.NewInput{Template: "slate"})
	dir := t.TempDir()
	in := filepath.Join(dir, "talk.odp")
	if _, err := s.SaveAs(ctx, deckapi.SaveAsInput{Session: session.ID, Path: in, Confirm: true}); err != nil {
		t.Fatal(err)
	}
	r, err := Convert(deckapi.ConvertInput{In: in, Out: filepath.Join(dir, "talk.pdf")})
	if err != nil || r.Out == "" {
		t.Fatalf("pdf: %v", err)
	}
	r, err = Convert(deckapi.ConvertInput{In: in, Out: filepath.Join(dir, "pictures"), Format: formats.PNG})
	if err != nil || len(r.Files) != 4 || filepath.Base(r.Files[0]) != "talk-01.png" {
		t.Fatalf("png: %+v %v", r, err)
	}
	if _, err := Convert(deckapi.ConvertInput{In: in, Out: in}); err == nil {
		t.Fatal("the output is the input")
	}
	for name, want := range map[string]string{"old.ppt": "not a PowerPoint 97-2003", "talk.key": "not a Pages, Numbers or Keynote"} {
		path := filepath.Join(dir, name)
		os.WriteFile(path, []byte("x"), 0o644)
		if _, err := s.Open(ctx, deckapi.OpenInput{Path: path}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// the converter reads the read-only formats: a .ppt and a .key to .pptx
	for _, name := range []string{"plain.ppt", "review.key"} {
		r, err := Convert(deckapi.ConvertInput{In: filepath.Join("..", "formats", "testdata", name), Out: filepath.Join(dir, name+".pptx")})
		if err != nil || r.Out == "" {
			t.Fatalf("%s: %+v %v", name, r, err)
		}
	}
	// an encrypted file says it needs a password
	if _, err := Convert(deckapi.ConvertInput{In: filepath.Join("..", "formats", "testdata", "enc-plain.odp"), Out: filepath.Join(dir, "enc.pdf")}); !errors.Is(err, deckapi.ErrNeedsPassword) {
		t.Fatalf("an encrypted .odp: %v", err)
	}
}

func TestShow(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	var states []deckapi.State
	s := New(Options{Now: func() time.Time { return now }, Publish: func(st deckapi.State) { states = append(states, st) }})
	t.Cleanup(s.Shutdown)
	session, _ := s.New(ctx, deckapi.NewInput{Template: "plain"})
	m := newMirror(t, s, session.ID)
	m.e.Go(2)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: "slideshow.hide"})
	m.e.Go(1)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: "insert.textbox"})
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Builds in"})
	m.e.StopEditing()
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandAnimate, Text: "fade"})

	show, err := s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowStart, Slide: -1})
	if err != nil || show.Slide != 0 || show.Number != 1 || show.Total != 3 || show.Next != 1 || !strings.Contains(show.Notes, "who you are") {
		t.Fatalf("start: %+v %v", show, err)
	}
	if st, _ := s.State(ctx); len(st.Shows) != 1 || st.Shows[0].Session != session.ID {
		t.Fatalf("state's shows: %+v", st.Shows)
	}
	now = now.Add(90 * time.Second)
	show, _ = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowNext})
	if show.Slide != 1 || show.Done != 0 || show.ClicksLeft != 1 || show.Next != 1 || show.ElapsedMS != 90000 {
		t.Fatalf("next: %+v", show)
	}
	show, _ = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowNext})
	if show.Slide != 1 || show.Done != 1 || show.Next != 3 {
		t.Fatalf("the build: %+v", show)
	}
	show, _ = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowNext})
	if show.Slide != 3 || show.Number != 3 || show.Next != -1 {
		t.Fatalf("past the hidden slide: %+v", show)
	}
	show, _ = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowPrev})
	if show.Slide != 1 || show.Done != 1 {
		t.Fatalf("prev: %+v", show)
	}
	show, _ = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowBlack})
	if show.Screen != "black" {
		t.Fatalf("black: %+v", show)
	}
	s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowPause})
	now = now.Add(time.Minute)
	show, _ = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowGoTo, N: 1})
	if show.Slide != 0 || !show.Paused || show.ElapsedMS != 90000 {
		t.Fatalf("goto, paused: %+v", show)
	}
	if _, err := s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowGoTo, N: 9}); err == nil {
		t.Fatal("goto 9")
	}
	// an edit while presenting: the show follows the deck
	m.e.Go(0)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: "home.deleteslide"})
	if st, _ := s.State(ctx); st.Shows[0].Total != 2 {
		t.Fatalf("after a slide deleted: %+v", st.Shows[0])
	}
	show, err = s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowEnd})
	if err != nil || show.Running {
		t.Fatalf("end: %+v %v", show, err)
	}
	if st, _ := s.State(ctx); len(st.Shows) != 0 {
		t.Fatal("the show stayed")
	}
	if _, err := s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowNext}); err == nil {
		t.Fatal("next with no show")
	}
}

func TestTimedShow(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, "")
	session, _ := s.New(ctx, deckapi.NewInput{Template: "plain"})
	m := newMirror(t, s, session.ID)
	slide := string(m.e.Doc.Deck.Canonical())
	_ = slide
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandSlide, Text: "{#s1 layout=title advance=\"0.05s\"}\n:::: slide\n# Timed\n::::\n"})
	if _, err := s.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowStart, Slide: -1}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := s.State(ctx); len(st.Shows) == 1 && st.Shows[0].Slide == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the timed slide did not advance")
}

func TestRecovery(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := New(Options{Recovery: dir, RecoveryDelay: time.Millisecond})
	session, _ := s.New(ctx, deckapi.NewInput{})
	m := newMirror(t, s, session.ID)
	m.e.Select(0)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Unsaved title"})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if found, _ := filepath.Glob(filepath.Join(dir, "*.json")); len(found) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	// a crash: no Shutdown; the next daemon offers it
	again := New(Options{Recovery: dir})
	t.Cleanup(again.Shutdown)
	st, _ := again.State(ctx)
	if len(st.Recovered) != 1 || st.Recovered[0].Title != "Presentation 1" {
		t.Fatalf("recovered: %+v", st.Recovered)
	}
	st, err := again.Recover(ctx, deckapi.RecoverInput{ID: st.Recovered[0].ID})
	if err != nil || len(st.Sessions) != 1 || !st.Sessions[0].Dirty || len(st.Recovered) != 0 {
		t.Fatalf("recover: %+v %v", st, err)
	}
	snap, _ := again.Snapshot(ctx, deckapi.SessionRef{Session: st.Sessions[0].ID})
	d, _ := formats.FromBundle(snap.Bundle)
	if d.Deck.Slides[0].Title() != "Unsaved title" {
		t.Fatalf("recovered text: %s", d.Deck.Canonical())
	}
	s.Shutdown()
}

func TestWatch(t *testing.T) {
	ctx := context.Background()
	s := New(Options{Watch: true})
	t.Cleanup(s.Shutdown)
	session, _ := s.New(ctx, deckapi.NewInput{Template: "plain"})
	dir := t.TempDir()
	path := filepath.Join(dir, "deck.xdeck")
	if _, err := s.SaveAs(ctx, deckapi.SaveAsInput{Session: session.ID, Path: path}); err != nil {
		t.Fatal(err)
	}
	other, _ := s.New(ctx, deckapi.NewInput{Template: "slate"})
	time.Sleep(100 * time.Millisecond)
	// another program writes the file: the session reads it again
	if _, err := s.Export(ctx, deckapi.ExportInput{Session: other.ID, Format: formats.XDeck, Path: path}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st, _ := s.State(ctx)
		if st.Sessions[0].Notice == "Updated from disk." {
			v, _ := s.View(ctx, deckapi.ViewInput{Session: session.ID})
			if v.Theme != "slate" {
				t.Fatalf("read again: %s", v.Theme)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the change on disk was not read")
}

// TestPasswordAndImports: an encrypted .odp asks for its password
// (ErrNeedsPassword, then ErrWrongPassword for a wrong one), opens with
// the right one, and the password given is wiped; it opens with no path
// (Save asks for a name: the file is never written over in the clear)
// and writes no recovery copy until it is saved under a name. A .ppt and
// a .key open imported (Save asks for a name).
func TestPasswordAndImports(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := New(Options{Recovery: dir, Home: t.TempDir(), RecoveryDelay: time.Millisecond})
	t.Cleanup(s.Shutdown)
	src := filepath.Join(t.TempDir(), "enc-plain.odp")
	data, err := os.ReadFile(filepath.Join("..", "formats", "testdata", "enc-plain.odp"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(src, data, 0o600)
	if _, err := s.Open(ctx, deckapi.OpenInput{Path: src}); !errors.Is(err, deckapi.ErrNeedsPassword) || !strings.Contains(err.Error(), "enc-plain.odp") {
		t.Fatalf("no password: %v", err)
	}
	wrong := []byte("wrong")
	if _, err := s.Open(ctx, deckapi.OpenInput{Path: src, Password: wrong}); !errors.Is(err, deckapi.ErrWrongPassword) {
		t.Fatalf("a wrong password: %v", err)
	}
	password := []byte("secret")
	session, err := s.Open(ctx, deckapi.OpenInput{Path: src, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(password, make([]byte, 6)) || !bytes.Equal(wrong, make([]byte, 5)) {
		t.Errorf("the passwords were not wiped: %q %q", password, wrong)
	}
	if session.Path != "" || session.Format != formats.ODP || len(session.Compat) == 0 || session.Compat[0] != formats.Protected {
		t.Fatalf("opened: %+v", session)
	}
	m := newMirror(t, s, session.ID)
	m.e.Select(0)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Changed "})
	if r, err := s.Save(ctx, deckapi.SessionRef{Session: session.ID}); err != nil || !r.NeedsSaveAs {
		t.Fatalf("save: %+v %v", r, err)
	}
	time.Sleep(50 * time.Millisecond)
	if found, _ := filepath.Glob(filepath.Join(dir, "*")); len(found) != 0 {
		t.Fatalf("a recovery copy of a protected deck: %q", found)
	}
	if after, _ := os.ReadFile(src); !bytes.Equal(after, data) {
		t.Fatal("the encrypted file changed")
	}
	for _, c := range []struct{ file, imported string }{{"plain.ppt", formats.PPT}, {"review.key", formats.Key}} {
		data, err := os.ReadFile(filepath.Join("..", "formats", "testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		session, err := s.Open(ctx, deckapi.OpenInput{Name: c.file, Data: data})
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if session.Imported != c.imported || session.Path != "" || session.Format != formats.XDeck {
			t.Errorf("%s: %+v", c.file, session)
		}
		if r, err := s.Save(ctx, deckapi.SessionRef{Session: session.ID}); err != nil || !r.NeedsSaveAs {
			t.Errorf("%s: save: %+v %v", c.file, r, err)
		}
	}
}

// TestCopyShapes: the shapes selected at a place come back as the app's
// form and pictures, the deck unchanged; pasted by Edit, a copy more.
func TestCopyShapes(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, "")
	session, err := s.New(ctx, deckapi.NewInput{})
	if err != nil {
		t.Fatal(err)
	}
	m := newMirror(t, s, session.ID)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandShape, Text: "arrow"})
	place := edits.PlaceOf(m.e)
	rev := m.rev
	clip, err := s.CopyShapes(ctx, deckapi.CopyInput{Session: session.ID, Place: place})
	if err != nil || len(clip.Native) == 0 || len(clip.PNG) == 0 || !bytes.Contains(clip.SVG, []byte("<svg")) {
		t.Fatalf("copied %d, %d, %d bytes: %v", len(clip.Native), len(clip.PNG), len(clip.SVG), err)
	}
	st, _ := s.State(ctx)
	if st.Sessions[0].Rev != rev || st.Sessions[0].Dirty != true {
		t.Fatalf("copying changed the session: %+v", st.Sessions[0])
	}
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandPasteShapes, Data: clip.Native})
	if n := strings.Count(string(m.e.Doc.Deck.Canonical()), "shape=arrow"); n != 2 {
		t.Fatalf("%d arrows after the paste", n)
	}
	slides, err := s.CopyShapes(ctx, deckapi.CopyInput{Session: session.ID, Slides: []int{0}})
	if err != nil || !bytes.Contains(slides.Native, []byte(`"slides"`)) {
		t.Fatalf("the slide copied: %s, %v", slides.Native, err)
	}
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandPasteSlides, Data: slides.Native})
	if m.e.Count() != 2 {
		t.Fatalf("%d slides after the paste", m.e.Count())
	}
	empty, err := s.CopyShapes(ctx, deckapi.CopyInput{Session: session.ID, Place: deckapi.Place{Slide: 0}})
	if err != nil || len(empty.Native) != 0 {
		t.Fatalf("nothing selected copied %d bytes: %v", len(empty.Native), err)
	}
}

// TestShapeTyping: the WUI's path (no mirror; each edit sent at the place
// the daemon's last result gave): a shape added by Insert > Shapes, then
// typed into, its text in the deck.
func TestShapeTyping(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, "")
	session, err := s.New(ctx, deckapi.NewInput{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: session.Rev, Command: deckapi.CommandShape, Text: "ellipse", Reselect: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Place.Shapes) != 1 {
		t.Fatalf("the shape is not selected: %+v", got.Place)
	}
	for _, text := range []string{"In", " the shape"} {
		if got, err = s.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: got.Rev, Place: got.Place, Command: deckapi.CommandType, Text: text, Reselect: true}); err != nil {
			t.Fatalf("typing %q: %v", text, err)
		}
	}
	m := newMirror(t, s, session.ID)
	shapes := m.e.Slide().Shapes
	shape := shapes[len(shapes)-1]
	if preset, _ := shape.Attr.Get("shape"); preset != "ellipse" || shape.Body == nil || shape.Body.PlainText() != "In the shape" {
		t.Fatalf("the ellipse's text: %+v\n%s", shape, m.e.Doc.Deck.Canonical())
	}
}
