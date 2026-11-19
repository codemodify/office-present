package e2e

// The smoke test's host part (the owner, 2026-11-15: the pre-try gate,
// which is also the app's regression test): the four programs built as
// they ship, in fresh folders, used as a person uses them in a first
// session, each step small and named. The terminal UI runs in a
// pseudo-terminal and is driven by its keys and clicks; the web UI's
// server serves its page and passes its WebSocket on, through which the
// smoke watches the daemon as the page does; the desktop UI paints its
// window offscreen. What the person does in one UI is checked in the
// daemon every UI shares, and in the files written. The real windows,
// the real terminal and the browser are the VM part: e2e/smoke/vm.py,
// run by goframework's tools/pretry.py.
//
// After every change: go test ./e2e/ (this and the other end-to-end
// tests). Before a hand-off: python3 ~/go/src/goframework.io/tools/pretry.py office-present.

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"goframework.io/app-plugin/apptest"
)

// step runs one named step of the smoke as a subtest, so a failure names
// what broke. The steps after a failed one still run (each stands on its
// own where it can, as the VM part's do), unless a critical one failed:
// then the rest are skipped (they build on it).
func step(t *testing.T, name string, do func(t *testing.T)) { runStep(t, name, false, do) }

// critical is a step the rest build on.
func critical(t *testing.T, name string, do func(t *testing.T)) { runStep(t, name, true, do) }

func runStep(t *testing.T, name string, critical bool, do func(t *testing.T)) {
	t.Helper()
	if aborted[t] {
		t.Run(name, func(t *testing.T) { t.Skip("a critical step failed") })
		return
	}
	if !t.Run(name, do) {
		t.Fail()
		if critical {
			aborted[t] = true
		}
	}
}

// aborted marks a smoke whose critical step failed.
var aborted = map[*testing.T]bool{}

const smokeWait = 15 * time.Second

// deckOf is a session's deck in its canonical text, as the daemon holds it
// ("" when it can't be read).
func deckOf(ctx context.Context, r *renderer, id string) string {
	snap, err := r.api.Snapshot(ctx, deckapi.SessionRef{Session: id})
	if err != nil {
		return ""
	}
	d, err := formats.FromBundle(snap.Bundle)
	if err != nil {
		return ""
	}
	return string(d.Deck.Canonical())
}

