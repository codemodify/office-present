# office-present

Presentations, the suite's alternative to PowerPoint: write slides on
layouts and themes, place text boxes, pictures and shapes, add speaker
notes, transitions and builds, present with a presenter view, open and
save PowerPoint (.pptx) and OpenDocument (.odp) files, export PDF
(slides, handouts, notes pages) and pictures (PNG, SVG). Its own format,
.xdeck, is a zip of readable text files (office-shared's native family:
slides in a Djot dialect, layouts and themes in a CSS subset), so a deck
diffs and merges like source.

It is one program per role, as every suite app:

| program | what |
|---|---|
| `office-presentd` | the daemon: it owns the open decks, their undo history, recovery copies, files and slide shows; it converts files on the command line |
| `office-present-gui` | the window (goframework's desktop-ui): ribbon, File backstage, thumbnails, slide canvas, notes; the show full screen with a presenter view |
| `office-present-tui` | the terminal (terminal-ui): the same ribbon and commands, the slides as an outline and frames; it presents too, pictures where the terminal draws them (kitty, sixel), text otherwise |
| `office-present-wui` | the web page, served on the loopback interface (sign-in off by default, a launch link when on: below); the show full screen and a presenter page that works as a phone remote |

Every UI shows the same decks: an edit made in one shows in the others,
undo works across them, and a slide show started in one is followed by
all (a second window, a second terminal with `office-present-tui
--presenter`, a browser).

First steps for people using it: [`guide.md`](guide.md).

## The web UI's sign-in

**Sign-in is off by default**: `office-present-wui open` opens
`http://127.0.0.1:50211/` (`office-present-wui link` prints it), and every user
account on this machine can reach the page, and through it the open
files. The web UI still answers only to its own names and passes on only
its own page's connection, so other sites' pages are kept out either way.
Turn sign-in on where the machine's other accounts are not trusted (a
shared machine): `"signIn": true` in
`~/.config/office-present/office-present-wui.json` (or `OFFICE_PRESENT_WUI_SIGNIN=true`, or
`office-present-wui --sign-in`). The page is then for the person given a launch
link: printed when the web UI starts on a terminal, a new one from
`office-present-wui link` or opened by `office-present-wui open` (give them `--sign-in` too
when the setting is not in the file). A link is good once, for ten
minutes; the browser exchanges it for a session cookie
(`office-present-wui-<port>`, HttpOnly, SameSite=Strict).

## Using it

- `office-presentd install` makes the daemon start at every login, as your user
  service (and now); `office-presentd uninstall` undoes it.
- Each UI starts the daemon when it is not running, and launches into a
  blank deck (File > New has six themes: Plain, Harbour, Paper, Slate,
  Meadow, Ember; Design > Themes changes a deck's).
- **Basic** shows a simple ribbon; **Advanced** (Ctrl+Alt+A) adds
  Transitions and Animations and every tool, remembered across runs, with
  an optional classic menu bar. Alt+Q searches every command; Alt+F opens
  the File menu; Alt or F10 shows key tips (F10 in a terminal).
- The terminal and the page take the window's keys alone. A terminal
  without the kitty keyboard protocol can't send some (Ctrl+M, Ctrl+I,
  Ctrl+H, Ctrl with a digit or a mark, Ctrl+Shift with a letter): there
  they work on Alt with the same key (Alt+M adds a slide). A browser
  keeps a few (Ctrl+N, Ctrl+W, Ctrl+Tab): the page's buttons do those. In
  the terminal Ctrl+W closes the deck, the last one ending the program.
- Ctrl+M adds a slide, Ctrl+D duplicates it; Tab walks a slide's shapes,
  Enter (or typing) edits one's text, Escape leaves it; arrows nudge a
  box, Ctrl+Up and Ctrl+Down move a slide.
- F5 presents from the beginning, Shift+F5 from the current slide:
  Space, Enter or the arrows go on, Backspace goes back, a number then
  Enter jumps, B and W blank the screen, P pauses the timer, Escape ends.
- In the terminal, Ctrl+Q quits and Ctrl+C copies.
- Ctrl+S saves a file in its own format (a .pptx stays a .pptx); a bar
  says once what such a file holds that can't be written back exactly.
  AutoSave is off; a recovery copy of unsaved changes is always kept and
  offered after a crash.
- Converting without opening:

```
office-presentd convert talk.pptx talk.pdf
office-presentd convert --handouts 3 talk.odp handouts.pdf
office-presentd convert --to png --out slides/ a.pptx b.odp
```

Formats: .xdeck, .pptx, .odp opened and saved; PDF, PNG and SVG
exported. PowerPoint 97-2003 (.ppt, .pps, .pot) and Keynote (.key) open
read only, as imported: Save asks for a name and another format, the
original is never written over. An encrypted .ppt or .odp asks for its
password (every UI); it opens unsaved (Save asks for a name: what is
saved has no password) and keeps no recovery copy. A .pptx protected by
Office's encryption is not opened yet: the app says so.

## Building

Against the local goframework workspace and office-shared (go.work, from
goframework.io's `tools/app-workspace.py` plus `go work use
../office-shared`), offline:

```
GOPROXY=off go build -o bin/office-presentd ./daemon
GOPROXY=off go build -o bin/office-present-gui ./gui
GOPROXY=off go build -o bin/office-present-tui ./tui
GOPROXY=off go build -o bin/office-present-wui ./wui
```

See handover.md for the checks, the layout of the code and where it
stands. Standard library, goframework and office-shared only.

The app's icon (the owner's pick, 2026-11-21) is in assets/icon at every size; `go generate ./gui` draws it again.
