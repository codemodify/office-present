# office-present: first steps

Presentations: write slides on layouts and themes, place text boxes,
pictures and shapes, add speaker notes, and present with a presenter
view. It opens and saves PowerPoint (.pptx) and OpenDocument (.odp)
files and exports PDF and pictures. Its own format, .xdeck, is a zip of
readable text files. The same decks show in a window, a terminal and a
browser at once: an edit made in one shows in the others, undo works
across them, and a slide show started in one is followed by all.

## starting it

- **In a window:** pick **Present** in your desktop's menu, or run
  `office-present-gui`.
- **In a terminal** (or over SSH): pick **Present (terminal)** in the
  menu, or run `office-present-tui`. `Ctrl+Q` or `Alt+X` quits it.
  `office-present-tui --presenter` in a second terminal is a presenter
  view of the show running: notes, the next slide, the clock.
- **In a browser:** run `office-present-wui &`, then
  `office-present-wui open`, which opens `http://127.0.0.1:50211/`.

Behind them runs `office-presentd`, the daemon: it holds the open decks,
their undo history, recovery copies and slide shows, and a UI starts it
when it is not running.
To have it start at every login: `office-presentd install`
(`office-presentd uninstall` undoes it).

## first things to do

1. **Pick a theme.** Each UI opens on a blank deck. File > New has six
   themes (Plain, Harbour, Paper, Slate, Meadow, Ember); Design > Themes
   changes the deck's.
2. **Add slides.** `Ctrl+M` adds a slide, `Ctrl+D` duplicates the one
   shown; `Ctrl+Up` and `Ctrl+Down` move it.
3. **Write on a slide.** `Tab` walks the slide's shapes; `Enter` (or just
   typing) edits a shape's text, `Escape` leaves it. The arrows nudge a
   selected box.
4. **Present.** `F5` from the beginning, `Shift+F5` from the slide shown.
   `Escape` ends the show.
5. **Save.** `Ctrl+S` saves in the file's own format (a .pptx stays a
   .pptx); `F12` is Save As.

`Alt+Q` searches every command by name. **Advanced** (`Ctrl+Alt+A`) adds
Transitions, Animations and every tool to the ribbon, and is remembered.
AutoSave is off, but a recovery copy of unsaved changes is always kept,
and offered after a crash.

## where your data lives

Your decks are wherever you save them. Recovery copies are kept in
`~/.data/office-present/recovery`, the settings in
`~/.data/office-present/settings.json` and `~/.config/office-present/`.

## keys

The same keys in the window, the terminal and the browser.

| Key | Does |
| --- | --- |
| `Ctrl+N` `Ctrl+O` `Ctrl+S` | new, open, save |
| `F12` | save as |
| `Ctrl+P` | print |
| `Ctrl+W` | close the deck |
| `Ctrl+Z` | undo |
| `Ctrl+Y` or `Ctrl+Shift+Z` | redo |
| `Ctrl+X` `Ctrl+C` `Ctrl+V` | cut, copy, paste |
| `Ctrl+M` | new slide |
| `Ctrl+D` | duplicate the slide |
| `Ctrl+Up` `Ctrl+Down` | move the slide up, down |
| `Tab` | the next shape on the slide |
| `Enter` `Escape` | edit a shape's text, leave it |
| arrows | nudge the selected box |
| `Ctrl+]` `Ctrl+[` | bring forward, send backward |
| `Ctrl+Shift+]` `Ctrl+Shift+[` | bring to front, send to back |
| `Ctrl+B` `Ctrl+I` `Ctrl+U` | bold, italic, underline |
| `Ctrl+Alt+S` | strikethrough |
| `Ctrl+=` `Ctrl+Shift+=` | subscript, superscript |
| `Ctrl+L` `Ctrl+E` `Ctrl+R` `Ctrl+J` | align left, center, align right, justify |
| `Ctrl+Shift+L` | bullets |
| `Ctrl+K` | insert a link |
| `F5` `Shift+F5` | present from the beginning, from the slide shown |
| `Ctrl+Tab` or `Ctrl+F6` | next presentation |
| `Ctrl+Shift+Tab` or `Ctrl+Shift+F6` | previous presentation |
| `Alt+Q` | search the commands |
| `Alt+F` | the File menu |
| `Ctrl+Alt+A` | Advanced on or off |
| `Ctrl+F1` | collapse the ribbon |
| `F10` | key tips on the ribbon |
| `Ctrl+Q` or `Alt+X` | quit (the terminal UI) |

During a slide show:

| Key | Does |
| --- | --- |
| `Space`, `Enter`, `N`, `Right`, `Down`, `Page Down` | the next slide |
| `Backspace`, `Left`, `Up`, `Page Up` | the slide before |
| a number, then `Enter` | go to that slide |
| `Home` `End` | the first slide, the last |
| `B` or `.` | a black screen |
| `W` or `,` | a white screen |
| `P` | pause or resume the timer |
| `R` | restart the timer |
| `V` or `Alt+F5` | presenter view on or off (the window, the browser) |
| `+` `-` | larger, smaller notes in the presenter view (the window, the browser) |
| `Escape` | end the show |

A browser keeps a few keys for itself (`Ctrl+N`, `Ctrl+W`, `Ctrl+Tab`):
use the page's buttons for those. A terminal without the kitty keyboard
protocol cannot send some keys (`Ctrl+M`, `Ctrl+I`, `Ctrl+H`, `Ctrl`
with a digit or a mark, `Ctrl+Shift` with a letter): there they work on
`Alt` with the same key (`Alt+M` adds a slide).

## converting without opening

```
office-presentd convert talk.pptx talk.pdf
office-presentd convert --handouts 3 talk.odp handouts.pdf
office-presentd convert --to png --out slides/ a.pptx b.odp
```

## help

- `office-present-gui --help` and `office-present-tui --help` print
  their options.
- [`readme.md`](readme.md) explains the formats and settings in full.
- The source: https://github.com/codemodify/office-present
