// Package deckapi is the contract between office-presentd, which owns the
// open decks (each a session: the deck, its undo history, the file it came
// from and its format, its recovery copy, its slide show), and its
// renderers (the terminal, desktop and web UIs), which show them and pass
// on what the person does.
//
// Editing is shared (office-ux.md principle 3): the Go renderers keep a
// mirror of a session's deck (Snapshot) and lay its slides out themselves;
// each edit is applied to the mirror at once and sent to the daemon as the
// same command at the same place (the slide shown, the shapes selected,
// the text selection: Edit), which the daemon applies to its own copy, so
// both stay alike; a mirror that falls behind (another UI edited, an
// undo) takes a new Snapshot. The web UI keeps no mirror: it draws the
// daemon's View and Pictures and sends the same commands. The undo
// history is the daemon's, so switching UIs loses nothing.
//
// A slide show is the daemon's too (Present, State.Shows): every UI
// follows it, so a second window or terminal shows the presenter's notes
// and a phone's browser drives the show.
//
// The stubs are generated, the Go one beside this file and the web UI's
// TypeScript one into wui/web/src:
//
//	go generate ./deckapi
package deckapi

import (
	"context"
	"errors"

	"goframework.io/app-spec/protocol"
)

//go:generate go run goframework.io/app-plugin/stub Presentations
//go:generate go run goframework.io/app-plugin/stub -typescript ../wui/web/src/deckapi.ts -client app-client-typescript -constants -states Presentations=PresentationsStates Presentations

// Version is the API's version.
const Version = "0.1.0"

// SocketName is the daemon's Unix socket's name in the user's runtime
// folder (goframework.io/vfs-source-disk's UserPlaces for
// "office-present").
const SocketName = "office-presentd.sock"

// TokenFile is the token file's name beside the socket: the token the
// user's programs present over the daemon's WebSocket (app-spec's
// transport.TokenFile).
const TokenFile = "office-presentd.token"

// Presentations is offered by the daemon to its renderers.
type Presentations interface {
	// State is the daemon as it is now: the open sessions, the slide
	// shows running, the recovered decks, the settings.
	State(ctx context.Context) (State, error)
	// New opens a new deck: blank, or from a theme (Template.ID).
	New(ctx context.Context, in NewInput) (Session, error)
	// Open opens a file by its path, or bytes uploaded with their name. A
	// file already open is not opened twice: its session comes back.
	Open(ctx context.Context, in OpenInput) (Session, error)
	// Snapshot is a session's deck as an .xdeck bundle, for a mirror.
	Snapshot(ctx context.Context, in SessionRef) (Snapshot, error)
	// View is a slide's shapes and text, for the web UI.
	View(ctx context.Context, in ViewInput) (View, error)
	// Picture is a slide drawn as PNG or SVG (the web UI's slides and
	// thumbnails, a show's screen).
	Picture(ctx context.Context, in PictureInput) (Picture, error)
	// Edit applies an editing command at a place (Command's names).
	Edit(ctx context.Context, in EditInput) (EditResult, error)
	// CopyShapes copies the shapes selected at a place (or the slides
	// named): the app's own
	// form (CommandPasteShapes pastes it, here or in another deck, with
	// its pictures) and pictures of them for other programs. Nothing
	// changes.
	CopyShapes(ctx context.Context, in CopyInput) (ShapesClip, error)
	// Undo takes the session's last step back; Redo applies it again.
	Undo(ctx context.Context, in SessionRef) (EditResult, error)
	Redo(ctx context.Context, in SessionRef) (EditResult, error)
	// Save writes the session to its file in its own format (Q1). A new
	// deck (SaveResult.NeedsSaveAs) is not saved: the renderer asks for a
	// name.
	Save(ctx context.Context, in SessionRef) (SaveResult, error)
	// SaveAs writes the session to another file and format, which it then
	// is. A format that cannot hold all of the deck is written only with
	// Confirm; without it the result lists what would be lost.
	SaveAs(ctx context.Context, in SaveAsInput) (SaveResult, error)
	// Export writes a copy (PDF: slides, handouts or notes pages; PNG or
	// SVG: a slide, or every slide into a folder; or any format) without
	// changing the session's file: to Path, else back as Data (the web
	// UI's download).
	Export(ctx context.Context, in ExportInput) (ExportResult, error)
	// Close closes a session; one with unsaved changes only with Discard.
	Close(ctx context.Context, in CloseInput) (State, error)
	// Recover opens a recovered deck as a new session (its file and
	// format as they were), or discards it.
	Recover(ctx context.Context, in RecoverInput) (State, error)
	// Templates are the themes File > New and Design > Themes offer.
	Templates(ctx context.Context) ([]Template, error)
	// Files lists a folder for the web UI's Open (the home folder when
	// empty): the decks and folders in it.
	Files(ctx context.Context, folder string) (Folder, error)
	// Convert converts a file to another without opening it (as the
	// command line's "office-presentd convert in out").
	Convert(ctx context.Context, in ConvertInput) (ConvertResult, error)
	// Present starts, steps and ends a session's slide show; every
	// renderer sees it in State.Shows.
	Present(ctx context.Context, in PresentInput) (Show, error)
	// SetSettings changes the settings every renderer shares.
	SetSettings(ctx context.Context, in Settings) (State, error)
}

