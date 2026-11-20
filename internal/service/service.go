// Package service is what office-presentd serves: deckapi.Presentations
// over the open sessions every renderer shares. Each session holds a
// deck, a slideedit editor whose history is the session's undo history
// (the place of each command comes with it), the file it came from and
// its format, a recovery copy written a moment after each change
// (office-ux.md 2.8: always on; AutoSave is off, Q7), and its slide show
// while one runs (every renderer follows it: the presenter's notes in a
// second window or terminal, a browser's remote control). A file changed
// on disk by another program is read again when the session has no
// unsaved changes, and said otherwise. The renderers' tests run it in
// their own process.
package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/templates"
	"github.com/codemodify/office-shared/deckbundle"
	"github.com/codemodify/office-shared/fonts"
	"github.com/codemodify/office-shared/present"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// Options are what the service needs from its daemon.
type Options struct {
	// Recovery is the folder of the recovery copies (the state folder's
	// recovery/); "" keeps none.
	Recovery string
	// Home is where Files starts, the user's home folder.
	Home string
	// SaveFolder is the State's SaveFolder: where Save As starts for a
	// deck never saved (the daemon's userdirs.DocumentsFolder).
	SaveFolder string
	// Publish tells every renderer the newest state; it is called under
	// the service's lock, so it must not wait (clienthost's SetState
	// never does).
	Publish func(deckapi.State)
	// Changed is told the settings changed, for the daemon to keep them
	// (Settings).
	Changed func()
	// Settings are the settings kept.
	Settings deckapi.Settings
	// RecoveryDelay is how long after a change the recovery copy is
	// written (2 s when 0).
	RecoveryDelay time.Duration
	// Watch watches the sessions' files (vfs-watch); off in tests that
	// need no watching.
	Watch bool
	// Now is the shows' clock (nil: time.Now); tests give their own.
	Now func() time.Time
	// Log hears what goes wrong in the background.
	Log func(format string, v ...any)
}

// Service is the sessions every renderer shares.
type Service struct {
	options   Options
	lock      sync.Mutex
	sessions  map[string]*session
	order     []string
	next      int // the next session's number
	untitled  int // the next "Presentation N"
	settings  deckapi.Settings
	clients   int
	recovered []recovered
	ctx       context.Context
	stop      context.CancelFunc
}

// session is an open deck.
type session struct {
	id, title, path, format, imported string
	compat                            []string
	doc                               *deckbundle.Document
	editor                            *slideedit.Editor
	registry                          *edits.Commands
	rev                               int
	hash, savedHash                   string
	notice                            string
	recovery                          *time.Timer
	disk                              fileStamp // the file as last read or written here
	opened                            string    // when it opened, its recovery copy's name with its id
	unwatch                           func()
	show                              *showState
	// drops counts the recovery copy's removals (saved, closed): a write
	// begun before one removes what it wrote
	drops int
	// protected: opened with its password, so no recovery copy (it
	// would hold the deck in the clear)
	protected bool
}

// showState is a session's slide show.
type showState struct {
	show  *present.Show
	timer *time.Timer
}

