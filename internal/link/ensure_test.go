package link

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"goframework.io/app-plugin/client/ensure"
)

// With Ensure, a renderer starts office-presentd first (here a stand-in
// for ensure.Daemon: no daemon of the user's is started) and says so; when
// it cannot be, the display keeps why, short, while the client dials, the
// whole sentence goes to Failed, and the start is tried again (R115).
func TestEnsureSaysWhy(t *testing.T) {
	var calls atomic.Int32
	address := "unix://" + filepath.Join(t.TempDir(), "absent.sock")
	ensureDaemon = func(ctx context.Context, options ensure.Options) (ensure.Result, error) {
		calls.Add(1)
		if options.Name != "office-presentd" || options.Address != address || options.Service == nil {
			t.Errorf("ensure's options: %+v", options)
		}
		options.Starting(ensure.Program)
		return ensure.Result{}, &ensure.Error{Name: options.Name, Err: ensure.ErrNotFound, Text: "office-presentd not found next to this program or on PATH"}
	}
	ensureAgain = 100 * time.Millisecond
	defer func() { ensureDaemon, ensureAgain = ensure.Daemon, 30*time.Second }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	told := make(chan string, 256)
	failed := make(chan error, 16)
	Start(ctx, Options{
		Address: address, Name: "test", Version: "test", Ensure: true,
		State:     func(deckapi.State) {},
		Connected: func(bool) {},
		Status: func(text string, problem bool) {
			select {
			case told <- fmt.Sprint(text, " ", problem):
			default:
			}
		},
		Failed: func(err error) {
			select {
			case failed <- err:
			default:
			}
		},
	})
	want := []string{"starting office-presentd… false", "office-presentd not found true"}
	var seen []string
	deadline := time.After(10 * time.Second)
	for len(seen) < 6 {
		select {
		case text := <-told:
			seen = append(seen, text)
		case <-deadline:
			t.Fatalf("told %q", seen)
		}
	}
	if seen[0] != want[0] || seen[1] != want[1] {
		t.Fatalf("told %q, want %q first", seen, want)
	}
	for _, text := range seen[1:] { // the dialling's words never replace why
		if text != want[0] && text != want[1] {
			t.Fatalf("told %q", seen)
		}
	}
	select {
	case err := <-failed:
		if !errors.Is(err, ensure.ErrNotFound) || !strings.Contains(err.Error(), "next to this program or on PATH") {
			t.Fatalf("%v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Failed not told")
	}
	for deadline := time.Now().Add(10 * time.Second); calls.Load() < 2; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not tried again")
		}
	}
}

// Without Ensure (an address given), nothing is started.
func TestNoEnsureStartsNothing(t *testing.T) {
	ensureDaemon = func(context.Context, ensure.Options) (ensure.Result, error) {
		t.Error("ensure called")
		return ensure.Result{}, nil
	}
	defer func() { ensureDaemon = ensure.Daemon }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	Start(ctx, Options{
		Address: "unix://" + filepath.Join(t.TempDir(), "absent.sock"), Name: "test", Version: "test",
		State: func(deckapi.State) {}, Connected: func(bool) {}, Status: func(string, bool) {},
	})
	time.Sleep(300 * time.Millisecond)
}

func TestStartProblem(t *testing.T) {
	for err, want := range map[error]string{
		ensure.ErrNotFound:      "office-presentd not found",
		ensure.ErrEnded:         "office-presentd failed to start",
		ensure.ErrTimeout:       "office-presentd did not start",
		errors.New("no folder"): "can't start office-presentd",
	} {
		if got := StartProblem(&ensure.Error{Err: err}); got != want || len(got) > 34 {
			t.Errorf("%v: %q, want %q (34 cells at most)", err, got, want)
		}
	}
}
