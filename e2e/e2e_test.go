// Package e2e runs office-presentd as a program, in folders of its own,
// and drives it as its renderers do: through internal/link, over its
// socket and its WebSocket; and its convert command as a script would.
package e2e

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/link"
	"github.com/codemodify/office-present/internal/templates"
	_ "github.com/codemodify/office-shared/fonts/noto"
	"github.com/codemodify/office-shared/ui/slideedit"
	"goframework.io/app-plugin/apptest"
)

// daemon starts office-presentd in the test's folders, its WebSocket on
// the port given, and returns once it listens.
func daemon(t *testing.T, binary string, places *apptest.Places, port string) (socket, websocket string, process *apptest.Process) {
	t.Helper()
	socket = "unix://" + filepath.ToSlash(filepath.Join(places.Runtime, "present.sock"))
	websocket = "ws://" + port + "/clients"
	places.Set("OFFICE_PRESENTD_LISTEN", socket+","+websocket)
	process = apptest.Start(t, binary, apptest.Options{Env: places.Environ(), Addresses: []string{socket, port}})
	return socket, websocket, process
}

func readToken(t *testing.T, places *apptest.Places) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(places.Runtime, "office-present", deckapi.TokenFile))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// renderer is a renderer's side: the API and the last state it was told.
type renderer struct {
	api   deckapi.Presentations
	lock  sync.Mutex
	state deckapi.State
}

func connect(t *testing.T, ctx context.Context, address, token, name string) *renderer {
	made := &renderer{}
	made.api = link.Start(ctx, link.Options{
		Address: address, Name: name, Version: "test", Token: token,
		State: func(state deckapi.State) {
			made.lock.Lock()
			made.state = state
			made.lock.Unlock()
		},
		Connected: func(bool) {},
		Failed:    func(err error) { t.Errorf("%s: %v", name, err) },
	})
	return made
}

func (thisRef *renderer) now() deckapi.State {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.state
}