// New starts the service: the recovery copies a crash left are listed
// (State.Recovered).
func New(options Options) *Service {
	if options.RecoveryDelay == 0 {
		options.RecoveryDelay = 2 * time.Second
	}
	if options.Log == nil {
		options.Log = func(string, ...any) {}
	}
	if options.Publish == nil {
		options.Publish = func(deckapi.State) {}
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	ctx, stop := context.WithCancel(context.Background())
	s := &Service{options: options, sessions: map[string]*session{}, next: 1, untitled: 1,
		settings: options.Settings, ctx: ctx, stop: stop}
	s.recovered = listRecovered(options.Recovery)
	return s
}

// Shutdown stops the service's background work: the pending recovery
// copies written now, the watchers and the shows' timers stopped.
func (thisRef *Service) Shutdown() {
	thisRef.lock.Lock()
	sessions := make([]*session, 0, len(thisRef.sessions))
	for _, id := range thisRef.order {
		sessions = append(sessions, thisRef.sessions[id])
	}
	thisRef.lock.Unlock()
	for _, s := range sessions {
		thisRef.writeRecovery(s, true)
	}
	thisRef.stop()
	thisRef.lock.Lock()
	for _, s := range thisRef.sessions {
		if s.unwatch != nil {
			s.unwatch()
		}
		if s.show != nil && s.show.timer != nil {
			s.show.timer.Stop()
		}
	}
	thisRef.lock.Unlock()
}

// Settings are the settings kept, for the daemon's statefile.Saver.
func (thisRef *Service) Settings() deckapi.Settings {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.settings
}

// Publish tells every renderer the state as it is now (the daemon calls
// it as it starts).
func (thisRef *Service) Publish() {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.publishLocked()
}

func (thisRef *Service) publishLocked() { thisRef.options.Publish(thisRef.stateLocked()) }

func (thisRef *Service) stateLocked() deckapi.State {
	state := deckapi.State{Settings: thisRef.settings, Formats: formats.List, Clients: thisRef.clients,
		Sessions: []deckapi.Session{}, Fonts: fonts.Shared().Families(), Generics: fonts.Shared().Generics(),
		SaveFolder: thisRef.options.SaveFolder}
	for _, id := range thisRef.order {
		s := thisRef.sessions[id]
		state.Sessions = append(state.Sessions, s.info())
		if s.show != nil {
			state.Shows = append(state.Shows, s.showInfo())
		}
	}
	for _, r := range thisRef.recovered {
		state.Recovered = append(state.Recovered, r.Recovered)
	}
	return state
}

func (thisRef *session) info() deckapi.Session {
	return deckapi.Session{ID: thisRef.id, Title: thisRef.title, Path: thisRef.path, Format: thisRef.format,
		Imported: thisRef.imported, Rev: thisRef.rev, Dirty: thisRef.hash != thisRef.savedHash,
		CanUndo: thisRef.editor.Text.CanUndo(), CanRedo: thisRef.editor.Text.CanRedo(),
		Slides: len(thisRef.doc.Deck.Slides), Compat: thisRef.compat, Notice: thisRef.notice}
}

// Connected counts a renderer coming (+1) or going (−1).
func (thisRef *Service) Connected(delta int) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.clients += delta
	thisRef.publishLocked()
}

func (thisRef *Service) State(context.Context) (deckapi.State, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.stateLocked(), nil
}

// errNoSession is the error for a session that is not open.
var errNoSession = errors.New("no such presentation open (closed in another window?)")

func (thisRef *Service) get(id string) (*session, error) {
	s := thisRef.sessions[id]
	if s == nil {
		return nil, fmt.Errorf("%s: %w", id, errNoSession)
	}
	return s, nil
}

// add opens a session of a deck; dirty: it has changes no file holds (a
// recovered deck).
func (thisRef *Service) add(d *deckbundle.Document, title, path, format, imported string, compat []string, dirty bool) (*session, error) {
	e, err := edits.Editor(d)
	if err != nil {
		return nil, err
	}
	s := &session{id: "s" + strconv.Itoa(thisRef.next), title: title, path: path, format: format, imported: imported,
		compat: compat, doc: d, editor: e, registry: edits.For(e), opened: formats.NewID()}
	thisRef.next++
	s.hash = edits.Hash(d)
	s.savedHash = s.hash
	if dirty {
		s.savedHash = ""
	}
	if path != "" {
		s.disk = stamp(path)
	}
	thisRef.sessions[s.id] = s
	thisRef.order = append(thisRef.order, s.id)
	if dirty {
		thisRef.scheduleRecovery(s)
	}
	thisRef.watch(s)
	return s, nil
}

func (thisRef *Service) untitledLocked() string {
	title := "Presentation " + strconv.Itoa(thisRef.untitled)
	thisRef.untitled++
	return title
}