// waitDeck waits until holds says yes of the session's deck; false after
// timeout.
func waitDeck(ctx context.Context, r *renderer, id string, timeout time.Duration, holds func(deck string) bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if holds(deckOf(ctx, r, id)) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// has waits until the session's deck holds want.
func has(t *testing.T, ctx context.Context, r *renderer, id, want string) {
	t.Helper()
	if !waitDeck(ctx, r, id, smokeWait, func(deck string) bool { return strings.Contains(deck, want) }) {
		t.Fatalf("%q not in the daemon's deck:\n%.1200s", want, deckOf(ctx, r, id))
	}
}

// session is the open deck whose title is title, if any.
func (thisRef *renderer) session(title string) (deckapi.Session, bool) {
	for _, s := range thisRef.now().Sessions {
		if s.Title == title {
			return s, true
		}
	}
	return deckapi.Session{}, false
}

// slides is the number of slides of the session id.
func (thisRef *renderer) slides(id string) int {
	for _, s := range thisRef.now().Sessions {
		if s.ID == id {
			return s.Slides
		}
	}
	return -1
}

// fileHolds waits until the file at path is there and at least size bytes.
func fileHolds(t *testing.T, path string, size int64) {
	t.Helper()
	deadline := time.Now().Add(smokeWait)
	for {
		info, err := os.Stat(path)
		if err == nil && info.Size() >= size {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: not written (%v)", path, err)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// search runs a command by the command search (Alt+Q): its words typed,
// Enter.
func search(t *testing.T, tui *tty, words string) {
	t.Helper()
	tui.send(t, "\x1bq")
	tui.waitFor(t, "the search", smokeWait, "Search for a command")
	tui.typeText(t, words)
	time.Sleep(150 * time.Millisecond)
	tui.send(t, keyEnter)
	tui.waitUntil(t, "the search closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Search for a command") })
}

func TestSmoke(t *testing.T) {
	top := t // what is started lives for the whole smoke, not for the step that starts it
	daemonBinary := apptest.Build(t, "../daemon")
	tuiBinary := apptest.Build(t, "../tui")
	wuiBinary := apptest.Build(t, "../wui")
	guiBinary := apptest.Build(t, "../gui")
	places, port, page := apptest.NewPlaces(t), apptest.Address(t), apptest.Address(t)
	places.Set("GOFRAMEWORK_DESKTOP_UI_BACKEND", "offscreen")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// the person's files: a PowerPoint deck and a folder to save into
	files := t.TempDir()
	fixture, err := os.ReadFile("smoke/features.pptx")
	if err != nil {
		t.Fatal(err)
	}
	pptx := filepath.Join(files, "features.pptx")
	if err := os.WriteFile(pptx, fixture, 0o644); err != nil {
		t.Fatal(err)
	}

	var socket string
	var web *renderer
	var tui *tty
	var id string

	// the home's Documents folder, in the person's language where the
	// system names it so (user-dirs.dirs): where Save As starts for a new
	// file (the owner, 2026-11-19)
	documents := filepath.Join(places.Home, "Documents")
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		documents = filepath.Join(places.Home, "Documentos")
		if err := os.WriteFile(filepath.Join(places.Config, "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/Documentos\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(documents, 0o700); err != nil {
		t.Fatal(err)
	}

	critical(t, "daemon starts in an empty home", func(t *testing.T) {
		socket, _, _ = daemon(top, daemonBinary, places, port)
		places.Set("OFFICE_PRESENT_WUI_LISTEN", page)
		places.Set("OFFICE_PRESENT_WUI_DAEMON", "ws://"+port+"/clients")
	})
	critical(t, "web UI serves its page", func(t *testing.T) {
		apptest.Start(top, wuiBinary, apptest.Options{Env: places.Environ(), Addresses: []string{page}})
		for _, path := range []string{"/", "/app.js", "/fonts/fonts.css"} {
			response, err := http.Get("http://" + page + path)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if response.StatusCode != http.StatusOK || len(body) == 0 {
				t.Fatalf("GET %s: %d\n%.300s", path, response.StatusCode, body)
			}
			if path == "/" && !strings.Contains(string(body), "app.js") {
				t.Fatalf("GET /: no page\n%.400s", body)
			}
		}
	})
	critical(t, "web UI's WebSocket reaches the daemon", func(t *testing.T) {
		web = connect(top, ctx, "ws://"+page+"/clients", "", "web") // as the page does: no token, the server adds the daemon's
		web.wait(t, "the state through the web UI", func(s deckapi.State) bool { return s.Clients == 1 && len(s.Formats) > 0 })
	})
	step(t, "the daemon's Save As starts in the home's Documents folder", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows' Documents is the shell's Known Folder, not under HOME")
		}
		web.wait(t, "SaveFolder "+documents, func(s deckapi.State) bool { return s.SaveFolder == documents })
	})
	critical(t, "terminal UI opens a PowerPoint deck", func(t *testing.T) {
		tui = startTTY(top, "tui", tuiBinary, places.Environ(), "--daemon", socket, "--open", pptx)
		tui.waitFor(t, "the ribbon and the deck", smokeWait, "File", "Home", "Insert", "features.pptx")
		web.wait(t, "the daemon has it, in its own format", func(s deckapi.State) bool {
			return s.Clients == 2 && len(s.Sessions) == 1 && s.Sessions[0].Format == "pptx" && s.Sessions[0].Title == "features.pptx"
		})
		opened, _ := web.session("features.pptx")
		id = opened.ID
		tui.save("opened")
	})
	step(t, "terminal: a new slide (Ctrl+M, the GUI's key), Tab and typing fill its title", func(t *testing.T) {
		before := web.slides(id)
		// the GUI's keys alone (the owner, 2026-11-18): Ctrl+M as the kitty
		// keyboard protocol sends it (CSI 109;5u), told from Enter; no
		// status-line hint (the GUI has none)
		if strings.Contains(tui.text(), "new slide") {
			t.Errorf("the status line shows a hint the GUI has not")
		}
		// the deck loaded first (its slide count in the status line): a key
		// before that finds New slide off (the root of the step's flake)
		tui.waitFor(t, "the deck loaded", smokeWait, "Slide 1/")
		tui.send(t, "\x1b[109;5u")
		web.wait(t, "one slide more", func(deckapi.State) bool { return web.slides(id) == before+1 })
		tui.send(t, keyTab)
		time.Sleep(150 * time.Millisecond)
		tui.typeText(t, "Smoke title")
		has(t, ctx, web, id, "Smoke title")
		tui.send(t, keyEscape)
		tui.save("new-slide")
	})
	step(t, "terminal: a shape from the command search, typing on it while selected", func(t *testing.T) {
		search(t, tui, "Rectangle")
		has(t, ctx, web, id, "shape=rect")
		tui.typeText(t, "Shape words")
		has(t, ctx, web, id, "Shape words")
		tui.send(t, keyEscape)
		tui.save("shape")
	})
	step(t, "terminal: Enter on a selected shape starts editing it", func(t *testing.T) {
		search(t, tui, "Oval")
		has(t, ctx, web, id, "shape=ellipse")
		tui.send(t, keyEnter)
		time.Sleep(150 * time.Millisecond)
		tui.typeText(t, "Entered")
		has(t, ctx, web, id, "Entered")
		tui.send(t, keyEscape)
	})
	step(t, "terminal: a chart from the command search", func(t *testing.T) {
		search(t, tui, "Column chart")
		has(t, ctx, web, id, "chart")
		tui.send(t, keyEscape)
		tui.save("chart")
	})
	step(t, "terminal: Ctrl+S saves the .pptx in its own format", func(t *testing.T) {
		tui.send(t, ctrl('s'))
		web.wait(t, "saved", func(s deckapi.State) bool { return len(s.Sessions) == 1 && !s.Sessions[0].Dirty })
		data, err := os.ReadFile(pptx)
		if err != nil {
			t.Fatal(err)
		}
		read, err := formats.Read(pptx, data, nil)
		if err != nil || !strings.Contains(string(read.Deck.Deck.Canonical()), "Shape words") {
			t.Fatalf("the saved .pptx: %v", err)
		}
	})
	step(t, "terminal: F12 saves as the native .xdeck", func(t *testing.T) {
		tui.send(t, "\x1b[24~")
		tui.waitFor(t, "Save As asks for a name", smokeWait, "Save As", "features.pptx")
		for range len("pptx") {
			tui.send(t, keyBackspace)
		}
		tui.typeText(t, "xdeck")
		tui.send(t, keyEnter)
		fileHolds(t, filepath.Join(files, "features.xdeck"), 100)
		web.wait(t, "the session is the .xdeck now", func(s deckapi.State) bool {
			return len(s.Sessions) == 1 && s.Sessions[0].Format == "xdeck" && !s.Sessions[0].Dirty
		})
	})
	step(t, "terminal: Export as PDF from the command search asks for the name", func(t *testing.T) {
		tui.send(t, "\x1bq")
		tui.waitFor(t, "the search", smokeWait, "Search for a command")
		tui.typeText(t, "Export as PDF")
		time.Sleep(150 * time.Millisecond)
		tui.send(t, keyEnter)
		tui.waitUntil(t, "the name asked, or a PDF written", smokeWait, func(screen string) bool {
			_, err := os.Stat(filepath.Join(files, "features.pdf"))
			return strings.Contains(screen, "File name") || err == nil
		})
		if strings.Contains(tui.text(), "File name") {
			tui.send(t, keyEscape) // canceled: File › Export writes it below
			return
		}
		os.Remove(filepath.Join(files, "features.pdf"))
		t.Errorf("the name was not asked: the search's Enter reached the Export as PDF prompt too (written under the suggested name)")
	})
	step(t, "terminal: Alt+F drops the File menu, the GUI's rows (no backstage)", func(t *testing.T) {
		tui.send(t, "\x1bf") // Alt+F (the owner, 2026-11-17)
		tui.waitFor(t, "the File menu", smokeWait, "New", "Open…", "Save as…", "Export", "Settings…")
		tui.save("file-menu")
		if strings.Contains(tui.text(), "← Present") {
			t.Errorf("a backstage showed")
		}
		tui.send(t, keyEscape)
		tui.waitUntil(t, "the menu closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Settings…") })
	})
	step(t, "terminal: File › Settings… has General and Appearance", func(t *testing.T) {
		tui.click(t, "File")
		tui.waitFor(t, "the File menu", smokeWait, "Settings…")
		tui.click(t, "Settings…")
		tui.waitFor(t, "Settings", smokeWait, "General", "Appearance", "Presenter view")
		tui.save("settings")
		tui.send(t, keyEscape)
		tui.waitUntil(t, "Settings closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Appearance") })
	})
	step(t, "terminal: File › Export › PDF writes the PDF", func(t *testing.T) {
		tui.click(t, "File")
		tui.waitFor(t, "the File menu", smokeWait, "Export")
		tui.click(t, "Export")
		tui.waitFor(t, "Export's formats", smokeWait, "PDF (.pdf)…", "Handouts")
		tui.click(t, "PDF (.pdf)…")
		tui.waitFor(t, "the name asked", smokeWait, "features.pdf")
		tui.send(t, keyEnter)
		fileHolds(t, filepath.Join(files, "features.pdf"), 1000)
		head, _ := os.ReadFile(filepath.Join(files, "features.pdf"))
		if !strings.HasPrefix(string(head), "%PDF-") {
			t.Fatalf("not a PDF: %.20q", head)
		}
		tui.waitFor(t, "back at the deck", smokeWait, "features.xdeck")
		tui.save("exported")
		// the keys go back to the slide: Tab selects a shape, typing edits it
		tui.send(t, keyTab)
		time.Sleep(150 * time.Millisecond)
		tui.typeText(t, "zzq")
		if !waitDeck(ctx, web, id, 3*time.Second, func(deck string) bool { return strings.Contains(deck, "zzq") }) {
			tui.save("after-export")
			t.Errorf("after Export as PDF the keys did not reach the slide")
		}
		tui.send(t, keyEscape)
		tui.send(t, keyEscape)
	})
	step(t, "desktop UI paints the native .xdeck offscreen", func(t *testing.T) {
		folder := t.TempDir()
		command := exec.CommandContext(ctx, guiBinary, "--headless", "--daemon", socket, "--open", filepath.Join(files, "features.xdeck"))
		command.Dir, command.Env = folder, places.Environ()
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		picture, err := os.ReadFile(filepath.Join(folder, "office-present-gui.png"))
		if err != nil || len(picture) < 5000 {
			t.Fatalf("the frame: %d bytes, %v", len(picture), err)
		}
		if out := os.Getenv("SMOKE_OUT"); out != "" {
			os.MkdirAll(out, 0o755)
			os.WriteFile(filepath.Join(out, "gui-headless.png"), picture, 0o644)
		}
	})
	step(t, "terminal: F5 presents from the beginning, Escape ends the show", func(t *testing.T) {
		tui.send(t, "\x1b[15~")
		web.wait(t, "a show running", func(s deckapi.State) bool { return len(s.Shows) == 1 && s.Shows[0].Number == 1 })
		tui.save("show")
		tui.send(t, " ")
		web.wait(t, "the next slide", func(s deckapi.State) bool { return len(s.Shows) == 1 && s.Shows[0].Number == 2 })
		tui.send(t, keyEscape)
		web.wait(t, "the show ended", func(s deckapi.State) bool { return len(s.Shows) == 0 })
	})
	step(t, "terminal: Ctrl+Z undoes, Ctrl+Y redoes", func(t *testing.T) {
		count := func(deck string) int { return strings.Count(deck, "shape=star") }
		stars := count(deckOf(ctx, web, id))
		search(t, tui, "Star")
		if !waitDeck(ctx, web, id, smokeWait, func(deck string) bool { return count(deck) == stars+1 }) {
			t.Fatal("no star added")
		}
		tui.send(t, keyEscape)
		tui.send(t, ctrl('z'))
		if waitDeck(ctx, web, id, 3*time.Second, func(deck string) bool { return count(deck) == stars }) {
			tui.send(t, ctrl('y'))
			if !waitDeck(ctx, web, id, smokeWait, func(deck string) bool { return count(deck) == stars+1 }) {
				t.Error("Ctrl+Y did not make it again")
			}
			return
		}
		if resumeIfStopped(tui.terminal.PID()) {
			t.Errorf("Ctrl+Z suspended the terminal UI (terminal-ui's app.suspend) in place of Undo; resumed it")
		} else {
			t.Errorf("Ctrl+Z did not undo (terminal-ui's app.suspend is Ctrl+Z too: from a shell it may stop the program)")
		}
		tui.send(t, ctrl('l'))
		tui.save("after-ctrl-z")
		search(t, tui, "Undo")
		if !waitDeck(ctx, web, id, smokeWait, func(deck string) bool { return count(deck) == stars }) {
			tui.save("after-undo-search")
			t.Fatal("Undo from the search took nothing back either")
		}
	})
	step(t, "terminal: File › New makes a deck from a theme", func(t *testing.T) {
		tui.click(t, "File")
		tui.waitFor(t, "the File menu", smokeWait, "New", "Settings…")
		tui.click(t, "New")
		tui.waitFor(t, "the themes", smokeWait, "Blank presentation", "Harbour")
		tui.click(t, "Harbour")
		web.wait(t, "two decks open", func(s deckapi.State) bool { return len(s.Sessions) == 2 })
		var made deckapi.Session
		for _, s := range web.now().Sessions {
			if s.ID != id {
				made = s
			}
		}
		if made.Slides < 2 {
			t.Fatalf("the theme's deck: %+v", made)
		}
		tui.waitFor(t, "the terminal shows it", smokeWait, made.Title)
		tui.save("template")
	})
	step(t, "terminal: no key hints; the tab row's × (the GUI window's close) quits, the daemon goes on", func(t *testing.T) {
		// the GUI's keys alone and nothing the GUI doesn't show (the owner,
		// 2026-11-18): no ^Q Quit, no hints; the title bar's tools
		if text := tui.text(); strings.Contains(text, "Quit") || !strings.Contains(text, "Present Search Advanced Settings") {
			t.Errorf("the screen:\n%s", text)
		}
		tui.click(t, "×")
		for i := 0; i < 3 && !tui.ends(2*time.Second); i++ {
			if strings.Contains(tui.text(), "Don't save") {
				tui.click(t, "Don't save")
			}
		}
		if !tui.ends(5 * time.Second) {
			t.Errorf("× did not quit the terminal UI")
			tui.stop()
		}
		web.wait(t, "one UI left", func(s deckapi.State) bool { return s.Clients == 1 })
	})
}

func lastLine(screen string) string {
	lines := strings.Split(strings.TrimRight(screen, "\n "), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