func (thisRef *renderer) wait(t *testing.T, what string, condition func(deckapi.State) bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		state := thisRef.now()
		if condition(state) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come true: %+v", what, state)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// call retries a call until the renderer is connected.
func call[T any](t *testing.T, what string, f func() (T, error)) T {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		out, err := f()
		if err == nil {
			return out
		}
		if time.Now().After(deadline) || !strings.Contains(err.Error(), "not connected") {
			t.Fatalf("%s: %v", what, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// convertCLI runs office-presentd convert.
func convertCLI(t *testing.T, binary string, places *apptest.Places, args ...string) string {
	t.Helper()
	command := exec.Command(binary, append([]string{"convert"}, args...)...)
	command.Env = places.Environ()
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("convert %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// TestOpenEditSavePresent: a .pptx made by the converter from a theme is
// opened, edited by two renderers (the web UI's over the WebSocket, as
// commands at a place; the desktop's mirror over the socket), saved as
// .pptx (its own format), as .xdeck, exported as PDF, handouts and PNG;
// a show is started, stepped forward and back, as every renderer sees it;
// the daemon restarted after a kill finds an unsaved deck's recovery
// copy.
func TestOpenEditSavePresent(t *testing.T) {
	binary, places, port := apptest.Build(t, "../daemon"), apptest.NewPlaces(t), apptest.Address(t)
	dir := t.TempDir()
	theme, err := templates.New("harbour")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "theme.xdeck")
	if err := formats.WriteFile(theme, formats.XDeck, source); err != nil {
		t.Fatal(err)
	}
	pptx := filepath.Join(dir, "q3.pptx")
	convertCLI(t, binary, places, source, pptx)
	out := convertCLI(t, binary, places, "--to", "pdf", "--out", filepath.Join(dir, "pdf"), source, pptx)
	if !strings.Contains(out, "q3.pdf") {
		t.Fatalf("convert: %s", out)
	}

	socket, websocket, first := daemon(t, binary, places, port)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	desktop := connect(t, ctx, socket, "", "desktop")
	web := connect(t, ctx, websocket, readToken(t, places), "web")
	desktop.wait(t, "two renderers", func(s deckapi.State) bool { return s.Clients == 2 && len(s.Formats) > 0 })

	session := call(t, "open", func() (deckapi.Session, error) { return web.api.Open(ctx, deckapi.OpenInput{Path: pptx}) })
	if session.Format != "pptx" || session.Title != "q3.pptx" || session.Slides != 4 {
		t.Fatalf("opened %+v", session)
	}
	desktop.wait(t, "the desktop sees it", func(s deckapi.State) bool { return len(s.Sessions) == 1 })
	// the web UI: the view, a command at a place
	view := call(t, "view", func() (deckapi.View, error) { return web.api.View(ctx, deckapi.ViewInput{Session: session.ID, Slide: 0}) })
	if len(view.Slides) != 4 || len(view.Shapes) < 2 || view.Slides[0].Title != "Presentation title" {
		t.Fatalf("view %+v", view)
	}
	title := view.Shapes[0]
	if title.Kind != "slot" || len(title.Text.Blocks) != 1 {
		t.Fatalf("title %+v", title)
	}
	end := title.Text.Blocks[0].End
	caret := deckapi.Selection{Anchor: deckapi.Pos{C: title.Text.C, At: end}, Head: deckapi.Pos{C: title.Text.C, At: end}}
	result := call(t, "type", func() (deckapi.EditResult, error) {
		return web.api.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: 0, Place: deckapi.Place{Slide: 0, Shapes: []int{0}, Text: true, Selection: caret},
			Command: deckapi.CommandType, Text: ": Q3 review"})
	})
	if result.Rev != 1 || !result.Place.Text {
		t.Fatalf("type: %+v", result)
	}
	// the desktop's mirror: a snapshot, the same command applied to both
	snap := call(t, "snapshot", func() (deckapi.Snapshot, error) { return desktop.api.Snapshot(ctx, deckapi.SessionRef{Session: session.ID}) })
	d, err := formats.FromBundle(snap.Bundle)
	if err != nil || edits.Hash(d) != result.Hash {
		t.Fatalf("the snapshot is not the edited deck: %v", err)
	}
	e, err := slideedit.New(d, edits.Options(d))
	if err != nil {
		t.Fatal(err)
	}
	e.Go(1)
	in := deckapi.EditInput{Session: session.ID, Rev: snap.Session.Rev, Place: edits.PlaceOf(e), Reselect: true, Command: deckapi.CommandNewSlide, Text: "title-only"}
	if err := edits.Apply(e, edits.For(e), in); err != nil {
		t.Fatal(err)
	}
	result = call(t, "edit", func() (deckapi.EditResult, error) { return desktop.api.Edit(ctx, in) })
	if result.Hash != edits.Hash(d) || result.Place.Slide != 2 {
		t.Fatalf("the mirror and the daemon differ: %+v", result)
	}
	e.Select(0)
	in = deckapi.EditInput{Session: session.ID, Rev: result.Rev, Place: edits.PlaceOf(e), Reselect: true, Command: deckapi.CommandType, Text: "Added by the desktop"}
	if err := edits.Apply(e, edits.For(e), in); err != nil {
		t.Fatal(err)
	}
	result = call(t, "edit", func() (deckapi.EditResult, error) { return desktop.api.Edit(ctx, in) })
	if result.Hash != edits.Hash(d) {
		t.Fatal("the mirror and the daemon differ after typing")
	}
	web.wait(t, "the web sees revision 3", func(s deckapi.State) bool {
		return len(s.Sessions) == 1 && s.Sessions[0].Rev == 3 && s.Sessions[0].Dirty && s.Sessions[0].Slides == 5
	})

	// saved in its own format (Q1), as .xdeck, as PDF, handouts and PNG
	saved := call(t, "save", func() (deckapi.SaveResult, error) { return desktop.api.Save(ctx, deckapi.SessionRef{Session: session.ID}) })
	if !saved.Saved || saved.Format != "pptx" {
		t.Fatalf("save %+v", saved)
	}
	data, err := os.ReadFile(pptx)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := formats.Read(pptx, data, nil)
	if err != nil || len(reopened.Deck.Deck.Slides) != 5 || reopened.Deck.Deck.Slides[0].Title() != "Presentation title: Q3 review" ||
		reopened.Deck.Deck.Slides[2].Title() != "Added by the desktop" {
		t.Fatalf("the saved .pptx: %v", err)
	}
	pdf := call(t, "export", func() (deckapi.ExportResult, error) {
		return web.api.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: "pdf", Path: filepath.Join(dir, "q3.pdf")})
	})
	if info, err := os.Stat(pdf.Path); err != nil || info.Size() < 1000 || pdf.Pages != 5 {
		t.Fatalf("pdf %+v %v", pdf, err)
	}
	handouts := call(t, "handouts", func() (deckapi.ExportResult, error) {
		return web.api.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: "pdf", Handouts: 6})
	})
	if handouts.Pages != 1 || !bytes.HasPrefix(handouts.Data, []byte("%PDF")) {
		t.Fatalf("handouts: %d pages", handouts.Pages)
	}
	png := call(t, "png", func() (deckapi.ExportResult, error) {
		return web.api.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: "png", Slide: 0, Width: 800})
	})
	if !bytes.HasPrefix(png.Data, []byte("\x89PNG")) || png.Name != "q3-01.png" {
		t.Fatalf("png %q", png.Name)
	}
	pictures := call(t, "pictures", func() (deckapi.ExportResult, error) {
		return web.api.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: "png", All: true, Path: filepath.Join(dir, "slides"), Width: 640})
	})
	if len(pictures.Files) != 5 {
		t.Fatalf("pictures %q", pictures.Files)
	}
	xdeck := filepath.Join(dir, "q3.xdeck")
	saved = call(t, "save as", func() (deckapi.SaveResult, error) {
		return web.api.SaveAs(ctx, deckapi.SaveAsInput{Session: session.ID, Path: xdeck})
	})
	if !saved.Saved || saved.Format != "xdeck" {
		t.Fatalf("save as %+v", saved)
	}
	desktop.wait(t, "the session is the .xdeck now", func(s deckapi.State) bool {
		return len(s.Sessions) == 1 && s.Sessions[0].Format == "xdeck" && !s.Sessions[0].Dirty
	})

	// a show: started by the web UI (a phone's remote), seen by the desktop
	show := call(t, "present", func() (deckapi.Show, error) {
		return web.api.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowStart, Slide: -1})
	})
	if show.Slide != 0 || show.Total != 5 || show.Next != 1 || !strings.Contains(show.Notes, "who you are") {
		t.Fatalf("start %+v", show)
	}
	call(t, "next", func() (deckapi.Show, error) {
		return web.api.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowNext})
	})
	desktop.wait(t, "the desktop sees slide 2", func(s deckapi.State) bool { return len(s.Shows) == 1 && s.Shows[0].Number == 2 })
	call(t, "next", func() (deckapi.Show, error) {
		return desktop.api.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowNext})
	})
	show = call(t, "prev", func() (deckapi.Show, error) {
		return desktop.api.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowPrev})
	})
	if show.Number != 2 || show.Slide != 1 {
		t.Fatalf("prev %+v", show)
	}
	screen := call(t, "the screen", func() (deckapi.Picture, error) {
		return web.api.Picture(ctx, deckapi.PictureInput{Session: session.ID, Slide: show.Slide, Building: true, Done: show.Done, Width: 640})
	})
	if screen.Width != 640 || screen.Height != 360 || !bytes.HasPrefix(screen.Data, []byte("\x89PNG")) {
		t.Fatalf("the show's picture: %dx%d", screen.Width, screen.Height)
	}
	call(t, "end", func() (deckapi.Show, error) {
		return web.api.Present(ctx, deckapi.PresentInput{Session: session.ID, Action: deckapi.ShowEnd})
	})
	desktop.wait(t, "the show ended", func(s deckapi.State) bool { return len(s.Shows) == 0 })

	// undo across renderers: the desktop's step taken back by the web
	r := call(t, "undo", func() (deckapi.EditResult, error) { return web.api.Undo(ctx, deckapi.SessionRef{Session: session.ID}) })
	if !r.CanRedo {
		t.Fatalf("undo %+v", r)
	}
	r = call(t, "redo", func() (deckapi.EditResult, error) { return web.api.Redo(ctx, deckapi.SessionRef{Session: session.ID}) })

	// an unsaved change outlives the daemon (a kill: no clean stop)
	call(t, "edit", func() (deckapi.EditResult, error) {
		return desktop.api.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: r.Rev, Place: deckapi.Place{Slide: 0},
			Command: deckapi.CommandNewSlide, Text: "blank"})
	})
	time.Sleep(3 * time.Second) // the recovery copy written (2 s after the change)
	first.Kill()
	daemon(t, binary, places, port)
	desktop.wait(t, "the recovered deck", func(s deckapi.State) bool { return len(s.Recovered) == 1 && len(s.Sessions) == 0 })
	state := desktop.now()
	if state.Recovered[0].Path != xdeck {
		t.Fatalf("recovered %+v", state.Recovered)
	}
	state = call(t, "recover", func() (deckapi.State, error) {
		return desktop.api.Recover(ctx, deckapi.RecoverInput{ID: state.Recovered[0].ID})
	})
	snap = call(t, "snapshot", func() (deckapi.Snapshot, error) {
		return desktop.api.Snapshot(ctx, deckapi.SessionRef{Session: state.Sessions[0].ID})
	})
	if !snap.Session.Dirty || snap.Session.Slides != 6 {
		t.Fatalf("recovered: %+v", snap.Session)
	}
}

