package main

import (
	"fmt"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
)

// setupPrompt is Slide Show > Set Up Slide Show (5.2, 5.4): the screen
// the slides go on (Automatic, or one of desktop-ui's screens by name,
// R146) and the presenter view on another screen; remembered in the
// daemon's settings.
type setupPrompt struct {
	overlay *widgets.Overlay
	choices *widgets.RadioGroup
	names   []string // by choice: "" automatic, else a screen's name
	view    *widgets.Checkbox
}

// screenLabel names a screen for the picker: its name, its size, the
// main one said.
func screenLabel(sc platform.Screen) string {
	label := fmt.Sprintf("%s (%d × %d)", sc.Name, sc.Rect.W, sc.Rect.H)
	if sc.Primary {
		label += ", the main screen"
	}
	return label
}

// setUpShow shows the dialog over the window.
func (thisRef *deckWindow) setUpShow() *setupPrompt {
	settings := thisRef.app.state.Settings
	screens := platform.Screens()
	p := &setupPrompt{}
	auto := "Automatic: a screen other than the main one"
	if slides, _, ok, _ := showPlaces(screens, "", false, false); ok {
		auto += " (now " + slides.Name + ")"
	}
	labels := []string{auto}
	p.names = []string{""}
	selected := 0
	for _, sc := range screens {
		if sc.Name == settings.ShowScreen {
			selected = len(labels)
		}
		labels = append(labels, screenLabel(sc))
		p.names = append(p.names, sc.Name)
	}
	if settings.ShowScreen != "" && selected == 0 { // remembered, not plugged in now
		selected = len(labels)
		labels = append(labels, settings.ShowScreen+" (not connected: automatic until it is)")
		p.names = append(p.names, settings.ShowScreen)
	}
	p.choices = widgets.NewRadioGroup(labels, selected, nil)
	p.view = widgets.NewCheckbox("Presenter view on another screen (the notes, the next slide, the timer)", settings.Presenter, nil)
	note := "With one screen the presenter view is a switch in the show (V or Alt+F5)."
	if len(screens) > 1 {
		note = "V or Alt+F5 during the show swaps the two screens."
	}
	hint := widgets.NewLabel(note)
	hint.Wrap = true
	dismiss := func() { widget.DismissOverlay(p.overlay); thisRef.setup = nil }
	ok := widgets.NewButton("OK", func() {
		s := thisRef.app.state.Settings
		s.ShowScreen = p.names[p.choices.Selected()]
		s.Presenter = p.view.Checked
		thisRef.app.setSettings(s)
		dismiss()
		if thisRef.show != nil {
			thisRef.show.arrange()
			thisRef.show.invalidate()
		}
		thisRef.refresh()
	})
	ok.Primary = true
	body := widgets.NewColumn(widgets.NewLabel("Show the slides on:"), p.choices, p.view, hint).WithGap(8)
	card := widgets.NewPanel("Set Up Slide Show", widgets.DialogContent(body, ok, widgets.NewButton("Cancel", dismiss)))
	card.Window = true
	card.Raised = true
	card.OnClose = dismiss
	p.overlay = widgets.NewOverlay(card)
	p.overlay.Modal = true
	p.overlay.MinCardW = 460
	p.overlay.OnClose = dismiss
	p.overlay.InitialFocus = p.choices.Buttons()[selected]
	widget.ShowOverlay(thisRef.shell, p.overlay)
	thisRef.setup = p
	return p
}
