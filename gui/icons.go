package main

import "goframework.io/desktop-ui/style"

// The ribbon shows its buttons as icons alone (the owner, 2026-11-15, as
// office-documents': the words the tooltip and the name read aloud;
// office-shared's Ribbon.IconsOnly). Where the framework's set has no
// mark (app-requests R231), the closest mark the toolkit draws in every
// set stands in, or a short glyph label; a command in neither list keeps
// its words. Only the GUI's registry is touched.

// standInIcons are the closest marks, by command.
var standInIcons = map[string]style.ToolIcon{
	"home.duplicate":        style.IconPlus,       // duplicate slide
	"home.deleteslide":      style.IconTrash,      // delete slide
	"home.section":          style.IconTag,        // a section
	"arrange.front":         style.IconArrowUp,    // bring to front
	"arrange.back":          style.IconArrowDown,  // send to back
	"format.fill":           style.IconFill,       // shape fill (R281)
	"format.outline":        style.IconPen,        // shape outline
	"format.weight":         style.IconRows,       // outline weight
	"insert.link":           style.IconAttach,     // a link (its stem draws only in file sets)
	"table.insertrow":       style.IconArrowDown,  // insert a row below
	"table.insertrowabove":  style.IconArrowUp,    // insert a row above
	"table.insertcolumn":    style.IconArrowRight, // insert a column right
	"table.deleterow":       style.IconTrash,      // delete a row
	"transitions.applyall":  style.IconCheck,      // apply to all
	"slideshow.fromcurrent": style.IconArrowRight, // from the current slide
	"slideshow.setup":       style.IconSettings,   // set up the show
	"slideshow.presenter":   style.IconUser,       // presenter view
	"slideshow.hide":        style.IconEye,        // hide the slide
	"view.normal":           style.IconLayout,     // normal view
	"view.sorter":           style.IconCards,      // slide sorter
	"view.switchwindows":    style.IconColumns,    // switch presentations
	"view.menubar":          style.IconMenu,       // the classic menu bar
}

// standInGlyphs are short labels where no mark comes close.
var standInGlyphs = map[string]string{
	"design.size16x9": "16:9",
	"design.size4x3":  "4:3",
}
