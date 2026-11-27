# office-present: handover

## 2026-11-27: webui, socket folders

- The owner, 2026-11-27: the WUI's open and link are goframework's app-plugin/client/ensure/webui (R408), its own serve.go and open-page code gone; checked on desk offline: with nothing running, link printed the address, open started the server and the page answered; the daemon's Unix socket is in disk.SocketFolder(runtime, len(name)) (R411), the same rule for the daemon, its is-it-running check and the UIs, so a deep %TEMP% or $TMPDIR no longer breaks bind.

## 2026-11-26: Run

- The owner, 2026-11-26: the ui roles (gui, tui, wui) in appkatalog-app.json; the WUI's `open` starts its server when nothing answers (serve.go, the suite's one shape: app-plugin/client/ensure at the page's address, this program, under a lock in the runtime folder, 10 s), then opens the signed link (test: TestOpenStartsTheServerFirst).

## 2026-11-26: the release's platforms

- This release's platforms (the owner, 2026-11-26): linux/amd64, linux/arm64, windows/amd64, windows/arm64, freebsd/amd64, darwin/amd64 and darwin/arm64 (an unsigned preview) in appkatalog-app.json, each command's path per system (.exe on Windows, zip there); `./build-all.sh` (PLATFORMS= for some) builds every release program into dist/<os>-<arch>/bin from goframework.io tools/footprint-apps.json's list (tags, -H windowsgui, cgo). Checked: every program built for all seven, offline against the workspace.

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
| office-present-wui | `wui` | the page (TypeScript) on the loopback interface (sign-in off by default; a launch link with it on); the show full screen, the presenter's page as a remote |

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
| `internal/edits` | the editing commands applied through slideedit and its text core (docedit), the same code in the daemon and the Go renderers; `Put` and `PlaceOf` (the place: slide, shapes, text selection); `Hash`; `View` (the page's shapes and text blocks, a table's cells, a chart's data); `clip.go` (shapes and slides copied: the app's clip, PNG and SVG of shapes), `tables.go`, `charts.go` (a chart's workbook part, its picture, its data read and set) |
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
slide (`advance`) moves on by the daemon's timer. The GUI puts the show
on the screens (R146, gui/show.go): with two screens or more the slides
full screen on the one chosen in Slide Show > Set Up Slide Show
(`Settings.ShowScreen`, else one other than the primary) and the
presenter view, a window of its own, full screen on the primary; V or
Alt+F5 swaps them; screens overlapping one before them (a mirrored
projector) count once; `platform.WatchScreens` brings the slides back to
the screen left when the projector goes and splits them again when it
comes; with one screen the presenter view is a switch in the one window.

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

## The owner's round of 2026-11-15 (GUI only, as office-documents')
Commits: ec10108 here; office-shared a5d1d80 and 42a5b24 (ui/titlebar,
ui/look/light, titlebar.ShowSettings, Print as a menu); desktop-ui-widgets
2922fc4 (Button.OnHold). The TUI and the page are unchanged.
- **Light by default**: Breeze light (breeze6) until Settings ›
  Appearance picks (R218 owntheme;
  `~/.config/office-present/office-present-gui-theme.json`); look.json
  never written; the window-menu button hidden.
- **The "This is the simple view…" note is gone** (GUI).
- **Title bar** (desktop-ui's own frame, a bar per tab): New, Open, Save
  (click; held: Save As), Export, Print, Settings; the window title; the
  Advanced switch at the far end (the ribbon's box gone).
- **Where the File backstage went**: Home/New → New's menu (Blank
  presentation and the six themes); the open decks list → the tabs and
  View > Switch Windows; Open → Open; Info → dropped (title and tab, path
  in the tab's tip, the slide count and format in the status bar,
  compatibility in its bar); Save → Save; Save As → Save held, F12;
  Export → Export's menu (PDF, handouts 3 a page, notes pages, every slide
  as a picture, then .xdeck, .pptx, .odp); Print → Print's menu (slides,
  handouts, notes pages: the page's three buttons); Close → the tab's ×,
  Ctrl+W; Options → Settings (General: Advanced, the classic menu bar, the
  presenter view; Appearance). Gone: Alt then F (the File key tip) and the
  backstage's own tips, and the classic menu bar's File menu (that bar is
  off by default). The other ribbon tabs and menus stay.
- **Keys**: none added or changed.
- **Tests**: gui TestTitleBar, TestSettings, TestThemeFile;
  TestLaunchTypeUndo no longer shoots the backstage; go test -race of every
  package; vet on linux, windows, darwin, freebsd; footprint GUI 23.68 MB
  (+557 kB, Breeze), recorded.
- **desk VM round** (2026-11-15, under desk's lock, started and stopped;
  the coordinating scratchpad's odtb/round6-8.sh, shots in odtb/shots):
  X11 (Xvfb) with desktop-ui's own frame, look.json dark and no file of
  the app's: the window in Breeze light; a dark own pick also tried
  (Classic 95 Light pick: drawn). Seen: New's and Export's menus, Print,
  Settings (General and Appearance), Save clicked on the opened file
  (toast "Saved …", the dot gone) and Save held 1.2 s (Save As). Seen, not
  ours: the title bar's buttons came out small in that build, as the
  workspace's desktop-ui and desktop-ui-widgets held another agent's
  uncommitted change to caption-sized title-bar buttons (left alone).
  Not seen: tooltips (none show on Xvfb; the tips are checked in the
  tests).
- **Questions**: Print as a menu of three (the owner said "Print"): keep,
  or a button for slides only (handouts and notes pages then only in
  Export)? The quick access row stays (Save there too). Toolbar icons were
  not asked for here (documents' IconsOnly is one line away).


### Round 2 (the owner's answers, 2026-11-15)
- **The quick access row is gone**: Undo and Redo sit in the title bar after
  the file buttons (greyed with their commands), Search (Alt+Q) at the far
  end beside Advanced (office-shared titlebar b60a7c8..). The quick access
  model is unchanged, so Alt then 1, 2, 3 still run its commands, though no
  number shows now (no widget draws them): the owner may want those tips
  dropped.
- **Every framework theme linked** (desktop-ui-themes-all; Breeze light
  stays the default): GUI about +7.5 MB, recorded in the baseline.
- Tests: the title bar test checks Undo, Redo, Search and no row;
  TestThemeFile checks 40+ themes; go test -race of every package; vet on
  linux, windows, darwin, freebsd. desk VM round (odtb/round9.sh): Basic and
  Advanced ribbons, Alt+Q's search, Settings, under Breeze light with
  look.json dark. The title-bar buttons were still small: the in-flight
  caption-size change in desktop-ui was not committed yet.
- **Icons only**: the ribbon's buttons are icons alone, large Advanced ones
  too (Ribbon.IconsOnly); stand-ins in gui/icons.go (duplicate Plus, delete
  slide and table row Trash, section Tag, front/back arrows, fill
  Highlight, outline Pen, weight Rows, link Attach, table inserts arrows,
  apply to all Check, from current ArrowRight, set up Settings, presenter
  User, hide Eye, normal Layout, sorter Cards, switch windows Columns, menu
  bar Menu; glyphs 16:9 and 4:3); words kept for Bring forward and Send
  backward. Present (from the beginning, F5) moved from the row to the title
  bar after Redo. Missing marks: R231.
- Commit: 90e7186.

## The 2026-11-13 office round (suite queue items 0 and 1)
Local commits (dev, not pushed), each green (vet on six systems, -race
package by package, e2e):
- bb26d0c **charts are pictures only** (no embedding at all): Insert >
  Chart and Edit Data removed from every UI, deckapi's CommandChart,
  CommandChartData, ChartData and Shape.Chart removed (TypeScript stub
  regenerated), the chart workbooks (parts/), the clip's Parts and the
  live charts gone. A deck saved before with chart embeds opens with each
  chart as its picture, the bar saying so (formats.LegacyCharts), and the
  next save drops the embed and its workbook. Tests: formats
  TestLegacyChart, gui and tui TestNoCharts.
- b87c859 formats.Tidy dropped (office-shared f7dad06 makes notes only
  when typed and takes them back on undo).
- 5bd5e27 the themes' body slots shrink by default (`fit: shrink`);
  .pptx/.odp placeholders moved by their slide keep their place
  (office-shared 3901c59); .pptx master and layout shapes kept while the
  layout rule is unchanged (77c47b3: written back to .pptx, not drawn
  here, .odp's still lost).
- 0991fe2 **tabs** (as office-documents': BrowserTabs, Ctrl+Tab and
  Ctrl+F6, Switch Windows, the TUI's switcher, the page's select with
  Alt+PageDown / Alt+PageUp, the page's close asking Save / Don't save /
  Cancel); the slide show keeps its own windows; f552dc1 drops the TUI's
  Ctrl+F6 workaround (office-shared 58f1de2 leaves a modified F6 to the
  program). Tests: gui TestTabs, tui TestSwitcher.
- bfcec35 themes rebuilt with bundle.jsonc.
The desk VM round (2026-11-13, under desk's lock, started and stopped;
the codemodify session's scratchpad osr2/: round.sh, round2.sh,
drive/page.sh and drive/tabs.mjs, the programs built CGO_ENABLED=0 and
copied to /var/tmp/osr2, removed after): the GUI on X11 (Xvfb, xdotool):
typed, Ctrl+N a second tab, Ctrl+Tab back, Ctrl+W on the changed tab
asks, Escape keeps it (shots osr2/shots/g-<app>); the page in headless
Chromium: Alt+N twice, the switcher stepping through every open document
and back, the select choosing one, Alt+W on a changed document asks Save
/ Don't save / Cancel, Cancel keeps it, Don't save closes it, logout:
**18/18**, no console or CSP problem (shots osr2/shots/w-<app>).
Seen: e2e TestOnlyTheUserComesIn failed once in a full -race run ("a
wrong token or certificate") and passed on its own and in the next full
run: watch for a flake.

## The pre-try gate (2026-11-15, the owner's rule)
The owner tries an app from the user's side only and expects the basics
to work first; the same smoke is the app's regression test.
- **After every change:** `go test ./e2e/` (capped.sh + env -i, as
  above). Its TestSmoke (e2e/smoke_test.go) is the host part: the four
  programs built as they ship, fresh folders; the TUI in a
  pseudo-terminal (e2e/tty_test.go, the calculator's copy plus alive,
  holds and ends, until goframework R236), the WUI's server and its
  WebSocket (the daemon watched through it, as the page does), the GUI's
  headless frame. Non-critical steps carry on after a failure.
- **Before a hand-off:** `python3 ~/go/src/goframework.io/tools/pretry.py office-present`
  (the race suite, the programs built as the try folder's build.sh
  does, then e2e/smoke/vm.py in desk under its lock: sway at 1366x768,
  fresh homes; the GUI by its accessible names, the TUI in
  desktop-ui-sample-terminal, the WUI in Chromium). Fixtures beside
  vm.py: features.pptx (LibreOffice's) and talk.xdeck (the same through
  `office-presentd convert`).
- **w11 (2026-11-20):** `e2e/smoke/w11.py` (smoke.json's "w11"; the
  gate's default runs it, `--steps w11` alone): the daemon, the GUI on
  talk.xdeck (fits; F12 to talk.odp in Windows' own Save dialog asks
  "Save as OpenDocument presentation?" with No focused: Return and Escape
  write no .odp, the Tab-diff ring), the TUI in Windows Terminal, the page
  in Edge. PASS.
- Host steps (19): daemon; page served; WebSocket; TUI opens the .pptx;
  a new slide (Ctrl+M, else the search) and its title typed; a shape from
  the search typed on while selected; Enter on a selected shape; a chart;
  Ctrl+S keeps .pptx; F12 as .xdeck; Export as PDF from the search asks
  the name; File shows the themes and the open deck; File › Export ›
  Export as PDF (then the keys back on the slide); the GUI paints the
  .xdeck headless; F5 and Escape; Ctrl+Z/Ctrl+Y; File › New from a
  theme; Ctrl+C quits.
- VM steps: 42, in desk: the daemon and the page's server; the GUI: opens,
  the first window within the screen, the title bar's buttons named, the
  icon-only ribbon's buttons named (a tooltip tried), the title typed,
  New slide, Layout, Duplicate slide, Shapes › Rectangle typed on, Enter
  on a shape selected by a click and by Tab, Insert › Chart, Undo/Redo
  in the title bar, From Beginning and F5 (full screen, Escape ends),
  Save on a new deck (Save As), New's themes (Harbour), Return in the
  file dialog, Open .pptx, Save by a click, Save held, Open .xdeck,
  Export's menu to PDF, Print's menu, Settings › Appearance (Breeze
  light, no theme file), Search, Advanced; the TUI: opens the .xdeck,
  Tab/typing/Ctrl+S, F5/Escape, Export as PDF; the page: decks shown,
  Tab and typing, Enter on a shape, Save As, Export (a PDF downloaded),
  Present, no console error; the GUI's close.
- Verdict: **FAIL** (2026-11-15; tests 122 s, build 9 s, VM ~600 s,
  about 20 minutes with desk's queue). Every failing step fails because
  of the app or the framework: run 4 has 38 of 42 VM steps ok; the
  race suite passes but for TestSmoke's app steps.
- Bugs the gate finds (left for the app or the framework, 2026-11-15):
  - GUI, "the first window is within the screen": 1284x795 on 1366x768
    (status bar cut off; shot vm/gui-main.png of the 2026-11-15 full
    run). Fixed since at the framework level (the first size clamped to
    the work area): run 4 opened at 1280x768 and passed.
  - GUI, "Shapes › Rectangle … typing on it while selected": after a
    pick in the Shapes menu the new shape is selected but typing doesn't
    reach it (the keyboard is not given back to the slide); vm/gui-shape.png.
    A click on the slide first makes Enter and typing work.
  - The owner's known bug, Enter on a selected shape, does **not**
    reproduce in the GUI (both steps pass: selected by a click and by
    Tab); in the page it does misbehave (next item).
  - Page (WUI), "Tab selects a shape, typing types into it" and "Enter
    on a selected shape": only the first typed character lands ("Gate
    deckW"), and the rest goes in reversed at the text's start
    ("s\tdrowGate deckWeb"): the caret doesn't follow the typing once
    the shape's editor takes over (keys sent by the DevTools protocol, as
    a keyboard sends them; report notes "web typing", "web enter").
  - GUI, "Return in the file dialog's Path field": the toolkit's file
    dialog (desktop-ui-widgets) reads a typed file's path as a folder on
    Return ("readdirent …/features.pptx: not a directory"), in Open and
    Save alike; vm/gui-stuck-Open.png. Its Open/Save button works (the
    other steps use it).
  - TUI (host TestSmoke): Ctrl+M (New slide) arrives as Enter in a
    terminal without the kitty keyboard protocol; File's Home page is
    built once at start (no themes, no open decks); File's page list
    takes no mouse clicks; after Export as PDF the keys don't reach the
    slide; Ctrl+Z doesn't undo (terminal-ui's app.suspend is Ctrl+Z too);
    Ctrl+C doesn't quit while the slide has the keyboard (Copy is Ctrl+C
    too) though the status line says "^C Quit". The search's Enter does
    *not* reach the next prompt here (documents' bug doesn't hold).
  - Notes, not failures: in desk's bare session Print says "Printing:
    platform: nothing to print with"; Appearance's list doesn't scroll
    to the chosen theme (Breeze (Plasma 6), selected, out of view); no
    tooltip shows on hover in headless sway; New, Export and Print are
    MenuButtons with no accessible action (pressed by the pointer here).

- **Gate fixes (2026-11-15/16; 2d89313, office-shared bb850ab, 5ffb494):**
  GUI: an inserted shape, chart, table or text box takes the typing at
  once (the ribbon leaves the keyboard on the slide, R251); a chart is on
  the accessibility bus as an image with its type, title and data; the
  first window 1200x700. Page: keys typed into a shape faster than the
  daemon answers go in order (the place is taken when each edit's turn
  comes). TUI (office-shared bb850ab): Ctrl+Z undoes (Install takes it from
  terminal-ui's app.suspend, as office-calculator); File's page is made
  anew as it opens; a click on File's list opens the page (the heading
  goes back); closing File gives the keys back to the canvas
  (Shell.Focus). The key hints say "^C Quit (off the slide)".
  e2e/smoke adopts R240, R242, R243, R249, R250.
- **Then (2026-11-16):** the page's typing needed three more turns
  (a9eba6c, 61676f9, 876aa60): typing on a selected shape now begins
  editing at once as Enter does, and keys typed faster than the daemon's
  answers go at a caret predicted past the keys still in flight (ahead),
  not the DOM's, which stays put until an answer is drawn. e2e/smoke: a
  chart is an image among the slide's shapes (its accessible role now).
- **Verdict after the fixes (2026-11-16):** PASS (tests in the full gate's
  run 1; VM every step ok in run 4, the web's "Gate deckWeb words" typed
  in order: the scratchpad's gate/r2/run4).
- **Keys for the owner's review:** Ctrl+C is Copy on the slide and Quit off
  it (proposed: Ctrl+Q, as office-sheets); Ctrl+M (New slide) arrives as
  Enter in terminals without the kitty keyboard protocol: proposed
  Ctrl+Alt+M in the TUI (New slide is in the search meanwhile; the smoke
  logs it).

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
Ledger: **R144** (cliflags operands; `--open` meanwhile). R146 (the
screens) and R147 (stock icons) adopted 2026-11-13 (Closed for
office-present); R146 (sway) waits on the owner.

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

## The 2026-11-13 round (2): screens, stock icons, the clipboard, tables, charts, the sorter
- **R147** (384499b): the ribbon's slide commands on desktop-ui's stock
  icons (New slide and Layouts `slide`, Picture `image`, Shapes `shapes`,
  Layout `layout`, From Beginning `play`, Table `table-insert`, Chart
  `chart-column`; Text box keeps slideedit's `text-box`); Present on the
  quick access bar, the GUI's own Present button gone.
- **R146** (8fc43d3): the show on the screens (above, Presenting); Slide
  Show > Set Up Slide Show (Automatic or a screen by name, a remembered
  one not plugged in shown as such, the presenter view on another screen;
  `deckapi.Settings.ShowScreen`). Tests: TestShowPlaces, TestShowOnScreens
  (platform.SimulateScreens: two screens, V swapping, the projector
  unplugged and plugged again through ScreensChanged, the dialog's choice
  remembered), TestLiveScreens (desk VM only, `OFFICE_PRESENT_LIVE_SCREENS`;
  the scratchpad's present-r146/desk.sh and vm/round.sh, under desk's
  lock): Xvfb 3840x1080 cut into two RandR monitors under openbox: the
  slides full screen on B, the presenter view on A, B taken away
  (delmonitor and a mode change) bringing the slides full screen to A, put
  back splitting them again, the whole desktop pictured at each step;
  headless sway with two outputs: placed on HEADLESS-2 and HEADLESS-1,
  unplugged back to HEADLESS-1, a new output splitting again, but sway
  refuses full screen (the ledger's R146 (sway), the owner's question), so
  the windows stay plain there (sway tiles them).
- **Copy, cut and paste**: shapes (fb72abd) as the app's clip
  (`edits.ClipMIME`: each box's or group's Djot, a placeholder's text as
  a box where it was, the pictures by name), pasted as one step with new
  ids, a step down and right on their own slide, their pictures along
  into another deck; PNG (192 dpi) and SVG of them, cut to them on a
  transparent ground, for other programs; a picture another program
  copied pastes as a picture. Slides (the sorter's Ctrl+C, X, V:
  `CopySlides`, `CommandPasteSlides`, in the sorter's commit): ids
  renumbered with their animations' references, pictures and chart
  workbooks along. GUI: platform.ClipboardSetItems (the clip, image/png,
  image/svg+xml); TUI: the view's own clipboard; WUI: `CopyShapes` (the
  daemon, slides too) and the system clipboard as HTML carrying the clip
  (a data attribute) plus image/png, the page's own copy otherwise.
- **Tables** (2948b42): Insert > Table (2 x 2 to 5 x 5) a box with a pipe
  table growing with its rows (fit=grow), the caret in its first cell, a
  grey grid added to the deck's styles with its first table; cells edited
  in place in the GUI and TUI (office-shared f37b0b2, cd33d5f): Tab,
  Shift+Tab, Tab past the last adds a row, Table Layout's row and column
  commands; the page edits them in a dialog (`CommandTableCells`).
- **Charts** (2948b42): Insert > Chart (column, bar, line, pie) a box
  embedding a workbook part (`parts/chart-<digest>.xsheet`: one sheet,
  categories down, a series a column, the chart) with PowerPoint's sample
  data, drawn live everywhere through formats.SlideOptions' Embed, its
  picture the fallback; Edit Data (GUI dialog, page dialog) writes another
  part and points the embed at it (undo goes back; parts are never
  changed). Parts are written outside the history, in the daemon and the
  mirrors alike; a part nothing points at stays in the bundle (pruning at
  save: next steps). .pptx and .odp exports write them (pptx reports no
  loss).
- **The slide sorter** (View > Slide Sorter, in every UI): the slides in a
  grid (GUI pictures, TUI cards with number, title, section and layout,
  the page's thumbnails filling it); a click shows a slide, a drag (GUI,
  page) puts it elsewhere, the arrows show one, Ctrl+arrows move it,
  Delete, Ctrl+D, the clipboard, Enter or a double click opens it.
- office-shared, additive (each its own commit, with a test): f37b0b2
  (slideedit names a table's cells so a click puts the caret there),
  17872d0 (the editor's styles follow a stylesheet a rule made: a blank
  deck's first table was drawn without its grid), cd33d5f (slideedit/tui
  draws a table's cells side by side, typing in them).
- The mirror's snapshot now takes the new bundle's chart embeds too
  (`e.Options.Embed`), not only its pictures.
- Browser round (desk VM, headless Chromium; the scratchpad's
  wuib/present2-round.sh, drive/present2.sh and present2.mjs): shapes
  copied, the system clipboard holding the HTML and a PNG, pasted offset,
  cut; a table inserted, its cells set in the dialog and read back; a
  chart inserted, a value that is no number said, the type, title, a value
  and a fourth series set, undone; the sorter: click, arrows, Ctrl+Left, a
  slide copied and pasted through the clipboard, Delete, Enter: 41/41
  checks, no console error, no CSP violation (after two fixes it found:
  a new table entered DOM editing in the page; the dialog checks' cell
  indexes). Shots: the scratchpad's wuib/shots/office-present/present2-*,
  present-shots3/ (GUI, TUI, slides), present-r146/pics/ (the VM's
  desktops).
- Sizes (unstripped, -trimpath, linux/amd64): office-presentd 36.8 MB,
  office-present-wui 13.3 MB; the charts bring the sheet model and the
  calculator into the daemon and the Go UIs. footprint.py --check passes
  (it measures the framework's programs).
- Watched: internal/mirror's -race run failed once in a 10 s run during
  this round and passed 13 times after (not reproduced; no output kept).

## Next steps, in order
0. **Packaging:** the desktop entry (decided 2026-11-20, option (c)): appkatalog's release manifest will declare the app's menu entry, Exec ... %F and the file types it opens (.xdoc, .xsheet, .xdeck and the foreign formats) in a later packaging round; nothing is built for it in the app (no CLI flags, nothing written at the daemon's first start). The MIME type names and the app's icon (none exists yet) are with the owner.
1. office-shared: empty notes after an undo (then drop Tidy, the
   owner's question); a hook on docedit's operations would let the renderers
   send operations in place of commands (principle 3's shape).
2. R146 on sway: full screen is refused there (ledger R146 (sway), the
   owner's question); once desktop-ui grants it, the desk sway round
   (present-r146/vm/round.sh) should show both windows full screen.
3. Not built yet in the UIs (so not shown): the outline view as
   editing, Format panel, smart-guide equal spacing, a table's cell
   styles and merges, chart styles and more types in the menu (the part
   holds any of chart.Types), a chart's data in the TUI, video and audio,
   comments, Find and Replace, the slide master view, rehearse timings,
   the pen and laser in the show, the TUI's View > Preview (the slide's
   picture in the editor), the WUI's real command search (a prompt now),
   the GUI's Recent files; thumbnails dragged in the GUI's Normal view
   (office-shared's slideedit canvas; the sorter and the page's rail drag);
   unreferenced chart parts pruned at save; the WUI's screen choice
   (browsers' Window Management API, Chromium only).
4. File watching merges outside edits only for an unchanged session; a
   changed one gets a notice. Sync-conflict copies are not detected.
5. Measure start time and memory; a UX review from VM screenshots; GUI
   and TUI rounds in the VMs (the BSDs, Windows), kitty and sixel in a
   real terminal.
6. Saving with a password (office-shared writes no encrypted files yet);
   the converter taking a password (a `--password-file`); an encrypted
   .pptx once office-shared decrypts Office's encryption.

## 2026-11-13: goframework fonts (fonts.md 2.3), step A
- **WUI fonts (step A):** the web UI serves goframework's graphics-fonts/webfonts under /fonts/ (wui/internal/server/server.go): each face of `webfonts.Default()` (GoFrameworkUI-* and GoFrameworkCode-*, Regular, Italic, Bold, Bold Italic; font/woff2, cached a year) and `/fonts/fonts.css`, the `webfonts.CSS("/fonts/", faces)` @font-face rules (no-cache). The page links it (`<link rel="stylesheet" href="/fonts/fonts.css">`) and names "GoFramework UI" first in its UI stacks and "GoFramework Code" first in its monospaced ones (wui/web/index.html; the copy under the embedded frontend folder is the same file, as build.sh copies it: no bundle rebuilt). The page's CSP is unchanged (its own origin's fonts and styles are allowed). Test: wui/internal/server TestThePagesFonts. The slides' text (Noto Sans, editor.ts's code runs) is left as the deck styles it.
- Checked: vet on linux, windows, darwin, freebsd (./...); `go test -race`, one package at a time, of every package the change reaches and the handover calls safe: all pass; no font-only failures.

## 2026-11-13: a document's fonts from the OS (R180)
Commit 960d294 (dev, not pushed), on office-shared ed9240d (its
handover has the Resolver's order, the fsType rule and the owner's open
questions). The programs no longer import office-shared's bundled fonts
(fonts/all, fonts/noto, deleted there): a document draws in the
installed font it names, its OS substitute, a generic family, GoFramework
UI last. The daemon 35.71 to 25.05 MB (linux/amd64). Themes plain, harbour and paper: Noto became sans-serif / serif, the .xdeck rebuilt (OFFICE_PRESENT_UPDATE=1); slate, ember and meadow keep Carlito, Caladea, Liberation Sans (the OS's, or their substitutes). PDF export does not yet report faces passed over for their licence (ExportResult has no notes field: office-shared's handover, question 3).
Tests import office-shared/fonts/fontstest (GoFramework UI only, the
same metrics everywhere; each program package has a fonts_test.go for
it). Checked: vet on linux, windows, darwin, freebsd; go test -race
package by package, all pass: no font-only failure left here.

## 2026-11-13 (late evening): Office exports name Office's fonts (the owner)
- office-shared 2fadc4c: on export to .docx, .xlsx and .pptx a generic family is written as Office's name (sans-serif Arial, serif Times New Roman, monospace Courier New); the document keeps the generic; an imported Arial stays Arial. Done once in office-shared's writers; nothing changed in this app.
- Checks on that commit: `go test -race ./...` and vet on linux, windows, darwin, freebsd pass here.

## Release cleanups, 2026-11-13 (the owner's D6, D7, D8)
- D8: the WUI embeds no source map. web/build.sh bundles without
  `--sourcemap`, app.js.map is gone from the embed and the tree, and
  sourcemap_test.go checks that no .map is embedded and no script names
  one. The bundle is otherwise byte for byte the same. The stripped
  linux/amd64 WUI is 336 KB smaller.
- Readme checked for release (2026-11-13): `go build ./daemon ./gui ./tui ./wui` writes no
  program; one build line a program, into bin/.

## 2026-11-14: Format Shape and the slide text's font, size and colour (release 0.0.1)
The owner's two items of 2026-11-13 (rival-comparison.md's two musts).
- **office-shared** 1bef7f5, 3cd7637 (ui/slideedit/format.go): SetShapeFill,
  SetShapeOutline, SetShapeOutlineWidth (OutlineWidths), ShapeFill,
  ShapeOutline, OutlineParts, CanFormatShapes, for selected boxes (not
  slots or groups), one undo step through set-box's `style`; the
  format's own keys (`fill`, `stroke`; `background-color`, `background`,
  `border` taken out when set); a text box's No fill / No outline write
  nothing; a preset shape in the theme's look gets `fill:
  var(--accent1); color: var(--light1)` written first so one part
  changed keeps the rest. SetFontFamily, SetFontSize, SetFontColor
  (docedit's, at the caret or on all of the one selected shape's text);
  FontFamily, FontSize, TextColor (what the text is drawn in:
  ResolveText, its block's style over render/slide's new Placed.Base,
  NotesBase for the notes), FontColor (set on the text). No format
  change: the model, .xdeck, .pptx (a:solidFill/a:noFill, a:ln w and
  colour, a:rPr sz, solidFill, latin) and .odp (draw:fill, draw:stroke,
  svg:stroke-*, fo:font-size, fo:color, style:font-name; theme colours
  as hex) carried fill, stroke and span styles already.
- **This app** af4e9c3 (deckapi, edits, service, appui, GUI, TUI) and
  9f08d2d (WUI): Home > Font: the font box (State.Fonts and
  State.Generics, as office-documents'), the size box (docedit's sizes
  plus 54, 60, 66, 80, 96), Font colour (docedit's `home.color.auto`
  and `home.color.<id>` as text commands; the button itself, whose
  colour each editor keeps, is left out). Home > Drawing: Shape Fill,
  Shape Outline (No fill / No outline, Text and Background and Accent 1
  to 6 from the theme, docedit's ten standard colours), Outline Weight
  (Advanced). deckapi: CommandFont, CommandFontSize, CommandFill,
  CommandOutline, CommandOutlineWidth; View's Shape.Fill and Outline,
  Block's and Run's Font, Size, Color (the page's boxes). Key tips
  OF, OS, OC, GF, GO, GW (chosen not to move Home's existing ones: F
  and SH are taken). **No key added.**
- Tests: slideedit TestShapeFillAndOutline, TestShapeThemeLook,
  TestFontFamilySizeAndColour, TestFormatsSavedAndReopened (.xdeck);
  pptx and odp TestShapeFormatRoundTrip; edits TestFormatShapeAndFonts;
  gui and tui TestFormatShapeAndFonts; appui
  TestThePageOffersTheSameFormats (the page's lists are the Go UIs');
  FuzzReplay gained the new commands (60 s, nothing found).
- Checks: vet on linux, windows, darwin, freebsd (both repos); go test
  -race package by package here, all pass, each commit's tree checked
  alone (the charts agent's work in progress left out); office-shared
  -race ./...: only the seven known R179a failures. No golden changes.
  Not seen in a browser or the VMs (no UI launched).
- Found here, fixed 2026-11-14 (office-shared 03ec3f9, tests ed576aa):
  typing into a shape just inserted (Insert > Shapes) was refused: its
  box holds `" "`, an empty container, and docedit's caret clamps to 1
  ("bad position: 1 not in 0..0"). See the section at the end.
- Next: a Format Shape pane (office-ux 5.3) with a colour picker for
  any colour; Grow/Shrink font (docedit's DocumentCommands, keys
  Ctrl+Shift+. and Ctrl+Shift+, for the owner's review); setting a font
  on an empty placeholder (applies to nothing now: nothing to span);
  the font box on placeholders' layouts (Design's fonts).

## 2026-11-14: native charts back on slides (the owner's 2026-11-13 approval, release 0.0.1)
A chart keeps its data inline in deck.dj (office-format-spec.md 9.8, new):
no workbook, no part, no picture.
```
{#c1 x=2cm y=4cm w=16cm h=9cm type=column title="Sales by quarter" legend=bottom}
::: chart
| | North | [Margin]{type=line axis=secondary} |
|---|---|---|
| Q1 | 120 | 0.2 |
| Q2 | 135 | |
:::
```
Options as attributes (type, title, stacked, legend, x-title, y-title,
style), the table categories by series (a combo's series type and axis on
a span in the header; an empty cell no value; plain decimals). Limits
255 series, 4096 categories (Edit Data takes 50 and 500).
- office-shared (40734ad, 0aeb402, 9c04d06): `chartdata` (the table, links
  attr and djot only), deck.Kind `Chart` with `Shape.Chart`, `chart` a
  reserved div class; chart.FromInline / ToInline; deckops add-box takes a
  chart div, set-box its options, `set-chart` (new) its table, exact
  inverses; render/slide Options.Chart with the opt-in render/slide/charts
  `Draw` (render/slide links no chart code; without it a chart shows its
  title and table as text); .pptx export a graphic frame and a chart part
  with c:strCache/c:numCache, Sheet1 references, no workbook; .pptx import
  of a chart with caches as a native chart (styling reported), without
  caches a picture as before; .odp export a picture (SVG from the data),
  reported. LibreOffice 26.8 headless reads the exported .pptx as charts.
- here (041370f, 98fea39): CommandChart / CommandChartData / ChartData /
  Shape.Chart back in deckapi (stub regenerated); edits/charts.go (insert,
  ChartOf, Edit Data as one set-chart + set-box step); formats.SlideOptions
  draws charts everywhere; copied shapes keep a chart's data; the GUI's
  Edit Data dialog (gui/chartdata.go), the TUI's (tui/chartdata.go: radio
  buttons for the type, a grid of inputs), the page's grid dialog. Ribbon:
  Insert > Illustrations > Chart (key tip CH) and Edit Data (ED); no new
  key. formats.LegacyCharts reworded (old embeds still open as pictures).
- .xdoc: the same block is meant for documents, not built (the documents
  agent is in docedit); a document reader today sees a div with its table.
- Tests: edits TestCharts, gui/tui TestChart, FuzzReplay chart cases
  (90 s); office-shared chartdata, deck TestChartRoundTrip, chart
  TestInline, deckops TestChartOperations, charts TestDraw/FuzzDraw, pptx
  TestChartRoundTrip (+FuzzImport seed), odp TestNativeChart. -race, vet
  on four systems, e2e: green. No golden changed.
- Sizes (stripped linux/amd64, footprint-apps --update office-present, the
  baseline in goframework's tools/footprint/apps-baseline.json, left
  uncommitted there): daemon 17.26 -> 17.45 MB, GUI 22.70 -> 23.12, TUI
  14.75 -> 15.15 (chart, sheet and numfmt now linked for drawing charts),
  WUI 9.47 -> 9.48.
- Next: the page's chart dialog in a browser round (desk VM); the TUI's
  frame of a chart is empty (slideedit/tui could print its type and title);
  slideedit's ShapeName says "box" for a chart; legend/stacked and series
  types not editable in the dialogs yet; .xdoc charts.

## 2026-11-14: typing into a new shape (office-shared 03ec3f9; ed576aa)
- Cause: Insert > Shapes writes the box with `" "`, which reads as an
  empty text container (0 positions, no paragraph marker). docedit
  clamps every caret to at least 1, and doc refuses any insert past the
  end or text before a block marker, so the first key was refused. The
  app's `shape()` is unchanged: the fix is docedit's (an imported shape
  with no text has the same empty body). Type in an empty container now
  makes its paragraph first, in the word's undo step; Enter there makes
  two paragraphs.
- Tests (each fails before the fix): edits TestShapeTyping (every preset,
  daemon and mirror alike, Enter, a two-line paste), service
  TestShapeTyping (the WUI's path, daemon only), gui and tui
  TestShapeTyping (ribbon then keys).
- Checks: office-present `go test -race ./...` all pass; office-shared
  only the seven R179a failures; vet on linux, windows, darwin, freebsd
  (both repos). No UI launched, no key changed.
- Not fixed, seen in passing: Enter on a selected shape that is not being
  edited is refused (errNoText) where typing starts editing; worth the
  same behaviour as typing (intoText) if the owner wants it.

## Sign-in off by default, 2026-11-14 (the owner; goframework R216)
- **The web UI's launch-link sign-in is off by default.** `office-present-wui open` opens `http://127.0.0.1:50211/`, `link` prints it, the start line on a terminal prints it; no key file is made. Any user account on the machine reaches the page (and so the daemon's Open/Save As on the user's files); Hosts (421) and Origins (403) stay on, on or off. With a non-loopback `listen` and `hosts`, sign-in off means anyone who can reach that address gets in: turn it on there.
- **Turning it on:** `"signIn": true` in `~/.config/office-present/office-present-wui.json`, `OFFICE_PRESENT_WUI_SIGNIN=true`, or `--sign-in` on the command line (anywhere; `link`/`open` take it too, needed when the setting is not in the file). On, behaviour is exactly as before (R112).
- **How** (as office-calculator e58020a): wui/main.go (`Config.SignIn`, `signInFlag`, `giveLink` plain address with off, `openAddress` through system-open's URI); wui/internal/server/server.go (`Config.SignIn` → `LaunchSettings.Off: !SignIn`, networking-http-server 0ab4307; `GET /sign-in` answers `{"on": bool}`, no-store, behind Require, so 401 when on without a session). The page is unchanged: it has no Sign out and no session-ended handling (a 401 was never read as an ended session), so there is nothing to hide or hold back; GET /sign-in is served as in every suite web UI, unused by this page.
- **Tests:** wui/internal/server TestSignInOff (every path 200 without a cookie, /sign-in off, the link plain, the WebSocket reaches the daemon with its token and no cookie, logout harmless, another name 421, another site's WebSocket 403 and the daemon unreached), TestSignInOnTellsThePage (/sign-in 401 without a session, on with one); every older server test now sets `SignIn: true` (exactly the old behaviour); wui TestSignInFlag, TestTheLinkCommandsBothWays (off: plain address printed and opened, nothing made in the runtime folder; on: a launch link and the key). Checks: `go test -race ./...`; vet linux, windows, darwin, freebsd.
- **Not run:** a browser.

## No Sign out, 2026-11-14 (the owner)
- No web UI of the suite has a Sign out, with sign-in on or off. This page never had one; only comments changed (wui/internal/server). With sign-in on, a session ends by idle (12 h) and lifetime (7 days); `POST /logout` stays on the server, harmless and unlinked.

## The owner's key decisions (2026-11-15)
- The terminal UI: **Ctrl+Q quits**, Ctrl+C only copies (the key hints say
  ^Q Quit).
- The terminal UI's New slide is **Alt+M**, shown in the status line
  ("Alt+M new slide"): it works in every terminal (the owner's tweak,
  2026-11-15). Ctrl+Alt+M and Ctrl+M stay bound as extras (they work only
  where the terminal tells them from Enter, the kitty keyboard protocol);
  the readme says so. The GUI keeps Ctrl+M.
- The hidden quick access key tips (Alt then 1, 2, 3, 4: Save, Undo, Redo,
  Present) are gone.
- **The full gate after the keys (2026-11-16):** PASS (tests, build and VM; the scratchpad's gate/r2/keys1).
- **The full gate after the Alt+M tweak (2026-11-16):** PASS (the scratchpad's gate/r2/altm).

## Round 3 (the owner, 2026-11-15)
- **Duplicate, then click the duplicate: error toast** ("the slide's text
  must be one slide of the same id"). Root cause: a thumbnail click (or
  Page Down in the TUI) shows another slide, whose layout says the content
  changed; the GUI and TUI then sent the newly shown slide's text as the
  slide the event started on. `edits.SlideMade` sends the started-on
  slide's text, only when it changed (eb67a29). office-shared's Duplicate
  also makes fresh ids on the parsed slide (866cbb0). The page sends only
  commands, no slide text, so it never had the bug. Tests: GUI and TUI
  TestDuplicateThenEdit (the GUI one saves and reopens); both fail before.
- **Errors:** plain words in GUI, TUI and page (office-shared ui/problem,
  src/plain.ts 19e0d67); the GUI logs the whole error on stderr.
- **Wheel:** the slide sorter's was inverted, fixed (TestSorterWheel). The
  slide canvas has no wheel handler (its thumbnail rail does not scroll by
  the wheel: a next step if decks get long).
- **Title bar:** right-aligned, Advanced an icon toggle (office-shared).
  The opening zoom: the slide already fits the canvas; unchanged.
- **Gate (02ecf82):** the title bar's order, Duplicate then the thumbnails
  and typing on the duplicate with no error, the real wheel over the
  sorter (pictures compared).
- **No window menu button (the owner, 2026-11-15):** main.go pins
  `Application.SetHideWindowMenu(true)` before the first window; it covers
  every frame desktop-ui draws, dialogs included (Settings, Print, the
  file dialogs). The gate checks no "Window Menu" button in the main
  window, Settings, the file dialogs.
- The gate's close step raced (the window closing with nothing unsaved
  while its tree was read: "gui ended"); its wait now takes that as closed
  (ca75f38).
- **Gates (2026-11-16):** round3 failed only the close step's race (VM otherwise all ok, the new steps included); round3b failed once on "a click on Save writes the PowerPoint deck" (" sa" of " saved" lost, no error in any log; that step passed in round3 and round3c: a typing flake, watch it); round3c (build and VM) PASS. The RTL round's re-gate is covered.
- **Slide wheel (the owner, 2026-11-15):** the wheel over the slide turns
  slides (down: next, up: previous), the thumbnail column scrolls under the
  pointer (office-shared 4a73f14). There is no slide zoom, so the "scroll
  the zoomed slide first" case doesn't arise. TestSlideWheel and a gate
  step with the real wheel (de4e2c5).
- **Ribbon tab titles cut (2026-11-15):** fixed in office-shared (060dff6);
  TestRibbonTabsFit starts the window at 1x to 2x in breeze6, fluent and
  adwaita (gui/tabs_test.go: testScale, testPack); the gate checks the
  titles whole and the boxes no narrower than the words (the VM runs at
  1x, where the old code fit too: the headless test is the proof).
- **Gate after the tab fix (2026-11-16):** PASS (tests, build, VM; scratchpad gate/r2/tabs).
- **Present's gate after the slide wheel (2026-11-16):** PASS (gate/r2/wheel2; the first try, wheel, caught one notch turning two slides, fixed in 50e1a01).
- **R277 (2026-11-16):** a notch is exactly 1 now; the slide wheel counts notches (office-shared a7a9825), the sorter scrolls 60 px a notch (tested, gate 120 px for two). Gate r277: PASS.
- **R281 (2026-11-16):** the ribbon's marks in the look's colours (office-shared 650eba1); shape fill is IconFill (62862eb).
  Gates (2026-11-16): r281 PASS (documents: a load flake in TestHeaderFooterInPlace's double click under the gate's race run, 5/5 alone, its tests step re-run PASS in r281b).
- **R282 (2026-11-16, 5e23799):** duplicate, the four arrange orders, link, table rows/columns and delete row, presenter view, hide slide and switch windows take the framework's marks.
  Gate r282 (2026-11-16): PASS.
- **desktop-ui cfd1684 (2026-11-16, 88cb537):** the last stand-ins gone (the slide sizes keep their glyphs); Shape Fill and Shape Outline show the selected shape's colours on their bars.
  Gate cfd1684 (2026-11-16): PASS.

## 2026-11-16: Office XP is the default look (goframework R290)
- The owner found the office apps' look unimpressive and chose Office XP (2001), with an original full-colour icon set used only with it. goframework's new pack `officexp` (desktop-ui-themes-officexp 564cfd3, Luna's controls and caption with Office XP's command bars, menus, tabs, combos and icons) is the light default: office-shared ui/look/light `LightPack` (fc1381f) for documents, sheets and present; the calculator's `lightPack` (1908e33). A theme the person picked in Settings › Appearance still wins. The ribbon reads as a menu bar over a docked command bar; its File button stays the accent fill (drawn here, not by the look).
- The smoke drivers expect Office XP in Settings › Appearance; the four pre-try gates pass (2026-11-16).

## 2026-11-17: each Office era's ribbon parts (goframework R296)
- The ribbon's File button is back as the look's own application button (Office XP's File menu title by default; 2007's round button, 2010–2016's coloured File tab, 2021's word), dropping the title bar's file actions (`Ribbon.FileMenu = bar.FileMenu`; office-shared's titlebar.Bar.FileMenu). No key was added.
- In the ribbon eras (2007 on) the title bar's file and edit buttons stand at its start (the quick access toolbar), 2016 has the Tell me box after the tabs instead of the Search button, 2021 a search box centred in the title bar; Office XP, the default, keeps the owner's order. The smoke drivers are unchanged (Office XP).
- Zoom: no zoom (the slide is always fitted), so only the File button; 2007 on it is a slider between minus and plus.

## 2026-11-17: Alt+F; the File button office-only (goframework R296 follow-up)
- The owner's ruling: the File button is office-only, so office-shared (23d54b3, ui/look/era) draws it and the ribbon groups per era itself; desktop-ui's hooks are gone (7371860). Nothing changes on screen (pixel for pixel).
- **Alt+F** (owner-approved: hold Alt, press F) opens the ribbon's File menu, from anywhere in the window (office-shared's Shell). Checked for clashes: no GUI command has Alt+F, the classic menu bar's titles take no F, nothing in the window's mnemonic walk takes it. Test gui/altf_test.go TestAltFOpensTheFileMenu (Basic, then Advanced with the menu bar; key tips not started).
- Gates (desk, 2026-11-17): officexp, office2003, office2007, office2010, office2013, office2016, office2021 each 4/4 PASS (documents, sheets, present, calculator; tools/pretry.py, fresh clones with each pack the default, as R296's agent ran them): 28/28, office2010's sheets Export step included.

## 2026-11-17: TUI and WUI in parity with the signed-off GUI
The owner signed off the GUI; this round brought the terminal UI and the page to it (table: the coordinating scratchpad's parity/office-present.md).
- **File** is the GUI's File menu in both, no backstage anywhere now: New ▸ (Blank presentation, the themes), Open…, Save, Save as…, Export ▸ (PDF, handouts, notes pages, pictures, then every format a copy can be saved in), Print ▸ (the page only: slides, handouts, notes pages through the browser's PDF viewer), Settings…. **Alt+F** opens it, a click on File too; no key tip on File. TUI: office-shared's ribbon/tui `FileOptions` (4e0e247), tui/file.go; page: src/filemenu.ts (the same file in documents and sheets), the Open… dialog.
- **Settings…**: General (Advanced, the presenter view; the TUI also the classic menu bar; the TUI lacked the presenter view before) and **Appearance** (TUI: terminal-ui's themes in `~/.config/office-present/office-present-tui-theme.json`; page: light by default, Light, Dark, As the system).
- The page: the first-run note gone; the header carries the GUI title bar's buttons (New ▾, Open, Save, Export ▾, Print ▾, Undo, Redo, Present, Search, Advanced, Settings); the **command search** (Alt+Q) is a dialog listing the commands as typed (it was the browser's prompt).
- Gate: e2e/smoke_test.go (Alt+F's menu, Settings, Export › PDF, New › Harbour) and e2e/smoke/vm.py (the TUI's Alt+F › Export › PDF; the page light, no note, its buttons, Alt+F's rows, Save as…, Export › PDF, Settings and Dark, the search). Tests tui/file_test.go TestFileMenu.
- Owner questions: the TUI's title-bar buttons; the page's classic menu bar (none yet); Print in the TUI (none: Export's PDFs); Alt+F where a terminal's or browser's menu bar takes it.
- The page's dialogs give the keyboard back as they close (filemenu.ts giveBack: Chrome left the restored focus deaf after a modal dialog, found in sheets' gate). Gate (parity6, 2026-11-17): PASS.

## 2026-11-18: parity round 2 (the owner's rules for TUIs and WUIs)
Table: the coordinating scratchpad's parity/office-present.md (Round 2).
- **Keys:** the GUI's alone: New slide is Ctrl+M (Alt+M only where the terminal lacks the kitty protocol; Ctrl+Alt+M gone), Ctrl+Alt+A, Ctrl+F1; Escape starts no key tips. The page dropped Alt+N/W, Alt+PageDown/Up, Alt+F5 and captures Ctrl+F6, Ctrl+]/[ and Ctrl+F1.
- **Ctrl+Q** still quits the TUI (kept, owner question).
- TUI: no key hints, no status-line hints; the tab row's tools (Undo Redo Present Search Advanced Settings ×); **Print ▸** slides, handouts, notes pages (and Ctrl+P), each a dialog writing the PDF. Themes Light (default) and Dark.
- The page: classic menu bar, × in the header. Still missing in the page: key tips and group launchers.
- Root causes fixed: the e2e's Ctrl+M step waits for the deck loaded ("Slide 1/"); the TUI's close continuation was dropped by the mirror the daemon's state closed first (closeCall).

## 2026-11-18: parity round 3 (full parity in the page and the TUI)
Table: the coordinating scratchpad's parity/office-present.md (Round 3).
- **The page's key tips** (Alt alone, F10, then letters; Escape a level back) are the GUI ribbon's: internal/appui/wui.go + wuigen write wui/web/src/commands.ts (`go generate ./internal/appui`; TestWUICommandsCurrent keeps it current, TestWUICommandsGUIs: the GUI's commands, not the TUI's own view.notes/view.preview). A gallery's tip sits on its first item. Group launchers: present's ribbon has none (n/a).
- The page's ribbon is the GUI's: Home › Clipboard Cut and Copy (the text's own cut/copy, the shapes', the sorter's slide); "Layouts" (the menu bar showed "New slide" twice); Insert's groups in the GUI's order with Table Layout (Row below, Row above, Column right, Delete row: on the selected table, as with the caret in its last cell; owner question) and no extra "Edit table" (Enter or a double click edit a table); Slide Show › Set Up Slide Show (a dialog) and Presenter View (the daemon's setting as a toggle); the GUI's labels (Widescreen (16:9), From Beginning, Slide Sorter). The menu bar's rows take the registry's words, a gallery one submenu.
- The page's command search is the registry's (commands.ts: words, keywords, place, key). New keys captured: Ctrl+J, Ctrl+Alt+S, Ctrl+=, Ctrl+Shift+=.
- The show (page and TUI): Presenter View on, a show starts in the presenter view; V and Alt+F5 switch (the GUI's one-screen behaviour); the page's P is pause/resume (was "previous"), R resets the timer, + and − size the notes. The page shows full screen as a whole so the presenter view draws over the show.
- TUI: Slide Show › Set Up Slide Show (this terminal, Presenter view, another terminal's --presenter) and Presenter View, both missing before (the setting did nothing in a show). Test TestPresenterInTheShow.
- Gate: e2e/smoke/vm.py (key tips by Alt and F10, H I a new slide, Cut on a drawn rectangle and Undo, Set Up and Presenter View, the show in the presenter view and V, the registry's search, Layouts once in the menu bar).
- Checks: go test -race ./...; vet on linux, windows, darwin, freebsd. Pre-try gate: office-r3 failed at the gate's own vm.py (a name, `shapes`, shadowed a helper: fixed), office-r3b PASS.

## 2026-11-18: parity round 3b (the owner's answers to round 2's questions)
- **Alt+X quits the TUI** (the owner's answer 1, in every TUI): app.quit is Ctrl+Q (kept, answer 2) and Alt+X (office-shared `rtui.QuitKey`); the tab row's × stays (answer 16). No GUI key takes Alt+X (the registry, Alt+F/Alt+Q, the menu bar's mnemonics). Test TestAltXQuits.
- **Terminal-only keys gone** (answer 6): office-shared's Shell.Install unbinds terminal-ui's redraw (Ctrl+L), suspend (Ctrl+Z) and Ctrl+C quit; only the GUI's keys, Alt+X and the Alt stand-ins in terminals without the kitty protocol remain.
- **The page's Search button** (answer 18): "Search", tip "Search commands (Alt+Q)", as the GUI's button (an icon with that tip: the key only in the tip).
- No change (as implemented): the page's table buttons act on the selected table's last cell (19), × in the TUI and page (16).
- Gate: e2e/smoke/vm.py: the page's Search label and tip; the TUI: Ctrl+C does not quit, Alt+X does, the daemon and page go on. go test -race ./...; vet on linux, windows, darwin, freebsd. Pre-try gate (office-r3c): PASS.

## 2026-11-19: Save As of a new file starts in Documents (the owner)
The owner's decision (2026-11-19): Save As for a deck never saved starts
in the user's real Documents folder, in the user's language, else home; a
saved deck keeps starting in its own folder. Through goframework's
`xtend-user/userdirs.DocumentsFolder()` (added for this: xtend-user 03812e4,
ledger R336; xdg-user-dirs' user-dirs.dirs, Windows' Known Folders,
macOS' ~/Documents).
- **GUI:** gui/window.go `saveFolder()` for Save As, Export as PDF, handouts,
  notes pages, Export slides as pictures and Save a copy (`folder()` stays
  for Open and Insert Picture).
- **TUI:** tui/app.go `saveFolder()` for the suggested paths of the same
  (was the working folder).
- **WUI:** the daemon reads the folder once at its start into the new
  `State.SaveFolder` (`saveFolder`; a Documents folder made later is taken
  at the next start); the page's Save As prompt (and the one before closing) suggests the name there
  for a new deck (it saves on the daemon's machine, so it needed this);
  its downloads go through the browser, unchanged. Page rebuilt
  (wui/web/build.sh), the TypeScript API regenerated (go generate).
- Open and the other pickers are unchanged.
- **Tests:** TestSaveAsStartsInDocuments (gui, tui; each with its own HOME,
  a translated folder through user-dirs.dirs, then a saved deck in its
  own folder); e2e TestSmoke checks the daemon's SaveFolder in a home whose
  user-dirs.dirs names "Documentos"; e2e/smoke/vm.py checks the GUI's
  Save As dialog of a new deck opens in ~/Documents.
- Checked: go test -race one package at a time; vet on linux, windows,
  darwin, freebsd; pre-try gate (docsfolder, 2026-11-19): PASS.

## 2026-11-20: goframework R248 adopted; R174 through office-shared
- e2e/smoke/vm.py: `fits_or_resize` is gone (goframework R248: desktop-ui holds a first size to the work area less the desktop's frame). The first window's step now checks, resizing nothing, that the window with its frame is wholly on the 1366x768 screen (`first_window_fits`; `gui.shot` checks the size too). The GUI's first size stays 1200x700.
- office-shared's manifest (bundle.jsonc) is now goframework's config-jsonc/document (R174): nothing to change here.
- Checked: office-shared 5fc5a25; go test -race ./...; vet on linux, windows, darwin, freebsd. Pre-try gate (office-r174/gate2): PASS, the first window's frame within 1366x768. In an earlier run (gate), with no change from here: documents' TestRecovery failed once under load ("left: s1-mch.*", 30/30 alone); sheets' page chart missed its 5 s wait once; present's TestSmoke hit desktop-ui/style mid-edit by another session (shippedIconStems undefined). All passed on the rerun.

## 2026-11-20: goframework R144 adopted (files are arguments); R211: nothing to adopt
- **R144** (cliflags 3fb1c07): `--open` is gone; the GUI and the TUI take the presentations to open as arguments, `Files []string \`argName:"file"\`` (several; flags before, between or after; `--` before a name with a dash), so a desktop entry's Exec is `office-present-gui %F` (this repo ships no .desktop file yet; whoever writes one uses %F). Help: `[<file>...]` in the usage and an Arguments section. The list-separator joining of --open is gone with it. Tests: gui and tui TestFilesAreArguments (two files around a flag, after --, none, --open refused, the help); the host smoke (e2e TestSmoke) starts the TUI and the headless GUI with a file argument, the gate's VM smoke the TUI.
- **R211** (destructive confirms default to No): this app has none. Its questions are "Save changes?" (left as it is, by the brief) and the lossy "Save as <format>?" (Yes writes a file that drops what the format can't hold; the page uses the browser's confirm). Whether that one counts as destructive is the owner's call; it is unchanged.
- Checked: go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate (office-r211/gate) PASS.

## 2026-11-20: two flaky tests fixed (the coordinator: waits on state, not sleeps)
- Found as office-documents' flaky tests; this app has the same code and takes the same two fixes (its own tests had not failed).
- **The recovery copy outlived a discard** (TestRecovery's "left: s1-…", a real race, not the test's alone): a recovery timer that had fired wrote its copy outside the lock, so a Close (or a save) removing the copy while it wrote left the files behind it (`Timer.Stop` does not wait for a function running). `session.drops` counts the copy's removals (`dropRecovery`, under the lock); `writeRecovery` takes it with its check and, when it changed while it wrote, removes what it wrote. (Its TestRecovery already waited for the .json, written last.)
- **The ribbon drawn stale** (the TUI's TestFileMenu: "the cell at 1,1 … a widget changed without Invalidate", Paste): `refresh()` drew the ribbon again only when the document shown was ready; a new one still loading greys the commands, and the ribbon kept them as they were. It now refreshes either way.
- Proof under load: documents: TestFileMenu -count=20, TestRecovery -count=40; present: TestRecovery -count=40 beside office-sheets' `go test -race -count=2 ./internal/...`, all passing. go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate (office-flake/gate) PASS.

## 2026-11-20: goframework R180's export notes; R267 checked
- **R180** (system-fonts Face.Embedding/Embeddable, graphics-pdf's hollow box for a character no face has): `ExportResult.Notes` (docapi/deckapi): a PDF export says which faces their licence kept out of it, their text drawn with the next font (the Resolver's `Restricted`, a Resolver of the export's own). The GUI's "Exported …" toast and the TUI's notice add the notes and turn to a warning; the page, which only downloaded, says them in its toast after the download when there are any (no new element; full parity, the coordinator 2026-11-20). Test internal/service TestExportNotesTheFacesLeftOut (a restricted copy of GoFramework UI in the PDF's font folder, `pdfFonts`). office-shared's fsType rule is system-fonts' (`fonts.Embeddable`).
- **R267** (a label in a merged caption takes the caption's ink): no workaround here (office-shared's title bar has none); nothing to drop.
- Also: the recovery copy's drop count moved beside `protected` so gofmt keeps the struct's columns.
- Checked: go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate (r263-gate) PASS.

## 2026-11-20: the owner's answers
- **A lossy "Save as <format>?" is destructive and opens on No** (Enter keeps the Presentation format, .xdeck), in every UI: the GUI's message box `Default: widgets.ResultNo`; the TUI's Confirm `DefaultButton(1)` ("Keep .xdeck"); the page's `window.confirm`s replaced by its own dialog (`#lossyAsk`, `askLossy`, as office-documents': Yes, No, Cancel, No focused, Yes keeping its accent). Tests gui TestLossySaveOpensOnNo and tui TestLossySaveOpensOnKeep (a daemon that says .odp loses some: no deck the writers report lost was at hand); the gate saves natively only (no lossy step: the page's dialog is office-documents' and gated there).
- **MIME types (the owner, 2026-11-20):** exactly application/better-docs.xdoc, application/better-docs.xsheet, application/better-docs.xdeck (office-shared `bundle.MediaType`, office-format-spec.md 2.5); nothing in this app named one before (its file dialogs filter by extension); the desktop entry (appkatalog's manifest, later) names them.
- the app icon (the owner asked for proposals, 2026-11-20): drawn for review, not shipped, in the session scratchpad's office-icons/ (contact.png; a white mark of desktop-ui's refined-hand tool icons on a rounded tile of the app's colour, the suite's appicon style; two candidates per app, src/main.go the generator); the owner picks.
- Delete keeps its accent while Cancel is the default (the owner): no such question here.
- Checked: go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate (owner1120-gate).

## 2026-11-20: goframework R363 adopted
- terminal-ui-widgets 69f182c: Confirm's DefaultButton is the focus and Enter only, PrimaryButton the accent. The TUI's lossy "Save as .<format>?" is `PrimaryButton(0), DefaultButton(1)`: "Save as" keeps its accent, "Keep .xdeck" the default. TestLossySaveOpensOnKeep checks both.
- No "Replace it?" question of this app's own (outside the framework's file pickers): nothing to default to No (the coordinator's ruling).
- Checked: go test -race ./...; vet on linux, windows, darwin, freebsd; pre-try gate, desk and w11 (r363-gate).

## 2026-11-21: goframework R370 (a dialog wears its owner's frame) checked
- Nothing to adopt: this app opens no dialog window without its own title bar. Its Settings, Print and questions are overlays in the window; its file chooser is the system's own (documents, present: `Native`) or the toolkit's as an overlay (sheets: its window's minimum, 640x480, is over the size at which the chooser takes a window of its own). So its w11 smoke gets no owned-dialog step.
- Checked: pre-try gate, desk and w11 (r370-gate) PASS.

## 2026-11-21: the app's icon (the owner's pick: slide)
- Drawn by office-shared's ui/appicon: desktop-ui's tool icon in the refined hand (style's classic set), white on a rounded tile of the app's colour, lit from the top (the suite's appicon style). The GUI sets it as every window's icon at run time (`SetIcon`, window sizes 16 to 128). `go generate ./gui` (gui/icon.go) writes assets/icon/office-present-<size>.png at 16, 22, 24, 32, 48, 64, 96, 128, 256 and 512 (the desktop entry's and packaging's: appkatalog's manifest names them later), and the page's favicon (wui/internal/server/favicon.png, 64 px, embedded; it was a hand-drawn SVG). The TUI has no icon of its own (its window is the terminal's).
- The generator was the scratchpad's office-icons/src; it lives here now, nothing depends on the scratchpad.
- Checked: go test -race ./... (TestIcons/TestIcon; the page servers' favicon tests take the PNG); vet on linux, windows, darwin, freebsd; pre-try gate desk and w11 (icons-gate), the w11 smoke's screen-icon shot shows the taskbar's icon.

## 2026-11-21: goframework R179 (the owner's approval of the faces, 2026-11-21: "Yes, re-record")
- go test -race ./... passes with the host's fonts and with the bundled faces alone (GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0): no golden or test picture fails, so nothing re-recorded (0); nothing refused as a bug.
- Gates: pre-try gate desk and w11 PASS (icons-gate, the same code).
- **w11 not re-run for the icon change:** three tries (icons-gate-present, -present2, -present-w11) failed before the smoke started, "push: Connection timed out during banner exchange" (the w11 VM's SSH, under a machine load of 16 to 28); desk PASS (icons-gate-present2). The first desk failures (icons-gate, icons-gate-present) were steps timing out on a loaded machine (1343 and 2235 s runs against about 450), each a different step.
- **w11 since:** PASS for the icon change (icons-gate-present-w11b, 2026-11-21, once w11 answered again); its screen-icon shot shows the slide icon on the taskbar.

## Start at login, 2026-11-26 (the owner: every daemon)

- `office-presentd install` / `uninstall` added (daemon/install.go, test beside it): system-service-all/manage at user scope (systemd user unit, launchd agent, Run key, cron @reboot), started now unless one answers. `office-presentd --help` lists it. A second office-presentd now ends with 3 (ensure.ExitAnother). Checked: vet linux/windows/darwin/freebsd, `go test -race` of the package; desk offline (systemd user unit written, enabled, active; removed on uninstall), w11 offline (HKCU Run value written, StartupApproved enabled, the daemon started; value gone and the daemon stopped on uninstall).
