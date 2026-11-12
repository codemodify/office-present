// Package mirror is a Go renderer's copy of a session's deck (deckapi's
// model): a slideedit editor the renderer draws and edits, each edit
// applied to it at once and sent to office-presentd as the same command
// at the same place, in order, on a goroutine of its own. The daemon's
// answer says whether both stayed alike (the deck's hash); when not, when
// the daemon refused an edit, after an undo or redo (the daemon's
// history), and when another renderer changed the deck (a newer Rev in
// the state), the mirror takes a new snapshot, keeping the slide shown.
package mirror

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-shared/deck"
	"github.com/codemodify/office-shared/deckbundle"
	"github.com/codemodify/office-shared/ui/slideedit"
)

// Options are a mirror's renderer.
type Options struct {
	// API is the daemon's.
	API deckapi.Presentations
	// Post runs a function on the renderer's UI goroutine.
	Post func(func())
	// NewEditor makes the editor for a deck (slideedit.New with the
	// renderer's layout options); nil: edits.Options.
	NewEditor func(d *deckbundle.Document) (*slideedit.Editor, error)
	// Loaded is told, on the UI goroutine, the editor's deck was replaced
	// (a snapshot taken): first is the first one.
	Loaded func(first bool)
	// Failed is told, on the UI goroutine, what went wrong.
	Failed func(err error)
}

// Mirror is a session's deck in a renderer. Its methods run on the UI
// goroutine.
type Mirror struct {
	options  Options
	Session  deckapi.Session
	Editor   *slideedit.Editor
	Registry *edits.Commands
	rev      int
	syncing  bool // a snapshot asked for
	// reselected: the place was put anew since the last command (the
	// editor told a change of slide or selection outside Do)
	reselected bool
	doing      bool
	calls      chan func(context.Context)
	ctx        context.Context
	stop       context.CancelFunc
	once       sync.Once
}

// Open starts a mirror of a session: its snapshot is taken at once (the
// editor is nil until Loaded).
func Open(session deckapi.Session, options Options) *Mirror {
	if options.NewEditor == nil {
		options.NewEditor = func(d *deckbundle.Document) (*slideedit.Editor, error) { return slideedit.New(d, edits.Options(d)) }
	}
	ctx, stop := context.WithCancel(context.Background())
	m := &Mirror{options: options, Session: session, calls: make(chan func(context.Context), 4096), ctx: ctx, stop: stop}
	go m.run()
	m.Resync()
	return m
}

// Close stops the mirror's calls.
func (thisRef *Mirror) Close() { thisRef.once.Do(thisRef.stop) }

// run makes the calls in order.
func (thisRef *Mirror) run() {
	for {
		select {
		case <-thisRef.ctx.Done():
			return
		case call := <-thisRef.calls:
			call(thisRef.ctx)
		}
	}
}

func (thisRef *Mirror) call(f func(context.Context)) {
	select {
	case thisRef.calls <- f:
	case <-thisRef.ctx.Done():
	}
}

func (thisRef *Mirror) post(f func()) {
	if thisRef.ctx.Err() == nil {
		thisRef.options.Post(func() {
			if thisRef.ctx.Err() == nil {
				f()
			}
		})
	}
}

func (thisRef *Mirror) failed(err error) {
	if thisRef.options.Failed != nil && err != nil {
		thisRef.options.Failed(err)
	}
}

// Ready tells the first snapshot is loaded.
func (thisRef *Mirror) Ready() bool { return thisRef.Editor != nil }

// Doing tells the mirror is applying a command or a snapshot to its
// editor: a renderer listening to the editor's changes tells its own
// from the mirror's.
func (thisRef *Mirror) Doing() bool { return thisRef.doing }

// Syncing tells a snapshot is on its way.
func (thisRef *Mirror) Syncing() bool { return thisRef.syncing }

// Rev is the revision the mirror holds (its edits counted as they are
// sent).
func (thisRef *Mirror) Rev() int { return thisRef.rev }

// Resync takes a new snapshot (once at a time).
func (thisRef *Mirror) Resync() {
	if thisRef.syncing {
		return
	}
	thisRef.syncing = true
	id := thisRef.Session.ID
	thisRef.call(func(ctx context.Context) {
		snap, err := thisRef.options.API.Snapshot(ctx, deckapi.SessionRef{Session: id})
		var d *deckbundle.Document
		if err == nil {
			d, err = formats.FromBundle(snap.Bundle)
		}
		thisRef.post(func() {
			thisRef.syncing = false
			if err != nil {
				thisRef.failed(err)
				return
			}
			thisRef.load(snap, d)
		})
	})
}

