package link

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	client "goframework.io/app-plugin/client"
)

// A renderer says why it waits, and for how long: never "connecting…" for
// ever (R9).
func TestStatusText(t *testing.T) {
	refused := errors.New("dial unix: no such file or directory")
	for _, step := range []struct {
		status  client.Status
		text    string
		problem bool
	}{
		{client.Status{Phase: client.Connecting, Attempt: 1}, "connecting…", false},
		{client.Status{Phase: client.Waiting, Attempt: 1, Err: refused, Retry: 250 * time.Millisecond}, "can't reach the daemon, retrying in 1s", true},
		{client.Status{Phase: client.Connecting, Attempt: 2}, "can't reach the daemon, retrying…", true},
		{client.Status{Phase: client.Waiting, Attempt: 2, Err: refused, Retry: 4 * time.Second}, "can't reach the daemon, retrying in 4s", true},
		{client.Status{Phase: client.Waiting, Attempt: 3, Err: refused, Retry: 4100 * time.Millisecond}, "can't reach the daemon, retrying in 5s", true},
		{client.Status{Phase: client.Connected, Attempt: 3}, "", false},
		{client.Status{Phase: client.Waiting, Err: refused, Retry: time.Second}, "lost the daemon, retrying in 1s", true},
		{client.Status{Phase: client.Closed}, "not connected to the daemon", false},
		{client.Status{Phase: client.Closed, Attempt: 1, Err: refused}, "not connected to the daemon", true},
	} {
		if text, problem := StatusText(step.status); text != step.text || problem != step.problem {
			t.Errorf("%+v: %q %v, want %q %v", step.status, text, problem, step.text, step.problem)
		}
	}
}

// Start tells the status as the client dials a daemon that is not there:
// connecting, then why it waits and how long, again and again.
func TestStartTellsTheStatus(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	told := make(chan string, 64)
	Start(ctx, Options{
		Address: "unix://" + filepath.Join(t.TempDir(), "absent.sock"), Name: "test", Version: "test",
		State:     func(deckapi.State) {},
		Connected: func(bool) {},
		Status: func(text string, problem bool) {
			select {
			case told <- text:
			default:
			}
		},
	})
	var seen []string
	deadline := time.After(5 * time.Second)
	for len(seen) < 3 {
		select {
		case text := <-told:
			seen = append(seen, text)
		case <-deadline:
			t.Fatalf("told only %q", seen)
		}
	}
	if seen[0] != "connecting…" || !strings.HasPrefix(seen[1], "can't reach the daemon, retrying in ") || seen[2] != "can't reach the daemon, retrying…" {
		t.Errorf("told %q", seen)
	}
}
