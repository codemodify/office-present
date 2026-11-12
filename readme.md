# office-present

Presentations, the suite's alternative to PowerPoint: write slides on
layouts and themes, place text boxes, pictures and shapes, add speaker
notes, transitions and builds, present with a presenter view, open and
save PowerPoint (.pptx) and OpenDocument (.odp) files, export PDF
(slides, handouts, notes pages) and pictures (PNG, SVG). Its own format,
.xdeck, is a zip of readable text files (office-shared's native family:
slides in a Djot dialect, layouts and themes in a CSS subset).

| program | what |
|---|---|
| `office-presentd` | the daemon: it owns the open decks, their undo history, recovery copies, files and slide shows; it converts files on the command line |

See handover.md for the layout of the code, the checks and where it
stands. Standard library, goframework and office-shared only.
