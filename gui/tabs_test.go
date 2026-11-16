package main

import (
	"fmt"
	"testing"

	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/style"
)

// testScale and testPack, when set, start the next window at a scale and
// in a pack (TestRibbonTabsFit); 1 and the harness's own otherwise.
var (
	testScale = float32(1)
	testPack  = ""
)

func pickTheme(def style.ThemeOverride) style.ThemeOverride {
	if testPack != "" {
		return style.ThemeOverride{Pack: testPack}
	}
	return def
}

// ribbonTabsFit fails for a tab narrower than its title as the window's
// look draws it (its tab face, 8 units a side): cut to "Ho…".
func ribbonTabsFit(t *testing.T, win *ui.Window) int {
	t.Helper()
	lk := win.Look()
	n := 0
	var walk func(x *a11y.Node)
	walk = func(x *a11y.Node) {
		if x.Role == a11y.RoleTab {
			n++
			need := style.ControlAdvanceOf(lk, style.RoleTab, x.Name) + 2*style.Dip(lk, 8)
			if x.Bounds.Dx() < need {
				t.Errorf("tab %q is %.0f wide, its title needs %.0f", x.Name, x.Bounds.Dx(), need)
			}
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(win.AccessibleTree())
	return n
}

// TestRibbonTabsFit: the ribbon's tabs show their whole titles in Breeze
// light and other looks, at 1x to 2x (the owner, 2026-11-15: "Ho…",
// "Ins…" at the owner's scale; office-shared's ribbon padded them a
// fixed 8 px).
func TestRibbonTabsFit(t *testing.T) {
	t.Cleanup(func() { testScale, testPack = 1, "" })
	for _, c := range []struct {
		pack  string
		scale float32
	}{{"officexp", 1}, {"officexp", 1.75}, {"officexp", 2}, {"breeze6", 1}, {"breeze6", 1.5}, {"breeze6", 2}, {"fluent", 2}, {"adwaita", 1.75}} {
		testScale, testPack = c.scale, c.pack
		t.Run(fmt.Sprintf("%s-%.2f", c.pack, c.scale), func(t *testing.T) {
			application, app, _ := start(t)
			for i := 0; i < 5; i++ {
				application.PumpOnce()
			}
			win := app.order[0].window
			if n := ribbonTabsFit(t, win); n < 4 {
				t.Fatalf("%d tabs on the accessibility tree", n)
			}
		})
	}
}