func (thisRef *Service) New(_ context.Context, in deckapi.NewInput) (deckapi.Session, error) {
	var d *deckbundle.Document
	var err error
	if in.Template == "" {
		d, err = formats.Blank()
	} else {
		d, err = templates.New(in.Template)
	}
	if err != nil {
		return deckapi.Session{}, err
	}
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.add(d, thisRef.untitledLocked(), "", formats.XDeck, "", nil, false)
	if err != nil {
		return deckapi.Session{}, err
	}
	thisRef.publishLocked()
	return s.info(), nil
}

func (thisRef *Service) Open(_ context.Context, in deckapi.OpenInput) (deckapi.Session, error) {
	defer clear(in.Password) // used for this call only: never kept
	var data []byte
	name, path := in.Name, ""
	if in.Path != "" {
		abs, err := filepath.Abs(in.Path)
		if err != nil {
			return deckapi.Session{}, err
		}
		path, name = abs, filepath.Base(abs)
		thisRef.lock.Lock()
		for _, id := range thisRef.order {
			if s := thisRef.sessions[id]; s.path == path {
				thisRef.lock.Unlock()
				return s.info(), nil
			}
		}
		thisRef.lock.Unlock()
		if data, err = readFile(path); err != nil {
			return deckapi.Session{}, err
		}
	} else {
		if name == "" {
			return deckapi.Session{}, errors.New("open needs a path, or the bytes and the name of a file")
		}
		if len(in.Data) > formats.MaxSize {
			return deckapi.Session{}, fmt.Errorf("%s is over %d MB", name, formats.MaxSize>>20)
		}
		data = in.Data
	}
	opened, err := formats.Read(name, data, in.Password)
	if err != nil {
		return deckapi.Session{}, err
	}
	format, imported := opened.Format, ""
	if f, ok := formats.ByID(format); !ok || !f.Save {
		imported, format = format, formats.XDeck
	}
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	keepPath := path
	if imported != "" || in.Path == "" || opened.Protected {
		// Save asks for a name: the original is never written over (an
		// encrypted one not with its contents in the clear)
		keepPath = ""
	}
	s, err := thisRef.add(opened.Deck, name, keepPath, format, imported, opened.Compat, false)
	if err != nil {
		return deckapi.Session{}, err
	}
	s.protected = opened.Protected
	thisRef.publishLocked()
	return s.info(), nil
}

// readFile reads a file within formats.MaxSize.
func readFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder", filepath.Base(path))
	}
	if info.Size() > formats.MaxSize {
		return nil, fmt.Errorf("%s is over %d MB", filepath.Base(path), formats.MaxSize>>20)
	}
	return os.ReadFile(path)
}

func (thisRef *Service) Snapshot(_ context.Context, in deckapi.SessionRef) (deckapi.Snapshot, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.Snapshot{}, err
	}
	data, err := formats.Bundle(s.doc)
	if err != nil {
		return deckapi.Snapshot{}, err
	}
	return deckapi.Snapshot{Session: s.info(), Bundle: data}, nil
}

func (thisRef *Service) View(_ context.Context, in deckapi.ViewInput) (deckapi.View, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.View{}, err
	}
	v, err := edits.View(s.doc, in.Slide)
	v.Session, v.Rev = s.id, s.rev
	return v, err
}

func (thisRef *Service) Picture(_ context.Context, in deckapi.PictureInput) (deckapi.Picture, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.Picture{}, err
	}
	if in.Slide < 0 || in.Slide >= len(s.doc.Deck.Slides) {
		return deckapi.Picture{}, fmt.Errorf("no slide %d", in.Slide+1)
	}
	format := in.Format
	if format == "" {
		format = formats.PNG
	}
	width := in.Width
	if width <= 0 {
		width = 1280
	}
	var buf bytes.Buffer
	w, h, err := formats.PictureAt(s.doc, s.doc.Deck.Slides[in.Slide], format, width, in.Building, in.Done, &buf)
	if err != nil {
		return deckapi.Picture{}, err
	}
	mime := "image/png"
	if format == formats.SVG {
		mime = "image/svg+xml"
	}
	return deckapi.Picture{Data: buf.Bytes(), Type: mime, Width: w, Height: h, Rev: s.rev}, nil
}