// load puts a snapshot's deck in the editor, the slide shown kept.
func (thisRef *Mirror) load(snap deckapi.Snapshot, d *deckbundle.Document) {
	first := thisRef.Editor == nil
	thisRef.Session = snap.Session
	thisRef.rev = snap.Session.Rev
	if first {
		e, err := thisRef.options.NewEditor(d)
		if err != nil {
			thisRef.failed(err)
			return
		}
		thisRef.Editor = e
		thisRef.Registry = edits.For(e)
		e.OnChange(func(c slideedit.Change) {
			if c != slideedit.ChangeContent && !thisRef.doing {
				thisRef.reselected = true
			}
		})
	} else {
		e := thisRef.Editor
		thisRef.doing = true
		e.Doc, e.Text.Target = d, d
		e.Styles = deck.NewStyles(d.Styles)
		o := edits.Options(d) // the pictures and the charts of the new bundle
		e.Options.Media, e.Options.Embed = o.Media, o.Embed
		e.Select()
		if err := e.Text.Relayout(); err != nil {
			thisRef.failed(err)
		}
		thisRef.doing = false
		thisRef.Registry = edits.For(e)
		thisRef.reselected = true
	}
	if thisRef.options.Loaded != nil {
		thisRef.options.Loaded(first)
	}
}

// State is told the daemon's state: a newer revision of the session than
// the mirror's is another renderer's change.
func (thisRef *Mirror) State(state deckapi.State) {
	for _, s := range state.Sessions {
		if s.ID != thisRef.Session.ID {
			continue
		}
		rev := thisRef.rev
		thisRef.Session = s
		thisRef.rev = rev
		if s.Rev > rev {
			thisRef.Resync()
		}
	}
}

// Do applies an editing command here and sends it to the daemon.
func (thisRef *Mirror) Do(in deckapi.EditInput) {
	if thisRef.Editor == nil {
		return
	}
	in.Session, in.Rev, in.Place = thisRef.Session.ID, thisRef.rev, edits.PlaceOf(thisRef.Editor)
	in.Reselect, thisRef.reselected = thisRef.reselected, false
	thisRef.doing = true
	err := edits.Apply(thisRef.Editor, thisRef.Registry, in)
	thisRef.doing = false
	if err != nil {
		thisRef.failed(err)
		return
	}
	thisRef.send(in)
}

// Made sends a change the renderer's editor made itself (a drag the
// canvas ended: Geometry; a change no command names: Slide), applied to
// the mirror already. The place is the editor's before the change.
func (thisRef *Mirror) Made(in deckapi.EditInput, place deckapi.Place) {
	if thisRef.Editor == nil {
		return
	}
	in.Session, in.Rev, in.Place = thisRef.Session.ID, thisRef.rev, place
	in.Reselect, thisRef.reselected = true, false
	thisRef.send(in)
}

func (thisRef *Mirror) send(in deckapi.EditInput) {
	thisRef.rev++
	expect := edits.Hash(thisRef.Editor.Doc)
	thisRef.Session.Dirty = true
	thisRef.call(func(ctx context.Context) {
		result, err := thisRef.options.API.Edit(ctx, in)
		thisRef.post(func() {
			switch {
			case err != nil && strings.HasPrefix(ErrorText(err), deckapi.Stale):
				thisRef.Resync()
			case err != nil:
				thisRef.failed(err)
				thisRef.Resync()
			default:
				thisRef.Session.CanUndo, thisRef.Session.CanRedo = result.CanUndo, result.CanRedo
				if result.Hash != expect {
					thisRef.Resync()
				}
			}
		})
	})
}

// ErrorText is an error's words (a remote error's message).
func ErrorText(err error) string {
	var remote interface{ Message() string }
	if errors.As(err, &remote) {
		return remote.Message()
	}
	msg := err.Error()
	if i := strings.Index(msg, deckapi.Stale+":"); i >= 0 {
		return msg[i:]
	}
	return msg
}

// Undo takes the daemon's last step back; Redo applies it again.
func (thisRef *Mirror) Undo() { thisRef.history(true) }

// Redo applies the last undone step again.
func (thisRef *Mirror) Redo() { thisRef.history(false) }

func (thisRef *Mirror) history(undo bool) {
	id := thisRef.Session.ID
	thisRef.call(func(ctx context.Context) {
		var err error
		if undo {
			_, err = thisRef.options.API.Undo(ctx, deckapi.SessionRef{Session: id})
		} else {
			_, err = thisRef.options.API.Redo(ctx, deckapi.SessionRef{Session: id})
		}
		thisRef.post(func() {
			if err != nil {
				thisRef.failed(err)
			}
			thisRef.Resync()
		})
	})
}

// Call runs a call of the daemon's after the edits sent before it, and
// then done with its error on the UI goroutine.
func (thisRef *Mirror) Call(call func(ctx context.Context) error, done func(error)) {
	thisRef.call(func(ctx context.Context) {
		err := call(ctx)
		thisRef.post(func() {
			if done != nil {
				done(err)
			} else {
				thisRef.failed(err)
			}
		})
	})
}

// Present steps the session's slide show after the edits sent before it.
func (thisRef *Mirror) Present(action string, slide, n int, done func(deckapi.Show, error)) {
	id := thisRef.Session.ID
	thisRef.call(func(ctx context.Context) {
		show, err := thisRef.options.API.Present(ctx, deckapi.PresentInput{Session: id, Action: action, Slide: slide, N: n})
		thisRef.post(func() {
			if done != nil {
				done(show, err)
			} else {
				thisRef.failed(err)
			}
		})
	})
}