// StateEvent is the daemon's state (app-spec's states, R13): every
// renderer is given the newest State at each connection, then each newer
// one.
const StateEvent = "presentations.state"

// PresentationsStates are the states the daemon keeps.
var PresentationsStates = protocol.States{StateEvent: State{}}

// State is what every renderer shows.
type State struct {
	Sessions  []Session   `json:"sessions"`
	Recovered []Recovered `json:"recovered,omitempty"`
	// Shows are the slide shows running, one a session at most.
	Shows    []Show   `json:"shows,omitempty"`
	Settings Settings `json:"settings"`
	// Formats are the formats the daemon opens and saves, in Save As's
	// order.
	Formats []Format `json:"formats"`
	// SaveFolder is where Save As starts for a deck never saved, on the
	// daemon's machine: the user's Documents folder (in the user's
	// language), else home (the owner, 2026-11-19). The page suggests the
	// new deck's name there; a saved one keeps its own folder.
	SaveFolder string `json:"saveFolder,omitempty"`
	// Clients counts the renderers connected.
	Clients int `json:"clients"`
	// Fonts are the font families slides are laid out with (installed
	// ones), for the font box.
	Fonts []string `json:"fonts,omitempty"`
	// Generics are the families the generic ones are drawn in on the
	// daemon's machine ("sans-serif" to its default sans, "serif",
	// "monospace"): a deck keeps the generic name, the font box shows the
	// face beside it (R180b).
	Generics map[string]string `json:"generics,omitempty"`
}

// Session is an open deck.
type Session struct {
	ID string `json:"id"`
	// Title is the file's name, or "Presentation 1" for a new one.
	Title string `json:"title"`
	// Path is the file it is saved to; "" for a new deck.
	Path string `json:"path,omitempty"`
	// Format is what Save writes (Format.ID): the file's own, "xdeck" for
	// a new deck.
	Format string `json:"format"`
	// Imported names the read-only format it was opened from: Save then
	// asks for a name.
	Imported string `json:"imported,omitempty"`
	// Rev counts the changes made to it since it opened.
	Rev     int  `json:"rev"`
	Dirty   bool `json:"dirty"`
	CanUndo bool `json:"canUndo"`
	CanRedo bool `json:"canRedo"`
	// Slides counts its slides.
	Slides int `json:"slides"`
	// Compat says once what the file holds that cannot be written back
	// exactly, for the compatibility bar.
	Compat []string `json:"compat,omitempty"`
	// Notice is a remark for the person ("Updated from disk"), until the
	// next change.
	Notice string `json:"notice,omitempty"`
}

// Recovered is a deck whose recovery copy outlived its daemon.
type Recovered struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path,omitempty"`
	// At is when the copy was written (RFC 3339).
	At string `json:"at"`
}

// Settings are shared by every renderer and kept across runs.
type Settings struct {
	// Advanced is the layer (Q2: remembered).
	Advanced bool `json:"advanced"`
	// MenuBar shows the classic menu bar in Advanced (Q4).
	MenuBar bool `json:"menuBar"`
	// Presenter shows the presenter view when a show starts (Slide Show >
	// Presenter view).
	Presenter bool `json:"presenter"`
	// Welcomed is set once the first-run banner was dismissed.
	Welcomed bool `json:"welcomed"`
	// ShowScreen is the screen a desktop UI shows the slides on, by the
	// window system's name for it (Slide Show > Set Up Slide Show); ""
	// is automatic: a screen other than the primary when there are two
	// or more, the presenter view then on the primary (5.4, as
	// PowerPoint). A name not plugged in counts as automatic.
	ShowScreen string `json:"showScreen,omitempty"`
}