// changed records a change: a new revision, the show told, the state
// told, the recovery copy scheduled.
func (thisRef *Service) changedLocked(s *session) deckapi.EditResult {
	s.rev++
	s.hash = edits.Hash(s.doc)
	s.notice = ""
	if s.show != nil {
		s.show.show.Refresh()
		thisRef.scheduleShowLocked(s)
	}
	thisRef.scheduleRecovery(s)
	thisRef.publishLocked()
	return deckapi.EditResult{Rev: s.rev, Place: edits.PlaceOf(s.editor), Hash: s.hash,
		CanUndo: s.editor.Text.CanUndo(), CanRedo: s.editor.Text.CanRedo()}
}

func (thisRef *Service) Edit(_ context.Context, in deckapi.EditInput) (deckapi.EditResult, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.EditResult{}, err
	}
	if in.Rev != s.rev {
		return deckapi.EditResult{}, fmt.Errorf("%s: the presentation changed meanwhile (revision %d, not %d)", deckapi.Stale, s.rev, in.Rev)
	}
	edits.Put(s.editor, in.Place, in.Reselect)
	if err := edits.Apply(s.editor, s.registry, in); err != nil {
		return deckapi.EditResult{}, err
	}
	return thisRef.changedLocked(s), nil
}

// CopyShapes copies the shapes selected at a place (the daemon's editor
// put there, as Edit does), changing nothing.
func (thisRef *Service) CopyShapes(_ context.Context, in deckapi.CopyInput) (deckapi.ShapesClip, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.ShapesClip{}, err
	}
	if len(in.Slides) > 0 {
		clip, err := edits.CopySlides(s.editor, in.Slides...)
		if err != nil || clip == nil {
			return deckapi.ShapesClip{}, err
		}
		return deckapi.ShapesClip{Native: clip.Encode()}, nil
	}
	in.Place.Text, in.Place.Notes = false, false
	edits.Put(s.editor, in.Place, false)
	clip, err := edits.CopyShapes(s.editor)
	if err != nil || clip == nil {
		return deckapi.ShapesClip{}, err
	}
	out := deckapi.ShapesClip{Native: clip.Encode()}
	out.PNG, _ = edits.ShapesPicture(s.editor, "png")
	out.SVG, _ = edits.ShapesPicture(s.editor, "svg")
	return out, nil
}

func (thisRef *Service) Undo(_ context.Context, in deckapi.SessionRef) (deckapi.EditResult, error) {
	return thisRef.history(in.Session, true)
}

func (thisRef *Service) Redo(_ context.Context, in deckapi.SessionRef) (deckapi.EditResult, error) {
	return thisRef.history(in.Session, false)
}

func (thisRef *Service) history(id string, undo bool) (deckapi.EditResult, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(id)
	if err != nil {
		return deckapi.EditResult{}, err
	}
	t := s.editor.Text
	if undo && !t.CanUndo() || !undo && !t.CanRedo() {
		return deckapi.EditResult{Rev: s.rev, Place: edits.PlaceOf(s.editor), Hash: s.hash, CanUndo: t.CanUndo(), CanRedo: t.CanRedo()}, nil
	}
	if undo {
		err = s.editor.Undo()
	} else {
		err = s.editor.Redo()
	}
	if err != nil {
		return deckapi.EditResult{}, err
	}
	return thisRef.changedLocked(s), nil
}