// TestReadOnlyAndPasswords: the daemon as a program opens a .ppt
// (LibreOffice's) by path and a .key (office-shared's iwork test builder)
// uploaded over the web UI's WebSocket, both imported: Save asks for a
// name, Save As writes .pptx, the .ppt is never written over; the
// converter reads both. An encrypted .odp uploaded over the WebSocket
// says it needs a password (the declared error crosses), a wrong one
// says so, the right one opens it unsaved; an edit to it writes no
// recovery copy, and the password is in no output and no file of the
// daemon's.
func TestReadOnlyAndPasswords(t *testing.T) {
	binary, places, port := apptest.Build(t, "../daemon"), apptest.NewPlaces(t), apptest.Address(t)
	dir := t.TempDir()
	testdata := filepath.Join("..", "internal", "formats", "testdata")
	copyIn := func(name string) string {
		data, err := os.ReadFile(filepath.Join(testdata, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ppt, key, odp := copyIn("plain.ppt"), copyIn("review.key"), copyIn("enc-plain.odp")
	pptBefore, _ := os.ReadFile(ppt)
	convertCLI(t, binary, places, ppt, filepath.Join(dir, "converted.pptx"))
	convertCLI(t, binary, places, "--to", "odp", "--out", filepath.Join(dir, "out"), key)
	if _, err := os.Stat(filepath.Join(dir, "out", "review.odp")); err != nil {
		t.Fatal(err)
	}

	socket, websocket, process := daemon(t, binary, places, port)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	desktop := connect(t, ctx, socket, "", "desktop")
	web := connect(t, ctx, websocket, readToken(t, places), "web")
	desktop.wait(t, "two renderers", func(s deckapi.State) bool { return s.Clients == 2 && len(s.Formats) > 0 })

	session := call(t, "open the .ppt", func() (deckapi.Session, error) { return desktop.api.Open(ctx, deckapi.OpenInput{Path: ppt}) })
	if session.Imported != formats.PPT || session.Path != "" || session.Slides != 2 {
		t.Fatalf("the .ppt: %+v", session)
	}
	if r := call(t, "save", func() (deckapi.SaveResult, error) { return desktop.api.Save(ctx, deckapi.SessionRef{Session: session.ID}) }); !r.NeedsSaveAs {
		t.Fatalf("save of an imported .ppt: %+v", r)
	}
	saved := filepath.Join(dir, "plain.pptx")
	call(t, "save as", func() (deckapi.SaveResult, error) {
		return desktop.api.SaveAs(ctx, deckapi.SaveAsInput{Session: session.ID, Path: saved, Format: formats.PPTX, Confirm: true})
	})
	if after, _ := os.ReadFile(ppt); !bytes.Equal(after, pptBefore) {
		t.Fatal("the .ppt was written")
	}
	data, _ := os.ReadFile(saved)
	if opened, err := formats.Read(saved, data, nil); err != nil || !strings.Contains(string(opened.Deck.Deck.Canonical()), "A plain deck") {
		t.Fatalf("the .pptx saved: %v", err)
	}
	keyData, _ := os.ReadFile(key)
	session = call(t, "upload the .key", func() (deckapi.Session, error) {
		return web.api.Open(ctx, deckapi.OpenInput{Name: "review.key", Data: keyData})
	})
	if session.Imported != formats.Key || session.Path != "" || session.Slides != 2 {
		t.Fatalf("the .key: %+v", session)
	}

	odpData, _ := os.ReadFile(odp)
	if _, err := web.api.Open(ctx, deckapi.OpenInput{Name: "enc-plain.odp", Data: odpData}); !errors.Is(err, deckapi.ErrNeedsPassword) || !strings.Contains(err.Error(), "enc-plain.odp") {
		t.Fatalf("no password: %v", err)
	}
	const wrong, right = "not-the-one-7Q", "secret"
	if _, err := web.api.Open(ctx, deckapi.OpenInput{Name: "enc-plain.odp", Data: odpData, Password: []byte(wrong)}); !errors.Is(err, deckapi.ErrWrongPassword) {
		t.Fatalf("a wrong password: %v", err)
	}
	session = call(t, "open with the password", func() (deckapi.Session, error) {
		return web.api.Open(ctx, deckapi.OpenInput{Name: "enc-plain.odp", Data: odpData, Password: []byte(right)})
	})
	if session.Path != "" || session.Format != formats.ODP || session.Compat[len(session.Compat)-1] != formats.Protected {
		t.Fatalf("opened: %+v", session)
	}
	call(t, "edit", func() (deckapi.EditResult, error) {
		return desktop.api.Edit(ctx, deckapi.EditInput{Session: session.ID, Rev: 0, Place: deckapi.Place{Slide: 0}, Command: deckapi.CommandNewSlide, Text: "blank"})
	})
	time.Sleep(3 * time.Second) // a recovery copy would be written 2 s after the change
	process.Stop()
	if strings.Contains(process.Output(), wrong) {
		t.Fatal("a password in the daemon's output")
	}
	var copies []string
	filepath.WalkDir(places.Root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".xdeck") {
			copies = append(copies, path)
		}
		if data, err := os.ReadFile(path); err == nil && bytes.Contains(data, []byte(wrong)) {
			t.Errorf("a password in %s", path)
		}
		return nil
	})
	if len(copies) != 0 {
		t.Fatalf("recovery copies of a protected deck: %q", copies)
	}
}