// Format is a file format the daemon reads or writes.
type Format struct {
	ID   string `json:"id"`   // "pptx"
	Name string `json:"name"` // "PowerPoint presentation"
	// Ext is the file name's extension, with its dot.
	Ext string `json:"ext"`
	// Group is Save As's group: "native", "office", "opendocument", or
	// "export" (written only, by Export).
	Group string `json:"group"`
	// Save tells the daemon writes it; Open tells it reads it.
	Save bool `json:"save"`
	Open bool `json:"open"`
}

// NewInput is a new deck.
type NewInput struct {
	// Template is a theme's ID; "" for a blank deck.
	Template string `json:"template,omitempty"`
}

// OpenInput is a file to open: by Path, or uploaded (Data, Name).
type OpenInput struct {
	Path string `json:"path,omitempty"`
	Name string `json:"name,omitempty"`
	Data []byte `json:"data,omitempty"`
	// Password opens an encrypted file (.ppt, .odp), asked for after
	// ErrNeedsPassword. It is sent once, used for this call and wiped:
	// never logged, kept or written.
	Password []byte `json:"password,omitempty"`
}

// Open's errors, kept across the connection (protocol.DeclareErrors) so
// that a renderer asks for the password: ErrNeedsPassword when the file is
// encrypted and no password came, ErrWrongPassword when the one given
// does not open it (the renderer asks again). The message names the file.
var (
	ErrNeedsPassword = errors.New("is protected by a password")
	ErrWrongPassword = errors.New("the password does not open it")
)

// The errors' codes, for the web UI (RemoteError.is).
const (
	CodeNeedsPassword = "github.com/codemodify/office-present/deckapi.ErrNeedsPassword"
	CodeWrongPassword = "github.com/codemodify/office-present/deckapi.ErrWrongPassword"
)

func init() {
	protocol.DeclareErrors(map[string]error{CodeNeedsPassword: ErrNeedsPassword, CodeWrongPassword: ErrWrongPassword})
}

// SessionRef names a session.
type SessionRef struct {
	Session string `json:"session"`
}

// Snapshot is a session's deck for a mirror.
type Snapshot struct {
	Session Session `json:"session"`
	// Bundle is the deck as an .xdeck (a zip).
	Bundle []byte `json:"bundle"`
}

// Pos is a caret position: a text container by the format's name (13.1:
// "slide:s2/slot:title", "box:b4", "slide:s2/notes") and a place in it.
type Pos struct {
	C  string `json:"c"`
	At int    `json:"at"`
}

// Selection is an anchor and a head (the caret), in one container.
type Selection struct {
	Anchor Pos `json:"anchor"`
	Head   Pos `json:"head"`
}

// Place is where an edit is made: the slide shown, the shapes selected,
// and when the caret is in a shape's text or the notes, the selection.
type Place struct {
	// Slide is the shown slide's index in the deck.
	Slide int `json:"slide"`
	// Shapes are the selected shapes, as indexes into the slide's shapes
	// as laid out (View.Shapes' Index).
	Shapes []int `json:"shapes,omitempty"`
	// Text tells the caret is in the text of Shapes[0]; Notes in the
	// slide's notes.
	Text      bool      `json:"text,omitempty"`
	Notes     bool      `json:"notes,omitempty"`
	Selection Selection `json:"selection"`
}