func (thisRef *Service) SetSettings(_ context.Context, in deckapi.Settings) (deckapi.State, error) {
	thisRef.lock.Lock()
	thisRef.settings = in
	thisRef.publishLocked()
	state := thisRef.stateLocked()
	thisRef.lock.Unlock()
	if thisRef.options.Changed != nil {
		thisRef.options.Changed()
	}
	return state, nil
}

func (thisRef *Service) Templates(context.Context) ([]deckapi.Template, error) {
	return templates.List, nil
}

// copyLocked is a session's deck read again from its bundle's bytes: a
// copy to write or lay out outside the lock.
func copyLocked(s *session) (*deckbundle.Document, error) {
	data, err := formats.Bundle(s.doc)
	if err != nil {
		return nil, err
	}
	return formats.FromBundle(data)
}

func (thisRef *Service) Save(ctx context.Context, in deckapi.SessionRef) (deckapi.SaveResult, error) {
	thisRef.lock.Lock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		thisRef.lock.Unlock()
		return deckapi.SaveResult{}, err
	}
	if s.path == "" {
		thisRef.lock.Unlock()
		return deckapi.SaveResult{NeedsSaveAs: true, Format: s.format}, nil
	}
	path, format := s.path, s.format
	thisRef.lock.Unlock()
	return thisRef.write(in.Session, path, format)
}

func (thisRef *Service) SaveAs(_ context.Context, in deckapi.SaveAsInput) (deckapi.SaveResult, error) {
	if in.Path == "" {
		return deckapi.SaveResult{}, errors.New("save as needs a file name")
	}
	path, err := filepath.Abs(in.Path)
	if err != nil {
		return deckapi.SaveResult{}, err
	}
	format := in.Format
	if format == "" {
		if format = formats.Of(path); format == "" {
			format = formats.XDeck
			path += ".xdeck"
		}
	}
	if f, ok := formats.ByID(format); !ok || !f.Save {
		return deckapi.SaveResult{}, fmt.Errorf("presentations are not saved as %q: Export writes PDF and pictures", format)
	}
	if !in.Confirm {
		thisRef.lock.Lock()
		s, err := thisRef.get(in.Session)
		if err != nil {
			thisRef.lock.Unlock()
			return deckapi.SaveResult{}, err
		}
		d, err := copyLocked(s)
		thisRef.lock.Unlock()
		if err != nil {
			return deckapi.SaveResult{}, err
		}
		if lost := formats.Lost(d, format); len(lost) > 0 {
			return deckapi.SaveResult{Path: path, Format: format, Lost: lost}, nil
		}
	}
	return thisRef.write(in.Session, path, format)
}

// write writes a session to a file in a format, which it then is.
func (thisRef *Service) write(id, path, format string) (deckapi.SaveResult, error) {
	thisRef.lock.Lock()
	s, err := thisRef.get(id)
	if err != nil {
		thisRef.lock.Unlock()
		return deckapi.SaveResult{}, err
	}
	d, err := copyLocked(s)
	hash := s.hash
	thisRef.lock.Unlock()
	if err != nil {
		return deckapi.SaveResult{}, err
	}
	if err := formats.WriteFile(d, format, path); err != nil {
		return deckapi.SaveResult{}, fmt.Errorf("saving %s: %w", filepath.Base(path), err)
	}
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if s = thisRef.sessions[id]; s == nil {
		return deckapi.SaveResult{Saved: true, Path: path, Format: format}, nil
	}
	moved := s.path != path
	s.path, s.format, s.imported, s.savedHash = path, format, "", hash
	s.protected = false // saved in the clear: recovery copies as for any file
	s.title = filepath.Base(path)
	s.disk = stamp(path)
	s.notice = ""
	if moved {
		thisRef.watch(s)
	}
	if s.hash == s.savedHash {
		thisRef.dropRecovery(s)
	}
	thisRef.publishLocked()
	return deckapi.SaveResult{Saved: true, Path: path, Format: format}, nil
}

