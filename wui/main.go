// Command office-present-wui is office-present's web UI: it serves
// the page, which shows the presentations office-presentd owns in a
// browser (the same one the terminal and desktop UIs show), on the
// loopback interface by default, and passes the page's connection on to
// the daemon.
//
// office-present-wui.json in the user's config folder for
// "office-present" configures it (Config), the environment's
// OFFICE_PRESENT_WUI_* override that.
//
// The page is for the person given its link: a launch link, good once, for
// ten minutes, which the browser exchanges for a session
// (goframework.io/networking-http-server's Launch). office-present-wui
// prints one at start when its output is a terminal; while it runs,
//
//	office-present-wui link   prints a new one
//	office-present-wui open   opens a new one in the default browser
//
// (the links are signed with the key in office-present-wui.key, in the
// user's runtime folder, which only the user may read). It reaches
// office-presentd over its WebSocket with the token in
// office-presentd.token beside it.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"github.com/codemodify/office-present/wui/internal/frontend"
	"github.com/codemodify/office-present/wui/internal/server"
	app "goframework.io/app-as-service"
	"goframework.io/app-spec/protocol/transport"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	open "goframework.io/system-open"
	disk "goframework.io/vfs-source-disk"
)

// DefaultDaemon is office-presentd's clients' WebSocket by default.
const DefaultDaemon = "ws://127.0.0.1:50210/clients"

// KeyFile holds the key the launch links are signed with, in the runtime
// folder.
const KeyFile = "office-present-wui.key"

// Version is office-present-wui's version; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "0.0.1"

// Config is office-present-wui.json.
type Config struct {
	// Listen is where the page is served: "127.0.0.1:50211" by default.
	Listen string `json:"listen,omitempty"`
	// Daemon is office-presentd's clients' WebSocket:
	// "ws://127.0.0.1:50210/clients" by default.
	Daemon string `json:"daemon,omitempty"`
	// Hosts are more names the page is reached by ("slides.lan:50211"),
	// beyond Listen's and, on the loopback interface, localhost's: any
	// other is refused, as a site pointed at this machine would be.
	Hosts []string `json:"hosts,omitempty"`
	// Token is the token office-presentd admits this server by, for a
	// daemon whose office-presentd.token is not in this user's runtime
	// folder (one on another machine, a token of its tokens); by default
	// that file's.
	Token string `json:"token,omitempty"`
}

func main() {
	// --version answers before the configuration is read (goframework R105).
	app.AnswerVersion("office-present-wui", Version)
	places, err := disk.UserPlaces("office-present")
	if err != nil {
		fail(err)
	}
	settings := Config{Listen: "127.0.0.1:50211", Daemon: DefaultDaemon} // the defaults
	if _, err := config.Load(&settings,
		source.Open(filepath.Join(places.Config, "office-present-wui.json")),
		source.Environment("OFFICE_PRESENT_WUI"),
	); err != nil {
		fail(err)
	}
	token := func() (string, error) {
		return transport.TokenFile(filepath.Join(places.Runtime, deckapi.TokenFile))
	}
	if settings.Token != "" {
		token = func() (string, error) { return settings.Token, nil }
	}
	if len(os.Args) == 2 && (os.Args[1] == "link" || os.Args[1] == "open") {
		if err := giveLink(os.Args[1], places, settings); err != nil {
			fail(err)
		}
		return
	}

	daemonContext, stopDaemonStarts := context.WithCancel(context.Background())
	defer stopDaemonStarts()
	var listener net.Listener
	var web *httpserver.Server
	app.Run(app.App[Config]{
		Name:    "office-present-wui",
		Version: Version,
		Config:  settings,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[Config]) error {
			settings := a.Config()
			key, err := launchKey(places)
			if err != nil {
				return err
			}
			serverConfig := server.Config{Daemon: settings.Daemon, Page: frontend.Files, Log: a.Log.Warningf,
				Listen: settings.Listen, Hosts: settings.Hosts, Key: key, Token: token}
			// office-presentd started when it does not answer at the
			// default address, where it listens when started with no
			// arguments (goframework R115): now, and again when a page
			// cannot reach it; the page shows why it could not be
			if settings.Daemon == DefaultDaemon {
				daemons := &starter{ctx: daemonContext, address: settings.Daemon, logs: places.Logs, log: a.Log.Warningf,
					again: 30 * time.Second}
				serverConfig.DaemonStatus = daemons.status
				serverConfig.Unreachable = func() { daemons.start(false) }
				daemons.start(true)
			}
			handler, err := server.New(serverConfig)
			if err != nil {
				return err
			}
			if listener, err = net.Listen("tcp", settings.Listen); err != nil {
				return err
			}
			web = &httpserver.Server{HTTP: &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}}
			a.Log.Infof("serving the page at http://%s/, office-presentd at %s", listener.Addr(), settings.Daemon)
			// the link is printed where only the person sees it: a terminal,
			// not a log or a service's journal
			if info, err := os.Stdout.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
				link, err := handler.Link(pageAddress(listener.Addr().String()))
				if err != nil {
					return err
				}
				fmt.Printf("office-present-wui: open %s (good once, for ten minutes; office-present-wui link gives another)\n", link)
			} else {
				a.Log.Infof("for the page's link, run office-present-wui link (or office-present-wui open)")
			}
			return nil
		},
		Run: func(ctx context.Context, a *app.Context[Config]) error {
			return web.Serve(listener) // nil once Stop began
		},
		Stop: func(ctx context.Context, a *app.Context[Config]) error {
			stopDaemonStarts()
			return web.Shutdown(ctx)
		},
	})
}

// launchKey is the key the links are signed with: office-present-wui.key's,
// made when missing, only the user may read it.
func launchKey(places disk.Places) ([]byte, error) {
	text, err := transport.TokenFile(filepath.Join(places.Runtime, KeyFile))
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// giveLink prints a new launch link ("link"), or opens it in the default
// browser ("open") through a page in the runtime folder that sends the
// browser on, so that the link is never on a command line other users of
// the machine may read (xdg-open's, the browser's).
func giveLink(how string, places disk.Places, settings Config) error {
	key, err := launchKey(places)
	if err != nil {
		return err
	}
	link, err := httpserver.LaunchLink(key, pageAddress(settings.Listen))
	if err != nil {
		return err
	}
	if how == "link" {
		fmt.Println(link)
		return nil
	}
	page, err := writeOpenPage(places.Runtime, link)
	if err != nil {
		return err
	}
	return open.File(page)
}

// writeOpenPage writes office-present-wui-open.html in folder, only the
// user may read it, a page refreshing to link at once, and returns its
// path.
func writeOpenPage(folder, link string) (string, error) {
	page := filepath.Join(folder, "office-present-wui-open.html")
	escaped := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;").Replace(link)
	content := "<!doctype html><meta charset=utf-8><meta name=referrer content=no-referrer><meta http-equiv=refresh content=\"0;url=" + escaped + "\"><title>office-present</title><a href=\"" + escaped + "\">office-present</a>\n"
	os.Remove(page)
	file, err := os.OpenFile(page, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return "", err
	}
	return page, file.Close()
}

// pageAddress is the page's address for a link, from where the server
// listens: an address of every interface (0.0.0.0, ::, none) is reached at
// 127.0.0.1.
func pageAddress(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen + "/"
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "office-present-wui:", err)
	os.Exit(1)
}
