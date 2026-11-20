package service

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-shared/fonts"
	"goframework.io/graphics-fonts/goframeworkui"
)

// restrictedFonts is a folder holding GoFramework UI Regular whose
// licence forbids embedding it (OS/2 fsType 0x0002), the PDF Resolver's
// for the test.
func restrictedFonts(t *testing.T) {
	t.Helper()
	data := append([]byte(nil), goframeworkui.RegularTTF()...)
	set := false
	for i := 0; i < int(binary.BigEndian.Uint16(data[4:])); i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) == "OS/2" {
			binary.BigEndian.PutUint16(data[int(binary.BigEndian.Uint32(rec[8:]))+8:], 0x0002)
			set = true
		}
	}
	if !set {
		t.Fatal("no OS/2 table")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "restricted.ttf"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	old := pdfFonts
	pdfFonts = fonts.Options{Dirs: []string{dir}}
	t.Cleanup(func() { pdfFonts = old })
}

// TestExportNotesTheFacesLeftOut: a PDF export says which faces their
// licence kept out of it, their text drawn with the next font (goframework
// R180); one that left none out says nothing, nor does a picture.
func TestExportNotesTheFacesLeftOut(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, "")
	session, err := s.New(ctx, deckapi.NewInput{})
	if err != nil {
		t.Fatal(err)
	}
	m := newMirror(t, s, session.ID)
	m.edit(t, s, session.ID, deckapi.EditInput{Command: "insert.textbox"})
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandType, Text: "Hello"})
	m.e.StopEditing()
	m.edit(t, s, session.ID, deckapi.EditInput{Command: deckapi.CommandFont, Text: "GoFramework UI"})
	export := func(format string) deckapi.ExportResult {
		t.Helper()
		result, err := s.Export(ctx, deckapi.ExportInput{Session: session.ID, Format: format, Path: filepath.Join(t.TempDir(), "out."+format)})
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		return result
	}
	if notes := export(formats.PDF).Notes; len(notes) != 0 {
		t.Fatalf("notes with nothing left out: %q", notes)
	}
	restrictedFonts(t)
	notes := export(formats.PDF).Notes
	if len(notes) != 1 || !strings.HasPrefix(notes[0], "GoFramework UI 400: its licence forbids embedding it in a PDF") {
		t.Fatalf("notes %q", notes)
	}
	if notes := export(formats.PNG).Notes; len(notes) != 0 {
		t.Fatalf("a picture's notes: %q", notes)
	}
}