// export writes a deck in a format: PDF (handouts, notes), a slide's
// picture, every slide's pictures into a folder (path), or any format.
func export(d *deckbundle.Document, in deckapi.ExportInput, stem, path string) (deckapi.ExportResult, error) {
	f, ok := formats.ByID(in.Format)
	if !ok {
		return deckapi.ExportResult{}, fmt.Errorf("%q: %w", in.Format, formats.ErrUnknown)
	}
	result := deckapi.ExportResult{Name: stem + f.Ext}
	if (in.Format == formats.PNG || in.Format == formats.SVG) && in.All {
		if path == "" {
			return deckapi.ExportResult{}, errors.New("every slide's pictures need a folder")
		}
		files, err := formats.Pictures(d, in.Format, path, stem, in.Width)
		result.Path, result.Files = path, files
		return result, err
	}
	write := func(w io.Writer) error {
		switch in.Format {
		case formats.PDF:
			resolver := fonts.NewResolver(pdfFonts)
			pages, err := formats.WritePDF(d, w, formats.PDFOptions{Handouts: in.Handouts, Notes: in.Notes, Fonts: resolver})
			result.Pages, result.Notes = pages, fontNotes(resolver)
			return err
		case formats.PNG, formats.SVG:
			if in.Slide < 0 || in.Slide >= len(d.Deck.Slides) {
				return fmt.Errorf("no slide %d", in.Slide+1)
			}
			_, _, err := formats.Picture(d, d.Deck.Slides[in.Slide], in.Format, in.Width, w)
			return err
		}
		return formats.Write(d, in.Format, w)
	}
	if in.Format == formats.PNG || in.Format == formats.SVG {
		result.Name = fmt.Sprintf("%s-%02d%s", stem, in.Slide+1, f.Ext)
	}
	if path == "" {
		var buf bytes.Buffer
		if err := write(&buf); err != nil {
			return deckapi.ExportResult{}, err
		}
		result.Data = buf.Bytes()
		return result, nil
	}
	if err := formats.Atomic(path, write); err != nil {
		return deckapi.ExportResult{}, err
	}
	result.Path = path
	return result, nil
}

// pdfFonts are the PDF Resolver's options (tests give it a folder of
// faces).
var pdfFonts = fonts.Options{}

// fontNotes say which faces a PDF laid out with resolver could not embed
// (their licence forbids it: OS/2 fsType), so their text took the next
// font.
func fontNotes(resolver *fonts.Resolver) []string {
	var out []string
	for _, face := range resolver.Restricted() {
		out = append(out, face+": its licence forbids embedding it in a PDF; drawn with the next font")
	}
	return out
}

func (thisRef *Service) Export(_ context.Context, in deckapi.ExportInput) (deckapi.ExportResult, error) {
	thisRef.lock.Lock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		thisRef.lock.Unlock()
		return deckapi.ExportResult{}, err
	}
	d, err := copyLocked(s)
	stem := strings.TrimSuffix(s.title, filepath.Ext(s.title))
	thisRef.lock.Unlock()
	if err != nil {
		return deckapi.ExportResult{}, err
	}
	path := ""
	if in.Path != "" {
		if path, err = filepath.Abs(in.Path); err != nil {
			return deckapi.ExportResult{}, err
		}
	}
	return export(d, in, stem, path)
}

func (thisRef *Service) Close(_ context.Context, in deckapi.CloseInput) (deckapi.State, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.State{}, err
	}
	if s.hash != s.savedHash && !in.Discard {
		return deckapi.State{}, fmt.Errorf("%s: %q has changes that are not saved", deckapi.Unsaved, s.title)
	}
	thisRef.dropRecovery(s)
	if s.unwatch != nil {
		s.unwatch()
	}
	thisRef.endShowLocked(s)
	delete(thisRef.sessions, s.id)
	thisRef.order = slices.DeleteFunc(thisRef.order, func(id string) bool { return id == s.id })
	thisRef.publishLocked()
	return thisRef.stateLocked(), nil
}

