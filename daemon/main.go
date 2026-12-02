// Command office-presentd is office-present's daemon: it owns the open
// decks (sessions, their undo histories, their recovery copies, their
// files watched, their slide shows) that every renderer shows, the terminal, desktop and web
// UIs, and serves them over goframework's application protocol: a Unix
// socket for the programs on this machine, a WebSocket on the loopback
// interface for the web UI's pages. Only the user's own programs come in:
// through the socket, which only the user may reach (LocalSockets), and
// over the WebSocket with a token, the one in office-presentd.token
// beside the socket, which only the user may read (or one of
// Config.Tokens).
//
// It converts files without opening them too (office-ux.md Q16), with no
// daemon started:
//
//	office-presentd convert talk.pptx talk.pdf
//	office-presentd convert --handouts 3 talk.odp handouts.pdf
//	office-presentd convert --to png --out exports/ a.pptx b.odp
//
// Its folders are the user's (goframework.io/vfs-source-disk's UserPlaces
// for "office-present"): office-presentd.json in the config folder
// configures it (Config), the environment's OFFICE_PRESENTD_* override
// that; the settings are kept in the state folder's settings.json, the
// recovery copies in its recovery folder. It runs as a user service too
// (app-as-service).
//
// `office-presentd install` makes it start at every login, as the user's
// service (and now); `office-presentd uninstall` undoes it (install.go);
// `office-presentd --help` says so. A second office-presentd for the user
// ends with 3 (app-plugin's ensure.ExitAnother), which the service is not
// restarted after.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/internal/formats"
	"github.com/codemodify/office-present/internal/service"
	app "goframework.io/app-as-service-w-plugins"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-spec/kit/clienthost"
	"goframework.io/app-spec/protocol/transport"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	"goframework.io/terminal/console"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
	statefile "goframework.io/vfs-statefile"
	"goframework.io/xtend-user/userdirs"
)

// Version is office-presentd's version; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "dev" // the release's date (yyyy.mm.dd), set by build-all.sh's VERSION

// Name is the application's name, which its folders and lock are named
// after.
const Name = "office-present"

// Config is office-presentd.json.
type Config struct {
	// Listen are where renderers connect; by default the Unix socket
	// office-presentd.sock in the runtime folder and
	// ws://127.0.0.1:50210/clients.
	Listen []string `json:"listen,omitempty"`
	// Tokens are more tokens a ws:// or wss:// client may present, each
	// with the name it comes in as, beside the one in
	// office-presentd.token. The socket's clients need none.
	Tokens map[string]string `json:"tokens,omitempty"`
	// Origins are the web UI's pages' origins, which may open the
	// WebSocket; by default those of WUI's address and names.
	Origins []string `json:"origins,omitempty"`
	// WUI is where office-present-wui is reached.
	WUI WUI `json:"wui"`
}

// WUI is where office-present-wui is reached.
type WUI struct {
	// Listen is its address: "127.0.0.1:50211" by default.
	Listen string `json:"listen,omitempty"`
	// Hosts are more names it is reached by ("slides.lan:50211").
	Hosts []string `json:"hosts,omitempty"`
}

// origins are the origins of the web UI's pages, given where it is reached.
func origins(wui WUI) (list []string, err error) {
	defer func() { // OriginsOf panics on a name that is not a Host value
		if problem := recover(); problem != nil {
			list, err = nil, fmt.Errorf("the web UI's names (listen %q, hosts %q): %v", wui.Listen, wui.Hosts, problem)
		}
	}()
	return httpserver.OriginsOf(wui.Listen, wui.Hosts...), nil
}

