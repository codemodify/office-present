// Package link is the Go renderers' connection to office-presentd: the
// presentations API, callable at once, and the daemon's state as it
// changes, whether the daemon is up yet or comes and goes.
package link

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/codemodify/office-present/deckapi"
	client "goframework.io/app-plugin/client"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-plugin/client/ensure/userservice"
	"goframework.io/app-spec/protocol/transport"
	disk "goframework.io/vfs-source-disk"

	// ws:// addresses too: --daemon ws://host:50110/clients
	_ "goframework.io/app-spec/protocol/transport/websocket"
)

// DefaultAddress is where the daemon listens on this machine by default.
func DefaultAddress() (string, error) {
	places, err := disk.UserPlaces("office-present")
	if err != nil {
		return "", err
	}
	// the daemon's rule (its SocketAddress): a folder where the socket's
	// whole path fits (vfs-source-disk's SocketFolder, R411)
	folder, err := disk.SocketFolder(places.Runtime, len(deckapi.SocketName))
	if err != nil {
		return "", err
	}
	return "unix://" + filepath.ToSlash(filepath.Join(folder, deckapi.SocketName)), nil
}

// Daemon is the daemon's program, which a renderer starts when it does not
// answer at the default address (Options.Ensure).
const Daemon = "office-presentd"

// Token is the token to present to the daemon at address: given, when
// one is; none for its socket, which only the user reaches and which
// admits the user's programs without one (a token there is checked, and a
// wrong one refused); for a ws:// or wss:// address, the one in
// office-presentd.token in the user's runtime folder, which the daemon
// admits (made when missing: the renderer may start first).
func Token(address, given string) (string, error) {
	if given != "" || !strings.HasPrefix(address, "ws://") && !strings.HasPrefix(address, "wss://") {
		return given, nil
	}
	places, err := disk.UserPlaces("office-present")
	if err != nil {
		return "", err
	}
	return transport.TokenFile(filepath.Join(places.Runtime, deckapi.TokenFile))
}

// Options are what a renderer hears; both are called from the
// connection's goroutines, so a renderer posts them to its UI's.
type Options struct {
	Address, Name, Version string
	// Token is presented to the daemon (Token's): none on its socket.
	Token string
	// State is told the daemon's state each time it changes, and as each
	// connection is made.
	State func(deckapi.State)
	// Connected is told when a connection is made (true) and ends (false).
	Connected func(bool)
	// Failed is told why connecting stopped for good (a refusal, an
	// address that does not parse).
	Failed func(error)
	// Status is told how the connection stands, in words for the person
	// (StatusText's), each time that changes: "connecting…", "can't reach
	// the daemon, retrying in 4s" (short: a terminal's display is 40
	// cells), and "" once connected.
	Status func(text string, problem bool)
	// Ensure starts office-presentd first when it does not answer
	// (goframework R115's ensure: the user's service, else the program
	// next to this one or on PATH, its output in the log folder's
	// office-presentd.log), and again, at most every 30 s, while it
	// stays away. Only for the default address, where the daemon listens
	// when started with no arguments.
	Ensure bool
}

// ensureDaemon is ensure.Daemon; the tests replace it, so that none starts
// a daemon of the user's.
var ensureDaemon = ensure.Daemon

// ensureAgain is how long a renderer waits before starting the daemon
// again after it could not.
var ensureAgain = 30 * time.Second

// StartProblem is why the daemon could not be started, in words short
// enough for a terminal's display; the whole sentence goes to Failed.
func StartProblem(err error) string {
	switch {
	case errors.Is(err, ensure.ErrNotFound):
		return Daemon + " not found"
	case errors.Is(err, ensure.ErrEnded):
		return Daemon + " failed to start"
	case errors.Is(err, ensure.ErrTimeout):
		return Daemon + " did not start"
	}
	return "can't start " + Daemon
}

// starter starts the daemon for Start (Options.Ensure), one start at a
// time, and keeps why it could not until a connection is made.
type starter struct {
	options Options
	ensure  func(context.Context, ensure.Options) (ensure.Result, error)
	again   time.Duration
	lock    sync.Mutex
	busy    bool
	last    time.Time
	problem string // StartProblem's, "" once connected or started
}

