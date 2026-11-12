package main

// The screens on a real window system (R146), for the desktop VM's round
// only: OFFICE_PRESENT_LIVE_SCREENS=1 with two screens (an Xvfb cut into
// two RandR monitors, or a headless sway with two outputs). The show
// opens its slides on the second screen and the presenter view on the
// first; OFFICE_PRESENT_LIVE_UNPLUG is the command that takes the second
// screen away (the slides come back to the first, one window) and
// OFFICE_PRESENT_LIVE_PLUG the one that brings it back (split again);
// OFFICE_PRESENT_LIVE_SHOT, with {} for a name, takes a picture of the
// whole desktop at each step. Never on a developer's machine: it opens
// windows full screen.

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-shared/ui/commands"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
)

func liveRun(t *testing.T, env, name string) {
	t.Helper()
	command := os.Getenv(env)
	if command == "" {
		return
	}
	command = strings.ReplaceAll(command, "{}", name)
	out, err := exec.Command("sh", "-c", command).CombinedOutput()
	t.Logf("%s %s: %v %s", env, name, err, strings.TrimSpace(string(out)))
}

// settle pumps the loop for a while: the window system answers.
func settle(application *ui.Application, d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); {
		application.PumpOnce()
		time.Sleep(10 * time.Millisecond)
	}
}

func liveWait(t *testing.T, application *ui.Application, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not come true", what)
		}
		application.PumpOnce()
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLiveScreens(t *testing.T) {
	if os.Getenv("OFFICE_PRESENT_LIVE_SCREENS") == "" {
		t.Skip("the desktop VM's round only (OFFICE_PRESENT_LIVE_SCREENS)")
	}
	application, app, _ := startOn(t, false)
	w := app.order[0]
	settle(application, time.Second)
	screens := platform.Screens()
	for _, sc := range screens {
		t.Logf("screen %+v", sc)
	}
	if len(screens) < 2 {
		t.Fatalf("%d screens, want two", len(screens))
	}
	if !app.state.Settings.Presenter {
		if err := w.ui.Registry.Run("slideshow.presenter", commands.ViaButton); err != nil {
			t.Fatal(err)
		}
	}
	w.mirror.Do(deckapi.EditInput{Command: deckapi.CommandNewSlide, Text: "title-content"})
	liveWait(t, application, "the second slide", func() bool { return w.mirror.Editor.Count() == 2 && !w.mirror.Syncing() })
	w.mirror.Editor.Select(0)
	w.mirror.Do(deckapi.EditInput{Command: deckapi.CommandType, Text: "Two screens"})
	w.mirror.Editor.Go(0)
	w.mirror.Editor.Select(0)
	w.mirror.Do(deckapi.EditInput{Command: deckapi.CommandType, Text: "The projector's slide"})
	settle(application, 500*time.Millisecond)
	w.startShow(-1)
	liveWait(t, application, "the show's two windows", func() bool { return w.show != nil && w.show.pWindow != nil })
	sh := w.show
	settle(application, 2*time.Second)
	t.Logf("slides on %q (full screen %v), presenter view on %q (full screen %v)", sh.on, sh.window.WindowState().Fullscreen,
		sh.pOn, sh.pWindow.WindowState().Fullscreen)
	slides, view, _, _ := showPlaces(screens, "", true, false)
	if sh.on != slides.Name || sh.pOn != view.Name || slides.Primary || !view.Primary {
		t.Errorf("slides on %q, presenter view on %q; want %q, %q", sh.on, sh.pOn, slides.Name, view.Name)
	}
	refused := !platform.FrameOf(sh.window.Surface()).FrameCaps().Has(platform.FrameFullscreen)
	if refused {
		t.Logf("the desktop says it cannot put a window full screen (goframework R146 (sway), the owner's question): the windows stay plain on their screens")
	} else if !sh.window.WindowState().Fullscreen || !sh.pWindow.WindowState().Fullscreen {
		t.Errorf("not full screen: slides %v, presenter view %v (a desktop that refuses it: goframework R146 (sway))",
			sh.window.WindowState().Fullscreen, sh.pWindow.WindowState().Fullscreen)
	}
	liveRun(t, "OFFICE_PRESENT_LIVE_SHOT", "1-two-screens")
	sh.pWindow.Press(platform.KeySpace)
	liveWait(t, application, "slide 2", func() bool { return w.running != nil && w.running.Number == 2 })
	settle(application, time.Second)
	liveRun(t, "OFFICE_PRESENT_LIVE_SHOT", "2-slide-2")
	if os.Getenv("OFFICE_PRESENT_LIVE_UNPLUG") != "" {
		liveRun(t, "OFFICE_PRESENT_LIVE_UNPLUG", "")
		liveWait(t, application, "the slides back on one screen", func() bool { return sh.pWindow == nil })
		settle(application, 2*time.Second)
		t.Logf("after the unplug: slides on %q (full screen %v), screens %+v", sh.on, sh.window.WindowState().Fullscreen, platform.Screens())
		if sh.on != platform.Screens()[0].Name {
			t.Errorf("the slides are on %q, want %q", sh.on, platform.Screens()[0].Name)
		}
		liveRun(t, "OFFICE_PRESENT_LIVE_SHOT", "3-unplugged")
	}
	if os.Getenv("OFFICE_PRESENT_LIVE_PLUG") != "" {
		liveRun(t, "OFFICE_PRESENT_LIVE_PLUG", "")
		liveWait(t, application, "the show split again", func() bool { return len(platform.Screens()) >= 2 && sh.pWindow != nil })
		settle(application, 2*time.Second)
		t.Logf("plugged again: slides on %q, presenter view on %q", sh.on, sh.pOn)
		liveRun(t, "OFFICE_PRESENT_LIVE_SHOT", "4-plugged")
	}
	w.present(deckapi.ShowEnd)
	liveWait(t, application, "the show ended", func() bool { return w.show == nil })
}