func main() {
	console.AttachParent() // Windows: no console window at logon, a prompt's when run from one
	// --version answers before the configuration is read (goframework R105).
	app.AnswerVersion("office-presentd", Version)
	if command(os.Args[1:]) { // install, uninstall, --help
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "convert" {
		os.Exit(convert(os.Args[2:]))
	}
	places, err := disk.UserPlaces(Name)
	if err != nil {
		fail(err)
	}
	settings := Config{ // the defaults
		Listen: []string{SocketAddress(places.Runtime), "ws://127.0.0.1:50210/clients"},
		WUI:    WUI{Listen: "127.0.0.1:50211"},
	}
	if _, err := config.Load(&settings,
		source.Open(filepath.Join(places.Config, "office-presentd.json")),
		source.Environment("OFFICE_PRESENTD"),
	); err != nil {
		fail(err)
	}
	if len(settings.Origins) == 0 {
		if settings.Origins, err = origins(settings.WUI); err != nil {
			fail(err)
		}
	}
	// one daemon a user: two would each hold decks of their own
	lock, err := disk.Single(context.Background(), Name)
	if errors.Is(err, vfs.ErrLocked) {
		// 3: the UIs' ensure waits for that one, and the user service
		// is not restarted into the same clash (RestartPreventExitStatus)
		fmt.Fprintln(os.Stderr, "office-presentd: another office-presentd runs for this user")
		os.Exit(ensure.ExitAnother)
	} else if err != nil {
		fail(err)
	}
	defer lock.Unlock()

	var clients *app.Clients
	var decks *service.Service
	var keeper *statefile.Saver
	app.Run(app.App[Config]{
		Name:    "office-presentd",
		Version: Version,
		Config:  settings,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[Config]) error {
			for _, folder := range []string{places.State, places.Runtime} {
				if err := disk.MkdirAll(folder, 0o700); err != nil {
					return err
				}
			}
			state, err := disk.Create(places.State, 0o700)
			if err != nil {
				return err
			}
			kept, err := statefile.Load[deckapi.Settings](ctx, state, "settings.json")
			if errors.Is(err, statefile.ErrDamaged) {
				a.Log.Warningf("%v: the settings start anew", err)
			} else if err != nil {
				return err
			}
			home, _ := os.UserHomeDir()
			decks = service.New(service.Options{
				Recovery: filepath.Join(places.State, "recovery"),
				Home:     home,
				// read once, at the start: a Documents folder made later is
				// taken at the next start
				SaveFolder: userdirs.DocumentsFolder(),
				Settings:   kept,
				Watch:      true,
				Log:        a.Log.Warningf,
				// each change sets the newest state, under the service's lock
				// (R13): a renderer never shows an older state after a newer one
				Publish: func(state deckapi.State) {
					if clients == nil {
						return
					}
					if _, err := clients.SetState(deckapi.StateEvent, state); err != nil {
						a.Log.Errorf("telling the renderers: %v", err)
					}
				},
				Changed: func() { keeper.Changed() },
			})
			keeper = statefile.NewSaver(state, "settings.json", decks.Settings,
				statefile.Delay(300*time.Millisecond), statefile.Indent("\t"),
				statefile.OnError(func(err error) { a.Log.Errorf("saving the settings: %v", err) }))
			config := a.Config()
			// the socket's clients come in without a token: only the user
			// reaches it; a WebSocket's present the token the user's programs
			// share (goframework R112)
			token, err := transport.TokenFile(filepath.Join(places.Runtime, deckapi.TokenFile))
			if err != nil {
				return err
			}
			tokens := map[string]string{token: "owner"}
			for each, name := range config.Tokens {
				tokens[each] = name
			}
			clients = app.NewClients(app.ClientsConfig{
				Listen:  config.Listen,
				Origins: config.Origins,
				// office-present-wui, on this machine, says where each
				// browser is (R47)
				Proxies:      clienthost.Proxies{Trusted: []string{clienthost.Loopback}},
				LocalSockets: true,
				Tokens:       tokens,
				Connected:    func(*app.Client) { decks.Connected(+1) },
				Disconnected: func(*app.Client, error) { decks.Connected(-1) },
			}, app.Implement[deckapi.Presentations](decks, deckapi.Version))
			decks.Publish() // the state as the daemon starts, before any renderer
			if err := clients.Start(ctx, app.Info{Name: a.Name, Version: a.Version}, a.LogPipe()); err != nil {
				return err
			}
			a.Log.Infof("serving the presentations at %v", config.Listen)
			return nil
		},
		Stop: func(ctx context.Context, a *app.Context[Config]) error {
			clients.Stop(ctx)
			decks.Shutdown() // the recovery copies of unsaved changes written
			return keeper.Close(ctx)
		},
	}, nil)
}

// SocketAddress is the daemon's Unix socket in the runtime folder.
func SocketAddress(runtime string) string {
	// a folder where the socket's whole path fits (vfs-source-disk's
	// SocketFolder, R411: Windows' %TEMP% and macOS' $TMPDIR may be too
	// deep), the one the renderers find it in; where none does, the
	// runtime folder, and listening there says why
	folder, err := disk.SocketFolder(runtime, len(deckapi.SocketName))
	if err != nil {
		folder = runtime
	}
	return "unix://" + filepath.ToSlash(filepath.Join(folder, deckapi.SocketName))
}