// start starts the daemon, once at a time, and tells the renderer.
func (thisRef *starter) start(ctx context.Context) {
	thisRef.lock.Lock()
	if thisRef.busy {
		thisRef.lock.Unlock()
		return
	}
	thisRef.busy, thisRef.last = true, time.Now()
	thisRef.lock.Unlock()

	settings := ensure.Options{
		Name: Daemon, Address: thisRef.options.Address,
		Service: userservice.Starter(Daemon),
		Starting: func(ensure.How) {
			if thisRef.options.Status != nil {
				thisRef.options.Status("starting "+Daemon+"…", false)
			}
		},
	}
	if places, err := disk.UserPlaces("office-present"); err == nil {
		settings.Logs = places.Logs
	}
	_, err := thisRef.ensure(ctx, settings)
	thisRef.lock.Lock()
	thisRef.busy, thisRef.problem = false, ""
	if err != nil && ctx.Err() == nil {
		thisRef.problem = StartProblem(err)
	}
	problem := thisRef.problem
	thisRef.lock.Unlock()
	if problem != "" {
		if thisRef.options.Status != nil {
			thisRef.options.Status(problem, true)
		}
		if thisRef.options.Failed != nil {
			thisRef.options.Failed(err)
		}
	}
}

// status is the connection's status as the renderer shows it: while the
// daemon could not be started, why, and that start is tried again, at
// most every ensureAgain, as the connection waits.
func (thisRef *starter) status(ctx context.Context, status client.Status) (string, bool) {
	text, problem := StatusText(status)
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if status.Phase == client.Connected {
		thisRef.problem = ""
	}
	if thisRef.problem == "" || status.Phase != client.Waiting && status.Phase != client.Connecting {
		return text, problem
	}
	if !thisRef.busy && time.Since(thisRef.last) >= thisRef.again {
		go thisRef.start(ctx)
	}
	return thisRef.problem, true
}

// StatusText is a connection's status in words for the person, and
// whether it is a problem: "" once connected, so the renderer shows
// what it shows there otherwise (the UIs connected).
func StatusText(status client.Status) (string, bool) {
	switch status.Phase {
	case client.Connecting:
		if status.Attempt > 1 {
			return "can't reach the daemon, retrying…", true
		}
		return "connecting…", false
	case client.Waiting:
		retry := "retrying in " + strconv.Itoa(int((status.Retry+time.Second-1)/time.Second)) + "s"
		if status.Attempt == 0 {
			return "lost the daemon, " + retry, true
		}
		return "can't reach the daemon, " + retry, true
	case client.Closed:
		return "not connected to the daemon", status.Err != nil
	}
	return "", false
}

// Start connects, again whenever the connection ends, until ctx ends, and
// returns the presentations API at once: its calls fail with
// client.ErrNotConnected while there is no connection.
func Start(ctx context.Context, options Options) deckapi.Presentations {
	starter := &starter{options: options, ensure: ensureDaemon, again: ensureAgain}
	connection, err := client.New(client.Options{
		Address: options.Address, Name: options.Name, Version: options.Version, Token: options.Token, Reconnect: true,
		Status: func(status client.Status) {
			if options.Status != nil {
				options.Status(starter.status(ctx, status))
			}
		},
		Connected: func(ctx context.Context, _ *client.Connection) {
			options.Connected(true)
			<-ctx.Done()
			options.Connected(false)
		},
		// the newest state at each connection, then each newer one, never an
		// older one after a newer one (app-spec's states, R13)
	}, client.OnState(deckapi.StateEvent, func(_ context.Context, state deckapi.State) { options.State(state) }))
	if err != nil {
		if options.Failed != nil {
			options.Failed(err)
		}
		return deckapi.NewPresentations(failing{err})
	}
	presentations := deckapi.NewPresentations(connection)
	if options.Ensure {
		go func() {
			// the daemon started first, if it must be, then dialled: the
			// window says "starting office-presentd…" meanwhile, or why
			// it could not be, and dials all the same (one started by hand)
			starter.start(ctx)
			if ctx.Err() == nil {
				connection.Start()
			}
		}()
	} else {
		connection.Start()
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-connection.Done():
			// a refusal before the first connection ends the dialling
			if err := connection.Err(); err != nil && !errors.Is(err, context.Canceled) && options.Failed != nil {
				options.Failed(err)
			}
		}
		connection.Close()
	}()
	return presentations
}

// failing is the caller of a connection that could not be made: every call
// fails with why.
type failing struct{ err error }

func (failing) Use(string, string)                                     {}
func (thisRef failing) Invoke(context.Context, string, any, any) error { return thisRef.err }