func (thisRef *Service) Files(_ context.Context, folder string) (deckapi.Folder, error) {
	if folder == "" {
		folder = thisRef.options.Home
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return deckapi.Folder{}, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return deckapi.Folder{}, err
	}
	out := deckapi.Folder{Path: abs, Entries: []deckapi.File{}}
	if parent := filepath.Dir(abs); parent != abs {
		out.Parent = parent
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		file := deckapi.File{Name: name, Path: filepath.Join(abs, name), Folder: entry.IsDir()}
		if !file.Folder {
			switch formats.Of(name) {
			case "", formats.PDF, formats.PNG, formats.SVG:
				continue
			}
			file.Size = info.Size()
		}
		file.Modified = info.ModTime().UTC().Format(time.RFC3339)
		out.Entries = append(out.Entries, file)
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		if out.Entries[i].Folder != out.Entries[j].Folder {
			return out.Entries[i].Folder
		}
		return strings.ToLower(out.Entries[i].Name) < strings.ToLower(out.Entries[j].Name)
	})
	return out, nil
}

func (thisRef *Service) Convert(_ context.Context, in deckapi.ConvertInput) (deckapi.ConvertResult, error) {
	return Convert(in)
}

// Convert converts a file to another without a session (the daemon's
// "convert" command and the API's Convert): PNG and SVG write every
// slide shown into the folder Out.
func Convert(in deckapi.ConvertInput) (deckapi.ConvertResult, error) {
	if in.In == "" || in.Out == "" {
		return deckapi.ConvertResult{}, errors.New("convert needs an input and an output file")
	}
	data, err := readFile(in.In)
	if err != nil {
		return deckapi.ConvertResult{}, err
	}
	opened, err := formats.Read(in.In, data, nil)
	if err != nil {
		return deckapi.ConvertResult{}, err
	}
	format := in.Format
	if format == "" {
		if format = formats.Of(in.Out); format == "" {
			return deckapi.ConvertResult{}, fmt.Errorf("%s: the output's extension names no format (.xdeck, .pptx, .odp, .pdf; --to png or svg for pictures)", filepath.Base(in.Out))
		}
	}
	f, ok := formats.ByID(format)
	if !ok {
		return deckapi.ConvertResult{}, fmt.Errorf("%s: presentations are not written as %q", filepath.Base(in.Out), format)
	}
	out, err := filepath.Abs(in.Out)
	if err != nil {
		return deckapi.ConvertResult{}, err
	}
	if inAbs, _ := filepath.Abs(in.In); inAbs == out {
		return deckapi.ConvertResult{}, errors.New("the output is the input: give another file")
	}
	result := deckapi.ConvertResult{Out: out}
	if f.Save {
		result.Notes = formats.Lost(opened.Deck, format)
	}
	stem := strings.TrimSuffix(filepath.Base(in.In), filepath.Ext(in.In))
	exported, err := export(opened.Deck, deckapi.ExportInput{Format: format, Handouts: in.Handouts, Notes: in.Notes,
		All: format == formats.PNG || format == formats.SVG}, stem, out)
	result.Files = exported.Files
	return result, err
}

// ---- slide shows ----------------------------------------------------------

// showOptions are how the daemon runs a show: slides with an `advance`
// advance by themselves.
func (thisRef *Service) showOptions() present.Options {
	return present.Options{Timed: true, Now: thisRef.options.Now}
}

