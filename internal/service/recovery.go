package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/edits"
	"github.com/codemodify/office-present/internal/formats"
	disk "goframework.io/vfs-source-disk"
	watch "goframework.io/vfs-watch"
)

// bytesBuffer collects what is written.
type bytesBuffer struct{ data []byte }

func (thisRef *bytesBuffer) Write(p []byte) (int, error) {
	thisRef.data = append(thisRef.data, p...)
	return len(p), nil
}

// ---- recovery copies ------------------------------------------------------

// meta is a recovery copy's description, beside it as <key>.json.
type meta struct {
	Title    string `json:"title"`
	Path     string `json:"path,omitempty"`
	Format   string `json:"format"`
	Imported string `json:"imported,omitempty"`
	At       string `json:"at"`
}

// recovered is a recovery copy a crash left.
type recovered struct {
	deckapi.Recovered
	meta meta
	file string // the copy's .xdeck
}

// listRecovered lists the copies in a folder, newest first.
func listRecovered(dir string) []recovered {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []recovered
	for _, entry := range entries {
		key, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		var m meta
		if err != nil || json.Unmarshal(data, &m) != nil {
			continue
		}
		file := filepath.Join(dir, key+".xdeck")
		if _, err := os.Stat(file); err != nil {
			os.Remove(filepath.Join(dir, entry.Name()))
			continue
		}
		out = append(out, recovered{Recovered: deckapi.Recovered{ID: key, Title: m.Title, Path: m.Path, At: m.At}, meta: m, file: file})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

// key is a session's recovery copy's name: its id and when it opened, so
// that a copy from an earlier run never meets a session of this one.
func (thisRef *session) key() string { return thisRef.id + "-" + thisRef.opened }

// scheduleRecovery writes the session's recovery copy a moment after its
// last change.
func (thisRef *Service) scheduleRecovery(s *session) {
	if thisRef.options.Recovery == "" {
		return
	}
	if s.recovery != nil {
		s.recovery.Stop()
	}
	s.recovery = time.AfterFunc(thisRef.options.RecoveryDelay, func() { thisRef.writeRecovery(s, false) })
}

// writeRecovery writes a session's recovery copy, when it has unsaved
// changes; final: the daemon is stopping.
func (thisRef *Service) writeRecovery(s *session, final bool) {
	dir := thisRef.options.Recovery
	if dir == "" {
		return
	}
	thisRef.lock.Lock()
	if thisRef.sessions[s.id] != s || s.hash == s.savedHash || s.protected {
		thisRef.lock.Unlock()
		return
	}
	if final && s.recovery != nil {
		s.recovery.Stop()
	}
	data, err := formats.Bundle(s.doc)
	m := meta{Title: s.title, Path: s.path, Format: s.format, Imported: s.imported, At: time.Now().UTC().Format(time.RFC3339)}
	key, drops := s.key(), s.drops
	thisRef.lock.Unlock()
	// a timer's write runs outside the lock: when the copy was dropped
	// (the session saved or closed) while it wrote, what it wrote goes
	defer func() {
		thisRef.lock.Lock()
		defer thisRef.lock.Unlock()
		if s.drops != drops {
			os.Remove(filepath.Join(dir, key+".xdeck"))
			os.Remove(filepath.Join(dir, key+".json"))
		}
	}()
	if err != nil {
		thisRef.options.Log("the recovery copy of %s: %v", s.title, err)
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		thisRef.options.Log("the recovery folder: %v", err)
		return
	}
	description, _ := json.Marshal(m)
	for _, file := range []struct {
		name string
		data []byte
	}{{key + ".xdeck", data}, {key + ".json", description}} {
		path := filepath.Join(dir, file.name)
		if err := formats.Atomic(path, func(w io.Writer) error { _, err := w.Write(file.data); return err }); err != nil {
			thisRef.options.Log("the recovery copy of %s: %v", m.Title, err)
			return
		}
	}
}

// dropRecovery removes a session's recovery copy (saved, closed); called
// with the lock held.
func (thisRef *Service) dropRecovery(s *session) {
	s.drops++
	if s.recovery != nil {
		s.recovery.Stop()
		s.recovery = nil
	}
	if dir := thisRef.options.Recovery; dir != "" {
		os.Remove(filepath.Join(dir, s.key()+".xdeck"))
		os.Remove(filepath.Join(dir, s.key()+".json"))
	}
}

func (thisRef *Service) Recover(_ context.Context, in deckapi.RecoverInput) (deckapi.State, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	at := -1
	for i, r := range thisRef.recovered {
		if r.ID == in.ID {
			at = i
		}
	}
	if at < 0 {
		return deckapi.State{}, fmt.Errorf("no recovered deck %q", in.ID)
	}
	r := thisRef.recovered[at]
	if !in.Discard {
		data, err := os.ReadFile(r.file)
		if err != nil {
			return deckapi.State{}, err
		}
		d, err := formats.FromBundle(data)
		if err != nil {
			return deckapi.State{}, fmt.Errorf("the recovered copy of %s does not read: %w", r.Title, err)
		}
		format := r.meta.Format
		if f, ok := formats.ByID(format); !ok || !f.Save {
			format = formats.XDeck
		}
		if _, err := thisRef.add(d, r.Title, r.meta.Path, format, r.meta.Imported, nil, true); err != nil {
			return deckapi.State{}, err
		}
	}
	os.Remove(r.file)
	os.Remove(strings.TrimSuffix(r.file, ".xdeck") + ".json")
	thisRef.recovered = append(thisRef.recovered[:at:at], thisRef.recovered[at+1:]...)
	thisRef.publishLocked()
	return thisRef.stateLocked(), nil
}

// ---- the files on disk ----------------------------------------------------

// fileStamp is a file as last read or written here: a change from it was
// made by another program.
type fileStamp struct {
	size    int64
	mod     time.Time
	present bool
}

func stamp(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{size: info.Size(), mod: info.ModTime(), present: true}
}

// watch watches a session's file (the framework's vfs-watch): another
// program's change is read again, or said (diskChanged).
func (thisRef *Service) watch(s *session) {
	if s.unwatch != nil {
		s.unwatch()
		s.unwatch = nil
	}
	if !thisRef.options.Watch || s.path == "" {
		return
	}
	folder, err := disk.Open(filepath.Dir(s.path))
	if err != nil {
		thisRef.options.Log("watching %s: %v", s.title, err)
		return
	}
	watcher, err := watch.Start(thisRef.ctx, folder, filepath.Base(s.path), watch.Stable(300*time.Millisecond))
	if err != nil {
		thisRef.options.Log("watching %s: %v", s.title, err)
		return
	}
	id, path := s.id, s.path
	go func() {
		for range watcher.Changes() {
			thisRef.diskChanged(id, path)
		}
	}()
	s.unwatch = func() { watcher.Close() }
}

// diskChanged reads a session's file again after another program changed
// it, when the session has no unsaved changes; otherwise it says so.
func (thisRef *Service) diskChanged(id, path string) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	s := thisRef.sessions[id]
	if s == nil || s.path != path {
		return
	}
	now := stamp(path)
	if now == s.disk {
		return // this daemon's own save
	}
	switch {
	case !now.present:
		s.notice = "The file was moved or removed on disk; Save writes it again."
	case s.hash != s.savedHash:
		s.notice = "Another program changed the file on disk; Save writes over its changes."
	default:
		data, err := readFile(path)
		var opened *formats.Opened
		if err == nil {
			opened, err = formats.Read(path, data, nil)
		}
		if err != nil {
			s.notice = "Another program changed the file on disk, and it does not read now: " + err.Error()
			break
		}
		e, err := edits.Editor(opened.Deck)
		if err != nil {
			s.notice = err.Error()
			break
		}
		s.doc, s.editor, s.registry = opened.Deck, e, edits.For(e)
		thisRef.showChangedLocked(s)
		s.rev++
		s.hash = edits.Hash(s.doc)
		s.savedHash = s.hash
		s.compat = opened.Compat
		s.notice = "Updated from disk."
	}
	s.disk = now
	thisRef.publishLocked()
}