// The editing commands of Edit, beside the ribbon's command IDs (the
// slide editor's: "home.newslide", "home.duplicate", "home.deleteslide",
// "slideshow.hide", "insert.textbox", "arrange.front", ...; the text's:
// "home.bold", "home.bullets", "home.align.center", "home.color.red",
// "home.color.auto", ...).
const (
	CommandType          = "type"      // Text typed at the selection (a selected shape: into its text)
	CommandPaste         = "paste"     // Text pasted: its lines as paragraphs
	CommandBackspace     = "backspace" // the selection, else the position before
	CommandDelete        = "delete"    // the selection, else the position after
	CommandCut           = "cut"       // the selection deleted
	CommandEnter         = "enter"     // a new paragraph (or list item)
	CommandLineBreak     = "linebreak" // a hard line break
	CommandTab           = "tab"       // a tab character
	CommandLink          = "link"      // the selection a link to Text
	CommandNudge         = "nudge"     // the selected boxes moved by X, Y points
	CommandShapes        = "deleteshapes"
	CommandMoveSlide     = "moveslide"     // the shown slide moved By places
	CommandNewSlide      = "newslide"      // a slide of layout Text after the shown one
	CommandLayout        = "layout"        // the shown slide's layout set to Text
	CommandTheme         = "theme"         // the deck's theme set to a template's (Text: its ID)
	CommandSize          = "slidesize"     // the slide size: Text "16:9" or "4:3"
	CommandPicture       = "picture"       // Data (PNG, JPEG, GIF) placed as a box, Text its alt text, Name its file name
	CommandShape         = "shape"         // a shape of preset Text (rect, ellipse, ...) added in the middle
	CommandTransition    = "transition"    // the shown slide's transition: Text (fade, push, ..., none)
	CommandTransitionAll = "transitionall" // every slide's transition: Text
	CommandAnimate       = "animate"       // the selected box's entrance on a click: Text (appear, fade, fly-in, zoom, wipe; none: removed)
	CommandSection       = "section"       // a section named Text starts at the shown slide ("": none)
	CommandGeometry      = "geometry"      // Boxes' x, y, w, h and rotate set (a drag ended)
	CommandSlide         = "slide"         // the shown slide's Djot text set to Text (a change no other command names)
	CommandTable         = "table"         // a table of Text "<rows>x<columns>" as a box in the middle, the caret in its first cell
	CommandNextCell      = "nextcell"      // the caret to the next cell (By -1: the previous); past the last, a new row
	CommandTableCells    = "tablecells"    // the selected box's table's cells set to Text, JSON rows of cells' text (a cell's marks kept where its text is unchanged)
	CommandChart         = "chart"         // a chart of type Text (column, bar, line, area, pie, doughnut, scatter) with sample data in the middle of the slide, selected; it keeps its data inline (office-format-spec.md 9.8)
	CommandChartData     = "chartdata"     // the selected chart's type, title and data set to Text, JSON ChartData (one undo step)
	CommandPasteSlides   = "pasteslides"   // Data: slides copied (CopyShapes' Native with Slides) added after the shown slide, the first shown
	CommandPasteShapes   = "pasteshapes"   // Data: shapes copied (CopyShapes' Native) added on the shown slide, selected
	CommandFont          = "font"          // the text's font family: Text (at the caret, or all of the selected shape's text)
	CommandFontSize      = "fontsize"      // the text's size: Text, points (1 to 1638)
	CommandFill          = "fill"          // the selected boxes' fill: Text, a colour ("#c00000", "var(--accent2)") or "none"
	CommandOutline       = "outline"       // the selected boxes' outline colour: Text, a colour or "none" (its width kept)
	CommandOutlineWidth  = "outlinewidth"  // the selected boxes' outline width: Text, a length ("2.25pt")
)

// EditInput is one editing command.
type EditInput struct {
	Session string `json:"session"`
	// Rev is the session's Rev the command was made against: the daemon
	// refuses it once another change came first (Stale's words).
	Rev   int   `json:"rev"`
	Place Place `json:"place"`
	// Reselect tells the renderer put the place anew since its last
	// command (a click, a key that moves, even back to the same place):
	// the daemon's editor then forgets what it remembered of the old one,
	// as the renderer's did (marks toggled at a caret for the next
	// characters, the typing step that undo groups).
	Reselect bool    `json:"reselect,omitempty"`
	Command  string  `json:"command"`
	Text     string  `json:"text,omitempty"`
	Name     string  `json:"name,omitempty"`
	Data     []byte  `json:"data,omitempty"`
	X        float64 `json:"x,omitempty"`
	Y        float64 `json:"y,omitempty"`
	By       int     `json:"by,omitempty"`
	Boxes    []Box   `json:"boxes,omitempty"`
}

// ChartData is a chart's kind (column, bar, line, area, pie, doughnut,
// scatter, combo), title and data: the first row the series' names (its
// first cell the categories' label, usually empty), each row after a
// category's name then its values (numbers, or empty for none).
type ChartData struct {
	Type  string     `json:"type"`
	Title string     `json:"title,omitempty"`
	Rows  [][]string `json:"rows"`
}

// CopyInput is a place whose selected shapes are copied.
type CopyInput struct {
	Session string `json:"session"`
	Place   Place  `json:"place"`
	// Slides, when given, copies these slides (by index) in place of the
	// shapes: the sorter's copy (CommandPasteSlides pastes it).
	Slides []int `json:"slides,omitempty"`
}

