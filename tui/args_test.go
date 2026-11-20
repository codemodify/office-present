package main

import (
	"strings"
	"testing"

	"goframework.io/cliflags"
)

// TestFilesAreArguments: the files to open are the program's arguments, as
// a desktop entry's Exec "... %F" gives them (goframework R144): several,
// flags between them, after -- even one that starts with a dash; --open is
// gone; the help names them.
func TestFilesAreArguments(t *testing.T) {
	invocation, err := cliflags.Parse(command, []string{"/tmp/a b.x", "--daemon", "ws://127.0.0.1:1/clients", "/tmp/c.x", "--", "-d.x"})
	if err != nil {
		t.Fatal(err)
	}
	given := invocation.Flags.(*flags)
	if strings.Join(given.Files, "|") != "/tmp/a b.x|/tmp/c.x|-d.x" || given.Daemon != "ws://127.0.0.1:1/clients" {
		t.Errorf("files %q, daemon %q", given.Files, given.Daemon)
	}
	if invocation, err = cliflags.Parse(command, nil); err != nil || len(invocation.Flags.(*flags).Files) != 0 {
		t.Errorf("no file: %v", err)
	}
	if _, err := cliflags.Parse(command, []string{"--open", "/tmp/a.x"}); err == nil {
		t.Error("--open still taken")
	}
	invocation, err = cliflags.Parse(command, []string{"help"})
	if err != nil {
		t.Fatal(err)
	}
	var help strings.Builder
	if err := invocation.WriteHelp(&help, 100); err != nil {
		t.Fatal(err)
	}
	if text := help.String(); !strings.Contains(text, "[<file>...]") || !strings.Contains(text, "Arguments") || strings.Contains(text, "--open") {
		t.Errorf("help:\n%s", text)
	}
}
