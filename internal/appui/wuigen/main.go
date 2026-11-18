// Command wuigen writes the web UI's commands (wui/web/src/commands.ts)
// from the command registry and the ribbon the Go UIs draw (appui's
// WUICommands). A development tool (go generate), never part of a release:
//
//	go generate ./internal/appui
package main

import (
	"fmt"
	"os"

	"github.com/codemodify/office-present/internal/appui"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: wuigen <commands.ts>")
		os.Exit(2)
	}
	text, err := appui.WUICommands()
	if err == nil {
		err = os.WriteFile(os.Args[1], []byte(text), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wuigen:", err)
		os.Exit(1)
	}
}
