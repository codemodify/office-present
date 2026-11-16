package main

import "goframework.io/desktop-ui/style"

// The ribbon shows its buttons as icons alone (the owner, 2026-11-15, as
// office-documents': the words the tooltip and the name read aloud;
// office-shared's Ribbon.IconsOnly). Every mark is the framework's own
// (R281, R282, desktop-ui cfd1684); the slide sizes keep their glyph
// labels; a command in neither list keeps its words. Only the GUI's
// registry is touched.

// standInIcons are the marks, by command (the framework's own).
var standInIcons = map[string]style.ToolIcon{
	"home.duplicate":        style.IconDuplicate,
	"home.deleteslide":      style.IconSlideDelete,
	"home.section":          style.IconSection,
	"arrange.front":         style.IconBringToFront,
	"arrange.forward":       style.IconBringForward,
	"arrange.back":          style.IconSendToBack,
	"arrange.backward":      style.IconSendBackward,
	"format.fill":           style.IconFill,
	"format.outline":        style.IconShapeOutline,
	"format.weight":         style.IconOutlineWeight,
	"insert.link":           style.IconLink,
	"table.insertrow":       style.IconTableRowBelow,
	"table.insertrowabove":  style.IconTableRowAbove,
	"table.insertcolumn":    style.IconTableColumnRight,
	"table.deleterow":       style.IconTableDeleteRow,
	"transitions.applyall":  style.IconApplyAll,
	"slideshow.fromcurrent": style.IconPlayFromCurrent,
	"slideshow.setup":       style.IconShowSetup,
	"slideshow.presenter":   style.IconPresenter,
	"slideshow.hide":        style.IconEyeOff,
	"view.normal":           style.IconNormalView,
	"view.sorter":           style.IconSlideSorter,
	"view.switchwindows":    style.IconWindows,
	"view.menubar":          style.IconMenuBar,
}

// standInGlyphs are short labels where no mark comes close.
var standInGlyphs = map[string]string{
	"design.size16x9": "16:9",
	"design.size4x3":  "4:3",
}
