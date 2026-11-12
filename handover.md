# office-present: handover

## What it is
The suite's presentations app, the PowerPoint alternative (release-plan.md,
"office apps"; UX in ../office-ux.md section 5, the format in
../office-format-spec.md section 9). Created 2026-11-12 (overnight, the
owner's go), version 0.0.1 in every program. Four programs, as every
suite app:

| program | folder | what |
|---|---|---|
| office-presentd | `daemon` | owns the open decks (sessions), their undo history, recovery copies, files watched and slide shows; conversions, PDF (slides, handouts, notes pages), PNG and SVG, themes; `office-presentd convert` |
| office-present-gui | `gui` | desktop-ui: a window a deck, office-shared's ribbon shell over its slide canvas; the show in a window of its own, full screen, with the presenter view as a switch |
| office-present-tui | `tui` | terminal-ui: the same ribbon in cells over slideedit's outline and frames; presenting through present/term; `--presenter` for a second terminal |
| office-present-wui | `wui` | the page (TypeScript) on the loopback interface, behind a launch link; the show full screen, the presenter's page as a remote |

Built on office-shared (formats, model, operations, layout, PDF, the UI
packages ui/commands, ui/ribbon, ui/slideedit, ui/look; present and
present/term) and goframework only. Ports: the daemon's WebSocket
127.0.0.1:50210, the WUI 50211.

## The owner's rules for it
The suite's (../CLAUDE.md) and office-ux.md's answers at its top: launch
into a blank deck (Q6), AutoSave off and recovery copies always (Q7),
Ctrl+S keeps a foreign format (Q1), the layer remembered per app (Q2:
the daemon's settings, so every UI shares it), Ctrl+Alt+A / Alt+A (Q3), a
classic menu bar in Advanced (Q4), a small original template set (Q8:
six deck themes), presenting from the TUI with kitty or sixel pictures,
text otherwise, notes in a second terminal (Q13), the user's look else
Fluent (Q15), a converter in the daemon (Q16), Morph later and not shown
(Q18). Nothing office goes into the framework; nothing half-built shows
(a command without its hook is not offered).

## Layout
| folder | what |
|---|---|
| `deckapi` | the API (app-spec): `Presentations`, its types, the stub with its method table and drift test (`go generate ./deckapi`, which writes `wui/web/src/deckapi.ts` too, with `-constants`) |
| `internal/formats` | every format read into an .xdeck and written back (xdeck, pptx, odp; .ppt and .key read only, opened as imported; an encrypted .ppt or .odp with its password, deckapi's ErrNeedsPassword / ErrWrongPassword otherwise); PDF (deckpdf: slides, handouts, notes pages), PNG and SVG of a slide or of every slide; the compatibility words; `Lost` (what a format can't hold, from the converter's own report of a trial export); `Tidy` (empty notes left out of what is written and compared: a workaround, see below); atomic writes |
| `internal/edits` | the editing commands applied through slideedit and its text core (docedit), the same code in the daemon and the Go renderers; `Put` and `PlaceOf` (the place: slide, shapes, text selection); `Hash`; `View` (the page's shapes and text blocks) |
| `internal/service` | the sessions behind the API: edits at a revision, undo/redo, save, save as, export, close, recovery copies, files watched (vfs-watch), convert, the slide shows (present.Show, a timer for timed slides) |
| `internal/mirror` | a Go renderer's copy of a session: commands applied at once and sent in order (`Do`), changes the renderer's editor made itself sent after them (`Made`: a drag's geometry, a slide's text); a snapshot when the daemon's hash differs, after undo/redo, on another UI's change, the slide shown kept |
| `internal/appui` | the command set and the ribbon both Go UIs draw (Hooks give each UI's own actions) |
| `internal/link` | the Go renderers' connection (ensure starts the daemon, R115) |
| `internal/templates` | the six themes (plain, harbour, paper, slate, meadow, ember): sources in `src/<id>` (deck.dj, styles.css with six layouts), the shipped `.xdeck` in `xdeck/` (`OFFICE_PRESENT_UPDATE=1 go test ./internal/templates` writes them again); Design > Themes applies a theme's rules to a deck |
| `daemon`, `gui`, `tui`, `wui` | the programs; `wui/web` the page's sources (`build.sh`: tsc, esbuild into `wui/internal/frontend`) |
| `e2e` | the daemon as a program (apptest) |

### How editing is shared (the design)
office-documents' design, for slides. office-shared's slideedit applies
its operations inside docedit's History with no hook to hear them, so the
commands travel, not the operations: a renderer applies a command (type,
Enter, Backspace, a mark, a list, New slide, Duplicate, a layout, a
theme, a transition, a build, a nudge, a text box, a shape, a picture,
...) to its mirror at its place (the slide shown, the shapes selected,
the text selection, `deckapi.Place`) and sends the same command, the
place and the revision it was made against; the daemon's slideedit
editor is put at the same place (`edits.Put`, left alone when it is
there already and the renderer did not move, so the typing step and the
marks toggled at a caret survive) and applies it alike. What the
canvas changes itself (a drag: move, resize, turn; the TUI's
Ctrl+arrows) is sent after it as the boxes' new attributes (`geometry`),
or, should anything else change, as the slide's whole text (`slide`,
one undo step). Every reply carries the hash of the canonical deck.dj
and styles.css: a mirror whose hash differs, an edit refused as stale,
an undo or redo, and a newer revision in the state, each make the
mirror take a snapshot (the slide shown kept). The page keeps no mirror:
it draws the daemon's `View` (shapes with their boxes and text blocks)
and `Picture`s, and sends the same commands, queued.

### Presenting
The show is the daemon's (`Present`, `State.Shows`: the slide, its
builds, the next, the notes as text, the times as of the state, black or
white, ended), so every UI follows it: the GUI's show window and its
presenter view, the TUI's full-screen show and `--presenter` terminal,
the WUI's full-screen show, presenter page and audience window. A timed
slide (`advance`) moves on by the daemon's timer. desktop-ui lists no
screens yet (R146): the GUI's presenter view is a switch in the show's
window (V, Alt+F5), not a second screen.

## How to build, test and run (checked 2026-11-12)
```
C=/home/user/go/src/goframework.io/tools/capped.sh
E="env -i HOME=$HOME PATH=$PATH GOPROXY=off GOMEMLIMIT=2GiB GOFLAGS=-p=4 DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent"
for os in linux windows darwin freebsd openbsd netbsd; do $C env -i HOME=$HOME PATH=$PATH GOPROXY=off GOMEMLIMIT=2GiB GOFLAGS=-p=4 GOOS=$os go vet ./...; done
for p in $($C $E go list ./...); do $C $E go test -count=1 -race $p; done      # one package at a time
$C env -i HOME=$HOME PATH=$PATH GOPROXY=off GOMEMLIMIT=1GiB GOFLAGS=-p=4 go test -run '^$' -fuzz '^FuzzReplay$' -fuzztime=120s -parallel=2 ./internal/edits/
$C env -i HOME=$HOME PATH=$PATH GOPROXY=off GOMEMLIMIT=1GiB GOFLAGS=-p=4 go test -run '^$' -fuzz '^FuzzRead$' -fuzztime=90s -fuzzminimizetime=10s -parallel=2 ./internal/formats/
(cd wui/web && ./build.sh)                                                       # the page: tsc, esbuild
$C $E OFFICE_PRESENT_SHOTS=<folder> go test ./gui ./tui ./internal/templates    # screenshots (PNG), screens (text), the themes' slides
```
`go.work`: `python3 ~/go/src/goframework.io/tools/app-workspace.py .`
then `go work use ../office-shared` (kept by `--all`). Run (only when
the owner asks): `office-present-gui`, `office-present-tui`
(`--presenter` in a second terminal), `office-present-wui` then open the
link it prints; each starts office-presentd when it does not answer.
Files: `--open <file>` (cliflags takes no operands: R144). Converting:
`office-presentd convert talk.pptx talk.pdf`, `--handouts 3`, `--notes`,
`--to png --out folder/ a.pptx b.odp`.

The browser round (desk VM, headless Chromium over the DevTools
protocol; the coordinating scratchpad's wuib/ harness, its
`drive/present.sh` and `present.mjs`, `present-round.sh` taking desk's
lock, starting and stopping it): 40 checks pass, no console error, no
CSP violation (2026-11-12, after 8532b4e). The presenter page's controls
sit below the headless window's viewport there, so the round clicks them
by script; the GUI and TUI rounds in the VMs are not done yet.

Sizes, stripped, CGO_ENABLED=0, linux/amd64: office-presentd 27.6 MB
(the bundled fonts, about 12 MB, for PDF and pictures), office-present-gui
32.0 MB, -tui 17.6 MB (Noto only), -wui 8.9 MB. Start time and memory:
not measured yet (in progress).

## Where it stands
- Commits (dev, local, not pushed): 0c10fd5 the daemon (API, formats,
  edits, service, mirror, templates, convert, shows, e2e, fuzz); 6f09eca
  the GUI; 98c3ce1 the TUI; e66aeb3 the WUI; 8532b4e the browser round's
  fixes (line breaks drawn as U+2028, the stage drawn at once, stale
  editors and stale answers ignored, full screen left when the show
  hides); then this handover.
- Green: vet on linux, windows, darwin, freebsd, openbsd, netbsd; -race
  of every package one at a time; e2e (a .pptx opened, edited by two
  renderers, saved as .pptx, .xdeck and PDF, handouts and PNG exported,
  a show started from the web and stepped from both, undo across them,
  recovered after a kill; the convert command; only the user's programs
  come in); FuzzReplay (the daemon's and a mirror's editors alike under
  random commands at random places: 120 s, nothing found) and FuzzRead
  (any bytes under any name: 90 s, nothing found); GUI tests offscreen,
  TUI tests in terminals in memory (text, kitty pictures, the presenter's
  terminal); the browser round in desk (40 checks, after six rounds of
  fixes; one round saw Ctrl+B at a caret in the page not carry into the
  next characters: not seen again, watched).
- Screenshots: GUI PNGs and TUI screens from the tests, the themes'
  slides, the page's PNGs from the VM round (in the session's
  scratchpad, present-shots/ and wuib/shots/office-present/).

## Framework modules used, and could use
Used: app-as-service(-w-plugins), app-spec (protocol, clienthost,
transport), app-plugin (client, ensure, stub, apptest), config-json,
config-source-file, logging-config, networking-http-server (Launch,
Page, Hosts, Origins, SecurityHeaders, Forward), vfs-source-disk,
vfs-statefile, vfs-watch, cliflags, desktop-ui (+ widgets, print,
platform-all, themes-fluent through ui/look), terminal-ui (+ widgets;
pictures by kitty, sixel, iTerm2 or half blocks, ScaledText),
system-open (WUI open), app-client-typescript.
Ledger: **R144** (cliflags operands; `--open` meanwhile), **R146**
(desktop-ui: the screens listed, a window full screen on a chosen one;
the presenter view a switch meanwhile), **R147** (stock icons play,
image, shapes, text-box, slide; words meanwhile).

## The 2026-11-13 round (overnight): .ppt, .key, passwords, the slideedit fixes
- **.ppt and .key open read only** (office-shared's legacy/ppt and
  iwork), as imported: the title says "(imported from .ppt)", the path
  is kept empty so Save asks for a name and the original is never
  written over; the converter reads both (`.ppt .pps .pot .key`). The
  compatibility bar says "This .ppt file opens read only (Save As writes
  another format)", shown for an imported file even with nothing else to
  report (GUI, TUI, page); the "can't be opened yet" errors are gone; the
  GUI's Open filter and the page's upload list them. iwork names its
  features in the plural, so formats' `uncounted` words them without a
  count (as office-documents; reported there).
- **Passwords**: an encrypted .ppt (CryptoAPI RC4) or .odp makes Open
  fail with `deckapi.ErrNeedsPassword` (a wrong one `ErrWrongPassword`),
  naming the file; both declared (protocol.DeclareErrors), so they cross
  the connection, and their codes are exported to the page.
  `OpenInput.Password` is `[]byte`, wiped after the call. The GUI asks
  in a dialog with desktop-ui's SecretField (over the newest window, or
  the window made at start when launched with an encrypted file); the
  TUI with terminal-ui-widgets' SecretInput (R125: its bytes taken, then
  wiped); the page in a `<dialog>` with a masked input (autocomplete off,
  in no form), the password sent once in Open's input over the session's
  WebSocket, never in a URL. A wrong password asks again; Cancel or
  Escape opens nothing (a blank deck when nothing else is open, Q6).
  A deck opened with its password opens with no path (Save asks for a
  name; the compatibility bar's first line: "Its password can't be kept: what is saved
  here opens without one") and writes no recovery copy until it is saved
  under a name (it would hold the deck in the clear). An encrypted .pptx
  (Office's agile or standard AES encryption) is not decrypted by
  office-shared (ooxml/opc refuses it): the app says so plainly,
  password or not. office-shared's readers take the password as a Go
  string, which cannot be wiped (a note for office-shared: a `[]byte`
  option would let the app wipe it).
- Tests: formats TestReadOnlyFormats, TestPasswords; service
  TestPasswordAndImports, TestConvert; gui TestReadOnlyFormats,
  TestPassword, TestPasswordAtLaunch; tui TestReadOnlyFormats,
  TestPassword; e2e TestReadOnlyAndPasswords (the daemon as a program:
  .ppt by path, .key uploaded over the WebSocket, Save refused, Save As
  .pptx, the .ppt untouched; the encrypted .odp's errors crossing the
  WebSocket, opened, no recovery copy, the password in no output and no
  file). Fixtures in internal/formats/testdata: LibreOffice's plain.ppt
  (office-shared's legacy/ppt testdata), enc-plain.odp and
  enc-plain.pptx (password "secret", made by a headless soffice on a
  pipe with storeToURL's Password, as office-shared's handover says),
  review.key and enc-hand.ppt from office-shared's test builders
  (LibreOffice writes no encrypted .ppt).
- **office-shared's three slideedit bugs fixed there** (14f319e,
  e6f3235) and adopted (d5a2733): `ensureBlock`, `SlideText` and the
  app's own New slide are gone (slideedit's AddSlide writes every slot
  the layout shows, title-content after a title slide; an empty text box
  holds a paragraph). `formats.Tidy` is kept, tagged, for what is left:
  notes typed then undone leave an empty notes block, and the caret put
  in a slide's missing notes makes them (laying out no longer does).
  Tests: TestNewSlideAndTextBox, TestLayingOutLeavesTheDeck,
  TestUndoneNotesLeftOut; FuzzReplay 60 s.
- Commits: 6b36b7c (formats, passwords, every UI), d5a2733 (the
  slideedit fixes adopted), the password line first in the bar, then this handover. Built against
  office-shared's live tree (committed and clean, 962df76) after 6b36b7c
  was first checked against 7b3c2eb through a scratch copy.
- Green: vet on linux, windows, darwin, freebsd, openbsd, netbsd; -race
  one package at a time; the page rebuilt by build.sh (the committed
  bundle first rebuilt byte for byte from its sources, its source map
  differing only in the folder's paths).
- The password dialog's browser round (2026-11-13, desk VM, headless
  Chromium over the DevTools protocol; the scratchpad's wuib/pw-round.sh
  with drive/pw.mjs and drive/pw-<app>.sh, under desk's lock, started and
  stopped): the encrypted file opened (uploaded, or by path in sheets'
  backstage) asks in the masked dialog (type password, autocomplete off,
  in no form, the file named, the focus in the field); a wrong password is
  said and the field emptied; "secret" opens it; no password in the
  address; a second opening canceled by Escape closes the dialog emptied;
  grep finds the wrong password in no log and no file of the daemon's or
  the WUI's. 16/16 checks for office-present and office-documents, no
  console or CSP problem. The round showed the bar's first line was another
  report line, so the password line now comes first (in office-documents
  too).

## The close fix (2026-11-13, the owner's report via the suite session)
c3da7ac: closing a changed new deck with Yes asked for a name and saved
but left the window open; Save As now takes what to do once saved
(saveAsThen) and Yes closes after it; a canceled Save As keeps the
window, Cancel keeps it, No closes unsaved. The file dialogs take a
test's answer (deckWindow.pick). gui TestCloseAsks drives the three
buttons through the close request (yes failed before). Yes and No worked
already (desktop-ui-widgets' MessageBox answers before dismissing).

## Found in office-shared
The three slideedit bugs are fixed there and adopted (above). Still
open there: empty notes after an undo, or after the caret visits a
slide's missing notes (Tidy meanwhile); iwork's plural feature names
(`uncounted` meanwhile); the readers' `Password string` (cannot be
wiped); OOXML agile/standard decryption (an encrypted .pptx is refused
with words). docedit's typing join (item 4 before) was fixed there
(ccbd231) for office-documents; this app had no separate workaround left.

## Questions for the owner (not decided; overnight rule)
- **Empty notes after an undo** (formats.Tidy, kept tagged): (a)
  office-shared's undo takes the notes container back and EditNotes
  stops making it (rec: the deck then never changes by looking), (b) the
  app keeps leaving empty notes out of what it writes (as built).
- **Recovery copies of a deck opened with its password**: (a) none until
  it is saved under a name (as built, rec: no copy of the deck in the
  clear on disk the person didn't ask for), (b) copies as for any deck
  (crash recovery kept, the contents in the clear in the state folder),
  (c) copies encrypted (needs office-shared to write encrypted files).
- **Installed fonts** (office-shared's question): layout, PDF and the
  pictures use the bundled families only; (a) allow installed fonts
  (rec there), (b) bundled only (as built).
- **The WUI's Open and Save As name paths on the daemon's machine**
  (office-documents' question too): (a) as built, any path (rec), (b)
  configured folders only.
- **The WUI's presenter page as a phone remote** needs the WUI reachable
  from the phone (`hosts` in office-present-wui.json, a non-loopback
  `listen`): (a) as built, the person configures it (rec: loopback by
  default stays safe), (b) a "remote" switch that listens on the LAN
  with its own launch link and a QR code.
- **One GUI window a deck** (as built) or tabs in one window.

## Next steps, in order
1. office-shared: empty notes after an undo (then drop Tidy, the
   owner's question); a hook on docedit's operations would let the renderers
   send operations in place of commands (principle 3's shape).
2. R146 adopted: the presenter view on the laptop's screen, the slides
   on the projector (Slide Show > Set up chooses), as 5.4 asks.
3. Not built yet in the UIs (so not shown): copy and paste of shapes and
   slides, thumbnails dragged to reorder, the slide sorter and outline
   views as editing, Format panel, smart-guide equal spacing, tables and
   charts on slides (Insert > Table, Chart), video and audio, comments,
   Find and Replace, the slide master view, rehearse timings, the pen and
   laser in the show, the TUI's View > Preview (the slide's picture in
   the editor), the WUI's real command search (a prompt now), the GUI's
   Recent files.
4. File watching merges outside edits only for an unchanged session; a
   changed one gets a notice. Sync-conflict copies are not detected.
5. Measure start time and memory; a UX review from VM screenshots; GUI
   and TUI rounds in the VMs (the BSDs, Windows), kitty and sixel in a
   real terminal.
6. Saving with a password (office-shared writes no encrypted files yet);
   the converter taking a password (a `--password-file`); an encrypted
   .pptx once office-shared decrypts Office's encryption.
