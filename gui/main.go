// Command office-present-gui is office-present's desktop UI, on
// goframework's desktop-ui: the decks office-presentd owns, a window each,
// in PowerPoint's shape (office-ux.md 5): the ribbon (Basic and Advanced,
// Ctrl+Alt+A, remembered; a classic menu bar as an option in Advanced),
// the title bar's New, Open, Save (held: Save As), Export, Print and
// Settings and the Advanced switch (the owner, 2026-11-15: no File
// backstage), the ribbon's File menu (Alt+F), the command search (Alt+Q),
// key tips (Alt, F10), the thumbnails, the slide canvas and the notes, the
// status bar, the compatibility bar for files in a foreign format; slide
// shows full screen, with a presenter view (one window: desktop-ui does
// not list the screens yet, goframework R146). It launches into a blank
// deck (Q6), or opens the files given.
//
//	office-present-gui [file...]            the daemon on this machine
//	office-present-gui --daemon ws://host:50210/clients
//	office-present-gui --headless [file...] paint the window into office-present-gui.png and exit
package main

import (
	"context"
	"fmt"
	officeicon "github.com/codemodify/office-shared/ui/appicon"
	"os"
	"path/filepath"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/link"
	"github.com/codemodify/office-shared/ui/look/light"
	"goframework.io/cliflags"
	ui "goframework.io/desktop-ui"
	_ "goframework.io/desktop-ui-platform-all"
	// every framework theme in Settings › Appearance (the owner,
	// 2026-11-15); Breeze light stays the default
	_ "goframework.io/desktop-ui-themes-all"
	"goframework.io/desktop-ui/style"
	"goframework.io/terminal"
	disk "goframework.io/vfs-source-disk"
)

// Version is office-present-gui's; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "dev" // the release's date (yyyy.mm.dd), set by build-all.sh's VERSION

type flags struct {
	Daemon   string `flagName:"daemon" flagDescription:"office-presentd's address: unix://… (its socket in the user's runtime folder by default) or ws://…"`
	Token    string `flagName:"token" flagDescription:"the token office-presentd admits a ws:// renderer by; by default the one in office-presentd.token in the user's runtime folder"`
	Headless bool   `flagName:"headless" flagDescription:"Paint the window offscreen, write office-present-gui.png into the current folder and exit"`
	// Files are the presentations to open, the arguments (goframework
	// R144; a desktop entry's Exec says %F).
	Files []string `argName:"file" flagDescription:"the presentations to open in place of a blank one"`
}

func main() {
	style.UseToolIcons() // its bars, menus and buttons draw the toolkit's tool icons
	width := 0
	if size, err := terminal.SizeOf(os.Stdout); err == nil {
		width = size.Columns
	}
	if err := cliflags.Execute(command, cliflags.HelpWidth(width)); err != nil {
		fmt.Fprintln(os.Stderr, "office-present-gui:", err)
		os.Exit(1)
	}
}

func command() (*cliflags.Command, error) {
	return &cliflags.Command{
		Name:        "office-present-gui",
		Version:     Version, // --version (goframework R105)
		Description: "office-present in a window: the presentations office-presentd owns",
		Flags:       &flags{},
		Examples:    []string{"office-present-gui", "office-present-gui talk.pptx", "office-present-gui --headless"},
		Handler: func(invocation *cliflags.Invocation) error {
			given := invocation.Flags.(*flags)
			return run(given, given.Files)
		},
	}, nil
}

func run(given *flags, files []string) error {
	address := given.Daemon
	if address == "" {
		var err error
		if address, err = link.DefaultAddress(); err != nil {
			return err
		}
	}
	token, err := link.Token(address, given.Token)
	if err != nil {
		return err
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()

	// The look: Breeze light until a theme is picked in Settings ›
	// Appearance (the owner, 2026-11-15), kept in a file of this program's
	// own (goframework R218); look.json is never written.
	themeFile := ThemeFile()
	application := ui.New(ui.Options{Headless: given.Headless, AppID: "net.codemodify.office-present", Theme: light.StartThemeAs(themeFile, style.AccentSlides), WatchLook: true})
	// no window-menu button in the caption desktop-ui draws (the owner's,
	// as in comms-chat-lan and office-documents)
	application.SetHideWindowMenu(true)
	// the app's icon, the owner's pick (2026-11-21): every window's, at
	// the sizes a desktop asks for
	application.SetIcon(officeicon.Present.Images()...)
	first, err := application.NewWindow(windowOptions(given.Headless))
	if err != nil {
		return err
	}
	app := newGUIApp(application, first, files, given.Headless)
	app.themeFile = themeFile
	app.api = link.Start(ctx, link.Options{
		Address: address, Name: "desktop", Version: Version, Token: token,
		Ensure: given.Daemon == "", // the default address: started when it does not answer (R115)
		State:  func(state deckapi.State) { application.Post(func() { app.show(state) }) },
		Connected: func(connected bool) {
			if connected {
				application.Post(app.connected)
			}
		},
		Status: func(text string, problem bool) {
			application.Post(func() {
				if problem && len(app.order) > 0 {
					app.order[0].status.Set(0, text)
				}
			})
		},
		Failed: func(err error) { application.Post(func() { app.toast(err.Error()) }) },
	})

	if given.Headless {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && !(len(app.order) > 0 && app.order[0].mirror.Ready()) {
			application.PumpOnce()
			time.Sleep(20 * time.Millisecond)
		}
		for i := 0; i < 20; i++ {
			application.PumpOnce()
			time.Sleep(10 * time.Millisecond)
		}
		if err := first.WritePNG("office-present-gui.png"); err != nil {
			return err
		}
		fmt.Println("wrote office-present-gui.png")
		return nil
	}
	return application.Run()
}

// themeFileName is the window's own theme, in the app's settings folder.
const themeFileName = "office-present-gui-theme.json"

// ThemeFile is where the window keeps the theme picked in Settings ›
// Appearance: ~/.config/office-present/office-present-gui-theme.json on
// Linux; "" where the folder is unknown (light, nothing kept).
func ThemeFile() string {
	places, err := disk.UserPlaces("office-present")
	if err != nil {
		return ""
	}
	return filepath.Join(places.Config, themeFileName)
}
