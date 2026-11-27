package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"goframework.io/app-plugin/client/ensure"
	disk "goframework.io/vfs-source-disk"
)

// The package's tests start no server: "open" finds one answering.
func init() { startServing = noServer }

// noServer stands in for ensure.Daemon: a server answers already.
func noServer(context.Context, ensure.Options) (ensure.Result, error) { return ensure.Result{}, nil }

// "open" starts the page's server when nothing answers (ensure, at the
// page's address, this program, the sign-in passed on), then opens the
// page; "link" starts nothing; a server that cannot start is the error.
func TestOpenStartsTheServerFirst(t *testing.T) {
	dir := t.TempDir()
	places := disk.Places{Logs: filepath.Join(dir, "logs"), Runtime: filepath.Join(dir, "run")}
	var started []ensure.Options
	startServing = func(_ context.Context, options ensure.Options) (ensure.Result, error) {
		started = append(started, options)
		return ensure.Result{}, nil
	}
	defer func() { startServing = noServer }()
	var opened []string
	openBrowser = func(address string) error { opened = append(opened, address); return nil }
	settings := Config{Listen: "127.0.0.1:1"}
	if err := giveLink("open", places, settings); err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	if len(started) != 1 || started[0].Name != "office-present-wui" || started[0].Address != "tcp://"+settings.Listen ||
		started[0].Program != self || len(started[0].Args) != 0 || started[0].Logs != places.Logs {
		t.Fatalf("started %+v", started)
	}
	if len(opened) != 1 {
		t.Fatalf("opened %q", opened)
	}
	started = nil
	if err := giveLink("link", places, settings); err != nil || len(started) != 0 {
		t.Fatalf("link started %+v, %v", started, err)
	}
	startServing = func(context.Context, ensure.Options) (ensure.Result, error) { return ensure.Result{}, errors.New("no") }
	opened = nil
	if err := giveLink("open", places, settings); err == nil || len(opened) != 0 {
		t.Fatalf("a server that did not start: %v, opened %q", err, opened)
	}
}