// ShapesClip is shapes copied: Native for CommandPasteShapes (empty when
// no shape was selected), and PNG and SVG pictures of them, cut to them
// on a transparent ground.
type ShapesClip struct {
	Native []byte `json:"native,omitempty"`
	PNG    []byte `json:"png,omitempty"`
	SVG    []byte `json:"svg,omitempty"`
}

// Box is a shape's geometry as written (CommandGeometry): its reference
// (an id, or slide/path) and its attributes' values ("120.5pt", "15"); an
// empty value removes the attribute.
type Box struct {
	Ref    string `json:"ref"`
	X      string `json:"x,omitempty"`
	Y      string `json:"y,omitempty"`
	W      string `json:"w,omitempty"`
	H      string `json:"h,omitempty"`
	Rotate string `json:"rotate,omitempty"`
}

// EditResult is the session after a change, and where the daemon's
// editor is now (a new slide shown, the caret moved).
type EditResult struct {
	Rev   int   `json:"rev"`
	Place Place `json:"place"`
	// Hash is the deck's canonical text's hash (FNV-64a, hex), which a
	// mirror compares with its own to know it stayed alike.
	Hash    string `json:"hash"`
	CanUndo bool   `json:"canUndo"`
	CanRedo bool   `json:"canRedo"`
}

// Stale is the word that starts the error of an edit made against an
// older Rev: the renderer takes a new Snapshot.
const Stale = "stale"

