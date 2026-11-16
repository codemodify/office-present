package main

import "goframework.io/desktop-ui/style"

// The ribbon shows its buttons as icons alone (the owner, 2026-11-15, as
// office-documents': the words the tooltip and the name read aloud;
// office-shared's Ribbon.IconsOnly). Where the framework's set has no
// mark (app-requests R231), the closest mark the toolkit draws in every
// set stands in, or a short glyph label; a command in neither list keeps
// its words. Only the GUI's registry is touched.

// standInIcons are the marks, by command: the framework's own (R281,
// R282) unless the comment says the mark stands in.
var standInIcons = map[string]style.ToolIcon{
	"home.duplicate":        style.IconDuplicate,
	"home.deleteslide":      style.IconTrash, // stands in: delete slide
	"home.section":          style.IconTag,   // stands in: a section
	"arrange.front":         style.IconBringToFront,
	"arrange.forward":       style.IconBringForward,
	"arrange.back":          style.IconSendToBack,
	"arrange.backward":      style.IconSendBackward,
	"format.fill":           style.IconFill, // shape fill (R281)
	"format.outline":        style.IconPen,  // stands in: shape outline
	"format.weight":         style.IconRows, // stands in: outline weight
	"insert.link":           style.IconLink,
	"table.insertrow":       style.IconTableRowBelow,
	"table.insertrowabove":  style.IconTableRowAbove,
	"table.insertcolumn":    style.IconTableColumnRight,
	"table.deleterow":       style.IconTableDeleteRow,
	"transitions.applyall":  style.IconCheck,      // stands in: apply to all
	"slideshow.fromcurrent": style.IconArrowRight, // stands in: from the current slide
	"slideshow.setup":       style.IconSettings,   // stands in: set up the show
	"slideshow.presenter":   style.IconPresenter,
	"slideshow.hide":        style.IconEyeOff,
	"view.normal":           style.IconLayout, // stands in: normal view
	"view.sorter":           style.IconCards,  // stands in: slide sorter
	"view.switchwindows":    style.IconWindows,
	"view.menubar":          style.IconMenu, // stands in: the classic menu bar
}

// standInGlyphs are short labels where no mark comes close.
var standInGlyphs = map[string]string{
	"design.size16x9": "16:9",
	"design.size4x3":  "4:3",
}