// convertUsage is the convert command's help.
const convertUsage = `usage:
  office-presentd convert [--handouts N] [--notes] <in> <out>
  office-presentd convert --to <format> [--out <folder>] [--handouts N] [--notes] <in>...

Converts presentations without opening them: .xdeck, .pptx, .odp, .ppt and
.key in (an encrypted file is opened in a UI, which asks for its password);
.xdeck, .pptx, .odp and .pdf out (the format from <out>'s extension, or --to), or png and
svg: a picture a slide shown, into the folder <out> (named after the input
and the slide's number). A PDF has a page a slide, or with --handouts 1, 2,
3, 4, 6 or 9 slides a page, or with --notes notes pages (beside handouts:
the notes next to each slide). With --to, each input is written beside
itself, or into --out, under its name with the format's extension (png
and svg: into a folder of that name). What a format cannot hold of a deck
is said on standard error.
`

// convert runs "office-presentd convert ...", returning the exit code.
func convert(args []string) int {
	var to, out string
	var inputs []string
	handouts, notes := 0, false
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-h" || arg == "--help":
			fmt.Print(convertUsage)
			return 0
		case (arg == "--to" || arg == "--out") && i+1 < len(args):
			if arg == "--to" {
				to = strings.TrimPrefix(args[i+1], ".")
			} else {
				out = args[i+1]
			}
			i++
		case strings.HasPrefix(arg, "--to="):
			to = strings.TrimPrefix(strings.TrimPrefix(arg, "--to="), ".")
		case strings.HasPrefix(arg, "--out="):
			out = strings.TrimPrefix(arg, "--out=")
		case arg == "--notes":
			notes = true
		case arg == "--handouts" && i+1 < len(args) || strings.HasPrefix(arg, "--handouts="):
			value := strings.TrimPrefix(arg, "--handouts=")
			if arg == "--handouts" {
				value = args[i+1]
				i++
			}
			n, err := strconv.Atoi(value)
			if err != nil {
				fmt.Fprintf(os.Stderr, "office-presentd convert: --handouts %q: a number of slides a page (1, 2, 3, 4, 6, 9)\n", value)
				return 2
			}
			handouts = n
		case strings.HasPrefix(arg, "-") && arg != "-":
			fmt.Fprintf(os.Stderr, "office-presentd convert: %s: no such option\n%s", arg, convertUsage)
			return 2
		default:
			inputs = append(inputs, arg)
		}
	}
	var jobs []deckapi.ConvertInput
	switch {
	case to == "" && len(inputs) == 2 && out == "":
		jobs = append(jobs, deckapi.ConvertInput{In: inputs[0], Out: inputs[1], Handouts: handouts, Notes: notes})
	case to != "" && len(inputs) > 0:
		f, ok := formats.ByID(to)
		if !ok {
			fmt.Fprintf(os.Stderr, "office-presentd convert: %q is not a format (xdeck, pptx, odp, pdf, png, svg)\n", to)
			return 2
		}
		if out != "" {
			if err := os.MkdirAll(out, 0o755); err != nil {
				fmt.Fprintln(os.Stderr, "office-presentd convert:", err)
				return 1
			}
		}
		for _, in := range inputs {
			folder := out
			if folder == "" {
				folder = filepath.Dir(in)
			}
			name := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			if to != formats.PNG && to != formats.SVG {
				name += f.Ext // pictures go into a folder of the input's name
			}
			jobs = append(jobs, deckapi.ConvertInput{In: in, Out: filepath.Join(folder, name), Format: to, Handouts: handouts, Notes: notes})
		}
	default:
		fmt.Fprint(os.Stderr, convertUsage)
		return 2
	}
	code := 0
	for _, job := range jobs {
		result, err := service.Convert(job)
		if err != nil {
			fmt.Fprintf(os.Stderr, "office-presentd convert: %v\n", err)
			code = 1
			continue
		}
		for _, note := range result.Notes {
			fmt.Fprintf(os.Stderr, "%s: %s\n", filepath.Base(result.Out), note)
		}
		if len(result.Files) > 0 {
			for _, file := range result.Files {
				fmt.Println(file)
			}
			continue
		}
		fmt.Println(result.Out)
	}
	return code
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "office-presentd:", err)
	os.Exit(1)
}