// SaveAsInput is Save As.
type SaveAsInput struct {
	Session string `json:"session"`
	Path    string `json:"path"`
	// Format is a Format.ID; "" takes it from Path's extension.
	Format  string `json:"format,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

// SaveResult is what a save did.
type SaveResult struct {
	Saved bool `json:"saved"`
	// NeedsSaveAs: the session has no file, or one in a format only read.
	NeedsSaveAs bool   `json:"needsSaveAs,omitempty"`
	Path        string `json:"path,omitempty"`
	Format      string `json:"format,omitempty"`
	// Lost lists what the format cannot hold of this deck (SaveAs without
	// Confirm: nothing was written).
	Lost []string `json:"lost,omitempty"`
}

// ExportInput is a copy written.
type ExportInput struct {
	Session string `json:"session"`
	// Format is "pdf", "png", "svg" or a Format.ID.
	Format string `json:"format"`
	// Path is where (a folder for All); "" returns the bytes
	// (ExportResult.Data).
	Path string `json:"path,omitempty"`
	// Handouts is the slides a page of a PDF (1, 2, 3, 4, 6, 9); 0 a page
	// a slide.
	Handouts int `json:"handouts,omitempty"`
	// Notes writes a PDF's notes pages (or notes beside handouts).
	Notes bool `json:"notes,omitempty"`
	// Slide is the slide a PNG or SVG shows (its index); All writes every
	// slide shown in the show into the folder Path, named after the deck
	// and the slide's number.
	Slide int  `json:"slide,omitempty"`
	All   bool `json:"all,omitempty"`
	// Width is a PNG's or SVG's width in pixels (0: 1920).
	Width int `json:"width,omitempty"`
}

// ExportResult is the copy written.
type ExportResult struct {
	Path string `json:"path,omitempty"`
	Name string `json:"name"`
	Data []byte `json:"data,omitempty"`
	// Pages counts a PDF's pages; Files are the pictures All wrote.
	Pages int      `json:"pages,omitempty"`
	Files []string `json:"files,omitempty"`
	// Notes say what the output could not hold: a PDF's faces whose
	// licence forbids embedding them, their text drawn with the next font
	// (goframework R180).
	Notes []string `json:"notes,omitempty"`
}

// CloseInput closes a session.
type CloseInput struct {
	Session string `json:"session"`
	Discard bool   `json:"discard,omitempty"`
}

// Unsaved is the word that starts the error of closing a session with
// unsaved changes without Discard.
const Unsaved = "unsaved"

// RecoverInput opens or discards a recovered deck.
type RecoverInput struct {
	ID      string `json:"id"`
	Discard bool   `json:"discard,omitempty"`
}

// Template is a theme File > New and Design > Themes offer.
type Template struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Colors are its background, text and two accents (#rrggbb), for a
	// gallery's swatch.
	Colors []string `json:"colors"`
}

// Folder is a folder's decks.
type Folder struct {
	Path    string `json:"path"`
	Parent  string `json:"parent,omitempty"`
	Entries []File `json:"entries"`
}

// File is a deck or a folder in a Folder.
type File struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Folder bool   `json:"folder,omitempty"`
	Size   int64  `json:"size,omitempty"`
	// Modified is RFC 3339.
	Modified string `json:"modified,omitempty"`
}

// ConvertInput converts a file.
type ConvertInput struct {
	In  string `json:"in"`
	Out string `json:"out"`
	// Format is the output's (a Format.ID, "pdf", "png" or "svg"); ""
	// takes Out's extension. PNG and SVG write a picture a slide into the
	// folder Out.
	Format string `json:"format,omitempty"`
	// Handouts and Notes are a PDF's (ExportInput's).
	Handouts int  `json:"handouts,omitempty"`
	Notes    bool `json:"notes,omitempty"`
}

// ConvertResult is what a conversion wrote.
type ConvertResult struct {
	Out   string   `json:"out"`
	Files []string `json:"files,omitempty"`
	// Notes say what the output could not hold.
	Notes []string `json:"notes,omitempty"`
}

// ViewInput asks for a slide's view.
type ViewInput struct {
	Session string `json:"session"`
	Slide   int    `json:"slide"`
}

// View is a deck's slides and one slide's shapes and text, for the web
// UI.
type View struct {
	Session string `json:"session"`
	Rev     int    `json:"rev"`
	// Slide is the slide shown (its index); Width and Height the slides'
	// size in points.
	Slide  int         `json:"slide"`
	Width  float64     `json:"width"`
	Height float64     `json:"height"`
	Slides []SlideInfo `json:"slides"`
	Shapes []Shape     `json:"shapes"`
	// Notes is the slide's notes' container and text.
	Notes Text `json:"notes"`
	// Layouts are the deck's layouts' names, for New slide and Layout.
	Layouts []string `json:"layouts"`
	// Theme is the template whose theme the deck has ("" when none).
	Theme string `json:"theme,omitempty"`
	// SlideSize is "16:9", "4:3" or "" (another).
	SlideSize string `json:"slideSize,omitempty"`
}

// SlideInfo is a slide in the thumbnails.
type SlideInfo struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Layout     string `json:"layout"`
	Hidden     bool   `json:"hidden,omitempty"`
	Section    string `json:"section,omitempty"`
	Transition string `json:"transition,omitempty"`
}

// Shape is a shape as laid out on the slide, in z-order.
type Shape struct {
	Index int `json:"index"`
	// Name is its name for a screen reader ("title placeholder: Q3").
	Name string `json:"name"`
	// Kind is "slot", "box" or "group"; Ref its reference for Geometry.
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
	// X, Y, W, H are its box in points, before its rotation (degrees).
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Rotate float64 `json:"rotate,omitempty"`
	// Animation is its entrance's effect ("" when none).
	Animation string `json:"animation,omitempty"`
	// Text is its text ("" container: none, a picture's box).
	Text Text `json:"text"`
	// Table is its first table's cells as text, row by row (none: no
	// table), which CommandTableCells sets.
	Table [][]string `json:"table,omitempty"`
	// Chart is the chart it is (Kind "chart"), which CommandChartData
	// sets.
	Chart *ChartData `json:"chart,omitempty"`
	// Fill and Outline are a box's own fill and outline as its style
	// says them ("#c00000", "var(--accent2)", "none"; "1pt solid #000";
	// "" when it sets none: its default).
	Fill    string `json:"fill,omitempty"`
	Outline string `json:"outline,omitempty"`
}

// Text is a text container's blocks.
type Text struct {
	C      string  `json:"c,omitempty"`
	Blocks []Block `json:"blocks,omitempty"`
}

// Block is a paragraph, heading or list item.
type Block struct {
	// C is its container's name, At its block marker's position: its text
	// starts at At+1, one position per character, break or object.
	C  string `json:"c"`
	At int    `json:"at"`
	// End is the position after its last.
	End  int    `json:"end"`
	Type string `json:"type"`
	// Align is its text-align ("" for the style's).
	Align string `json:"align,omitempty"`
	// List is "bullet" or "number" for a list item, Depth its nesting,
	// Number an ordered item's number.
	List   string `json:"list,omitempty"`
	Depth  int    `json:"depth,omitempty"`
	Number int    `json:"number,omitempty"`
	Runs   []Run  `json:"runs,omitempty"`
	// Font, Size and Color are what its text is drawn in where no run
	// sets its own: the family's first name, points ("24"), the colour.
	Font  string `json:"font,omitempty"`
	Size  string `json:"size,omitempty"`
	Color string `json:"color,omitempty"`
}

// Run is text of one formatting. Each character of Text is one position;
// an object or a break is one character too (U+FFFC, U+2028).
type Run struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Strike    bool   `json:"strike,omitempty"`
	Sub       bool   `json:"sub,omitempty"`
	Sup       bool   `json:"sup,omitempty"`
	Code      bool   `json:"code,omitempty"`
	Link      string `json:"link,omitempty"`
	// Object names an object shown in its place ("picture: chart.png").
	Object string `json:"object,omitempty"`
	// Font, Size and Color are set on the run itself ("" when not: its
	// block's).
	Font  string `json:"font,omitempty"`
	Size  string `json:"size,omitempty"`
	Color string `json:"color,omitempty"`
}

// PictureInput asks for a slide drawn.
type PictureInput struct {
	Session string `json:"session"`
	Slide   int    `json:"slide"`
	// Format is "png" (the default) or "svg".
	Format string `json:"format,omitempty"`
	// Width is the picture's width in pixels (0: 1280; at most 3840).
	Width int `json:"width,omitempty"`
	// Building draws the slide after Done build steps (a show's click);
	// without it, as after all of them.
	Building bool `json:"building,omitempty"`
	Done     int  `json:"done,omitempty"`
}

// Picture is a slide drawn.
type Picture struct {
	Data   []byte `json:"data"`
	Type   string `json:"type"` // image/png, image/svg+xml
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Rev is the session's revision it was drawn at.
	Rev int `json:"rev"`
}

// The actions of Present.
const (
	ShowStart  = "start"  // from Slide (an index; -1: the first slide shown)
	ShowNext   = "next"   // the next click, else the next slide
	ShowPrev   = "prev"   // the last click back, else the previous slide
	ShowGoTo   = "goto"   // the N-th slide shown (from 1)
	ShowBlack  = "black"  // the screen black, or back (B)
	ShowWhite  = "white"  // the screen white, or back (W)
	ShowPause  = "pause"  // the timer stopped
	ShowResume = "resume" // the timer run again
	ShowReset  = "reset"  // the timer from zero
	ShowEnd    = "end"    // the show ended (Escape)
)

// PresentInput steps a session's show.
type PresentInput struct {
	Session string `json:"session"`
	Action  string `json:"action"`
	Slide   int    `json:"slide,omitempty"`
	N       int    `json:"n,omitempty"`
}

// Show is a session's slide show as every renderer shows it: the slide
// and its builds, what comes next, the notes, the times.
type Show struct {
	Session string `json:"session"`
	// Running is false once the show ended (Present's answer to "end").
	Running bool `json:"running"`
	// Slide is the slide shown: its index in the deck and its id; Number
	// and Total its place among the slides shown.
	Slide  int    `json:"slide"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Number int    `json:"number"`
	Total  int    `json:"total"`
	// Done is the build steps done (PictureInput.Done); Clicks and
	// ClicksLeft the clicks done and left on the slide.
	Done       int `json:"done"`
	Clicks     int `json:"clicks"`
	ClicksLeft int `json:"clicksLeft"`
	// Next is what the next click shows: a slide's index (the same slide
	// one build on: NextDone) and title; -1 at the end.
	Next      int    `json:"next"`
	NextDone  int    `json:"nextDone"`
	NextTitle string `json:"nextTitle,omitempty"`
	// Notes are the slide's speaker notes as text, paragraphs on lines.
	Notes   string `json:"notes,omitempty"`
	Section string `json:"section,omitempty"`
	// ElapsedMS is the show's time when this was told (pauses left out),
	// OnSlideMS the slide's; a renderer counts on from them while not
	// Paused.
	ElapsedMS int64 `json:"elapsedMs"`
	OnSlideMS int64 `json:"onSlideMs"`
	Paused    bool  `json:"paused,omitempty"`
	// Screen is "", "black" or "white".
	Screen string `json:"screen,omitempty"`
	// Ended: past the last slide (the "end of slide show" screen).
	Ended bool `json:"ended,omitempty"`
	// Rev is the deck's revision the show stands on.
	Rev int `json:"rev"`
}

// SetSettings's input is Settings itself.
