package mirror

import (
	"context"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/service"
	_ "github.com/codemodify/office-shared/fonts/fontstest"
)

// ui is a renderer's UI goroutine: what is posted runs when pumped.
type ui struct{ posted chan func() }

func (thisRef *ui) post(f func()) { thisRef.posted <- f }

// until pumps until a condition holds.
func (thisRef *ui) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		select {
		case f := <-thisRef.posted:
			f()
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come true", what)
		}
	}
}

func TestTwoMirrors(t *testing.T) {
	ctx := context.Background()
	var mirrors []*Mirror
	u := &ui{posted: make(chan func(), 1024)}
	s := service.New(service.Options{Publish: func(state deckapi.State) {
		for _, m := range mirrors {
			m := m
			go u.post(func() { m.State(state) }) // as a connection delivers it
		}
	}})
	defer s.Shutdown()
	session, err := s.New(ctx, deckapi.NewInput{Template: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	var failures []error
	open := func() *Mirror {
		return Open(session, Options{API: s, Post: u.post, Failed: func(err error) { failures = append(failures, err) }})
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	mirrors = []*Mirror{a, b}
	u.until(t, "both loaded", func() bool { return a.Ready() && b.Ready() })
	a.Editor.Go(1)
	a.Editor.Select(0)
	for _, text := range []string{"N", "e", "w", " "} {
		a.Do(deckapi.EditInput{Command: deckapi.CommandType, Text: text})
	}
	a.Do(deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: "title-only"})
	a.Do(deckapi.EditInput{Command: "insert.textbox"})
	a.Editor.StopEditing()
	// a drag the canvas made: sent as Geometry
	place := edits.PlaceOf(a.Editor)
	i := a.Editor.Selected()[0]
	_ = a.Editor.MoveBy(30, 0)
	a.Made(deckapi.EditInput{Command: deckapi.CommandGeometry, Boxes: []deckapi.Box{edits.Box(a.Editor.Ref(i), a.Editor.Result.Shapes[i].Shape)}}, place)
	same := func(rev int) func() bool {
		return func() bool {
			snap, err := s.Snapshot(ctx, deckapi.SessionRef{Session: session.ID})
			if err != nil {
				return false
			}
			return snap.Session.Rev == rev && edits.Hash(a.Editor.Doc) == edits.Hash(b.Editor.Doc) && a.Rev() == rev && b.Rev() == rev && !a.syncing && !b.syncing
		}
	}
	u.until(t, "b sees a's edits", same(7))
	if len(failures) != 0 || b.Editor.Count() != 5 || a.Editor.Index() != 2 {
		t.Fatalf("failures %v, b's slides %d, a's slide %d", failures, b.Editor.Count(), a.Editor.Index())
	}
	// b undoes: both take the daemon's deck, a keeps its slide
	b.Undo()
	u.until(t, "the undo shown in both", same(8))
	if a.Editor.Index() != 2 {
		t.Fatalf("a's slide after a resync: %d", a.Editor.Index())
	}
	// both edit at once: one is refused as stale and takes a snapshot;
	// they end alike
	a.Editor.Go(0)
	a.Editor.Select(0)
	a.Do(deckapi.EditInput{Command: deckapi.CommandType, Text: "x"})
	b.Editor.Go(0)
	b.Editor.Select(1)
	b.Do(deckapi.EditInput{Command: deckapi.CommandType, Text: "y"})
	u.until(t, "alike again", func() bool {
		snap, _ := s.Snapshot(ctx, deckapi.SessionRef{Session: session.ID})
		return !a.syncing && !b.syncing && a.Rev() == snap.Session.Rev && b.Rev() == snap.Session.Rev &&
			edits.Hash(a.Editor.Doc) == edits.Hash(b.Editor.Doc)
	})
	// a show stepped through the mirror
	var show deckapi.Show
	a.Present(deckapi.ShowStart, 1, 0, func(s deckapi.Show, err error) { show = s })
	u.until(t, "the show started", func() bool { return show.Running })
	if show.Slide != 1 {
		t.Fatalf("show: %+v", show)
	}
}