func (thisRef *session) showInfo() deckapi.Show {
	v := thisRef.show.show.View()
	out := deckapi.Show{Session: thisRef.id, Running: true, Slide: -1, Next: -1, Number: v.Number, Total: v.Total, Done: v.Done,
		Clicks: v.Clicks, ClicksLeft: v.ClicksLeft, NextDone: v.NextDone, Section: v.Section,
		ElapsedMS: v.Elapsed.Milliseconds(), OnSlideMS: v.OnSlide.Milliseconds(), Paused: v.Paused, Ended: v.Ended, Rev: thisRef.rev}
	switch v.Screen {
	case present.Black:
		out.Screen = "black"
	case present.White:
		out.Screen = "white"
	}
	index := func(target any) int {
		for i, s := range thisRef.doc.Deck.Slides {
			if any(s) == target {
				return i
			}
		}
		return -1
	}
	if v.Slide != nil {
		out.Slide, out.ID, out.Title = index(v.Slide), v.Slide.ID(), v.Slide.Title()
		out.Notes = edits.NotesText(v.Slide)
	}
	if v.Next != nil {
		out.Next, out.NextTitle = index(v.Next), v.Next.Title()
	}
	return out
}

// scheduleShowLocked advances a timed slide when its time is up.
func (thisRef *Service) scheduleShowLocked(s *session) {
	st := s.show
	if st.timer != nil {
		st.timer.Stop()
		st.timer = nil
	}
	due, ok := st.show.Due()
	if !ok {
		return
	}
	st.timer = time.AfterFunc(due+10*time.Millisecond, func() {
		thisRef.lock.Lock()
		defer thisRef.lock.Unlock()
		if s.show != st || thisRef.sessions[s.id] != s {
			return
		}
		if st.show.Tick() {
			thisRef.publishLocked()
		}
		thisRef.scheduleShowLocked(s)
	})
}

// showChangedLocked puts a running show on a session's new deck (read
// again from disk) at the place it was.
func (thisRef *Service) showChangedLocked(s *session) {
	if s.show == nil {
		return
	}
	place := s.show.show.State()
	s.show.show = present.New(s.doc.Deck, thisRef.showOptions())
	s.show.show.Restore(place)
	thisRef.scheduleShowLocked(s)
}

func (thisRef *Service) endShowLocked(s *session) {
	if s.show == nil {
		return
	}
	if s.show.timer != nil {
		s.show.timer.Stop()
	}
	s.show = nil
}

func (thisRef *Service) Present(_ context.Context, in deckapi.PresentInput) (deckapi.Show, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s, err := thisRef.get(in.Session)
	if err != nil {
		return deckapi.Show{}, err
	}
	if in.Action == deckapi.ShowStart {
		thisRef.endShowLocked(s)
		show := present.New(s.doc.Deck, thisRef.showOptions())
		if in.Slide >= 0 && in.Slide < len(s.doc.Deck.Slides) {
			show.GoToSlide(s.doc.Deck.Slides[in.Slide].ID())
		}
		if v := show.View(); v.Slide == nil {
			return deckapi.Show{}, errors.New("every slide is hidden: there is nothing to show")
		}
		s.show = &showState{show: show}
	} else if s.show == nil {
		return deckapi.Show{Session: s.id, Slide: -1, Next: -1}, errors.New("no slide show is running")
	}
	show := s.show.show
	switch in.Action {
	case deckapi.ShowStart:
	case deckapi.ShowNext:
		show.Next()
	case deckapi.ShowPrev:
		show.Prev()
	case deckapi.ShowGoTo:
		if !show.GoTo(in.N) {
			_, total := show.Position()
			return s.showInfo(), fmt.Errorf("no slide %d in the show (1 to %d)", in.N, total)
		}
	case deckapi.ShowBlack:
		show.SetScreen(present.Black)
	case deckapi.ShowWhite:
		show.SetScreen(present.White)
	case deckapi.ShowPause:
		show.Pause()
	case deckapi.ShowResume:
		show.Resume()
	case deckapi.ShowReset:
		show.ResetTimer()
	case deckapi.ShowEnd:
		thisRef.endShowLocked(s)
		thisRef.publishLocked()
		return deckapi.Show{Session: s.id, Slide: -1, Next: -1}, nil
	default:
		return s.showInfo(), fmt.Errorf("no show action %q", in.Action)
	}
	thisRef.scheduleShowLocked(s)
	thisRef.publishLocked()
	return s.showInfo(), nil
}
