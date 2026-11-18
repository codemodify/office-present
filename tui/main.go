// Command office-present-tui is office-present's terminal UI, on
// goframework's terminal-ui (office-ux.md 5.7): the decks office-presentd
// owns, in a terminal or over SSH, with the same ribbon and commands as
// the desktop UI drawn in cells (F10 or Escape then a letter for key
// tips, Alt+Q to search, Alt+A for Advanced), the slides as an outline
// beside the shown slide's frames and its notes. It presents too (Q13):
// the slides drawn as pictures where the terminal shows them (kitty's
// protocol, sixel, iTerm2's), else their text laid out in cells, titles
// large where kitty sizes text; and a second terminal started with
// --presenter shows the notes, the next slide and the times of the show
// running, through the daemon. It launches into a blank deck (Q6), or
// opens the file given.
//
//	office-present-tui [--open file]
//	office-present-tui --presenter
//	office-present-tui --daemon ws://host:50210/clients
package main

import (
	"context"
	"fmt"
	rtui "github.com/codemodify/office-shared/ui/ribbon/tui"
	"os"
	"path/filepath"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/link"
	"goframework.io/cliflags"
	"goframework.io/terminal"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// Version is office-present-tui's; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "0.0.1"

type flags struct {
	Daemon string `flagName:"daemon" flagDescription:"office-presentd's address: unix://… (its socket in the user's runtime folder by default) or ws://…"`
	Token  string `flagName:"token" flagDescription:"the token office-presentd admits a ws:// renderer by; by default the one in office-presentd.token in the user's runtime folder"`
	// Open is a flag, not an operand: cliflags takes no positional
	// arguments (goframework R144).
	Open string `flagName:"open" flagDescription:"a presentation to open (one; the files' list separator joins more) in place of a blank one"`
	// Presenter joins the show running as its presenter's screen.
	Presenter bool `flagName:"presenter" flagDescription:"Show the presenter's notes, the next slide and the times of the slide show running (start it with F5 in any office-present window)"`
}

func main() {
	width := 0
	if size, err := terminal.SizeOf(os.Stdout); err == nil {
		width = size.Columns
	}
	if err := cliflags.Execute(command, cliflags.HelpWidth(width)); err != nil {
		fmt.Fprintln(os.Stderr, "office-present-tui:", err)
		os.Exit(1)
	}
}

func command() (*cliflags.Command, error) {
	return &cliflags.Command{
		Name:        "office-present-tui",
		Version:     Version, // --version (goframework R105)
		Description: "office-present in a terminal: the presentations office-presentd owns",
		Flags:       &flags{},
		Examples:    []string{"office-present-tui", "office-present-tui --open talk.pptx", "office-present-tui --presenter", "office-present-tui --daemon ws://127.0.0.1:50210/clients"},
		Handler:     func(invocation *cliflags.Invocation) error { return run(invocation.Flags.(*flags)) },
	}, nil
}

func run(given *flags) error {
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
	var files []string
	if given.Open != "" {
		files = filepath.SplitList(given.Open)
	}
	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	app := ui.New(ui.Options{Mouse: ui.MouseAll, Title: "Present"})
	rtui.ApplyTheme(app, ThemeFile()) // Settings › Appearance's pick, if any
	t := newTUIApp(app, files)
	t.presenterOnly = given.Presenter
	t.api = link.Start(ctx, link.Options{
		Address: address, Name: "terminal", Version: Version, Token: token,
		Ensure: given.Daemon == "", // the default address: started when it does not answer (R115)
		State:  func(state deckapi.State) { app.Do(func() { t.showState(state) }) },
		Connected: func(connected bool) {
			if connected {
				app.Do(t.connected)
			}
		},
		Status: func(text string, problem bool) {
			app.Do(func() {
				if problem {
					t.status.SetText(text)
				}
			})
		},
		Failed: func(err error) { app.Do(func() { widgets.Notify(app, says.Error(err), widgets.Failure) }) },
	})
	return app.Run(t.build())
}
