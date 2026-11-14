// Package server is the web UI's HTTP side: it serves the page and passes
// the page's WebSocket on to office-presentd (one port to reach, the
// daemon's own staying on the loopback interface), as commander-wui's does.
//
// It answers only to its own names (Config.Listen's and Config.Hosts): a
// page of another site whose name was pointed at this machine (DNS
// rebinding) is refused, 421 (httpserver.Hosts); and it passes on only its
// own page's WebSocket: one opened by a page of any other origin is
// refused, 403 (httpserver.Origins, given httpserver.OriginsOf of the same
// names). The page's Origin goes on to the daemon, which checks it again
// against the origins it lists (app.ClientsConfig.Origins, made by
// OriginsOf from the same address and names). Without these, any web page
// open in the person's browser could drive the daemon through it
// (goframework's review, 2026-11-03; ledger R25, R38). The daemon is told
// each browser's address (httpserver.Forward: the Forwarded header, what
// the browser sent replaced), which it takes from this machine alone (R47).
//
// Sign-in (httpserver.Launch, goframework R112) is off by default (the
// owner, 2026-11-14; goframework R216): every request goes on, and any
// user account on the machine reaches the page; Hosts and Origins stay on,
// keeping out other sites' pages either way. With Config.SignIn every
// request needs a session: the person opens a link carrying a launch
// token (Link), good once, for ten minutes, which the browser exchanges
// for a session cookie (HttpOnly, SameSite=Strict, named after the port);
// POST /logout ends it, and the page's WebSocket with it. GET /sign-in
// tells which ({"on": bool}), as in every suite web UI (no page has a
// Sign out, the owner 2026-11-14: a session ends by idle and lifetime;
// /logout stays, unlinked). The page's WebSocket goes on to the daemon with the token
// the daemon admits WebSocket clients by (Config.Token), never the
// session cookie.
package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"

	"goframework.io/graphics-fonts/webfonts"
	httpserver "goframework.io/networking-http-server"
)

// Config is what the server needs.
type Config struct {
	// Daemon is office-presentd's clients' WebSocket:
	// "ws://127.0.0.1:50210/clients".
	Daemon string
	// Page is the page's files (frontend.Files).
	Page fs.FS
	// Log hears what goes wrong.
	Log func(format string, v ...any)
	// Listen is where the server is reached, "127.0.0.1:50211": on the
	// loopback interface, its names are localhost, 127.0.0.1 and [::1] at
	// that port (httpserver.LoopbackNames).
	Listen string
	// Hosts are more names it answers to ("docs.example.lan:50211"), for
	// a server reached through a proxy or by another name.
	Hosts []string
	// Key signs the launch links (32 bytes or more), so that another
	// program holding it (office-present-wui link) makes them too;
	// empty: a key of the server's own.
	Key []byte
	// Token is the token the daemon admits WebSocket clients by
	// (office-presentd.token), read at each connection passed on; nil:
	// none presented.
	Token func() (string, error)
	// DaemonStatus, when given, says what the page shows while office-presentd
	// is away: "starting office-presentd…", or why it could not be
	// started (problem); "" when nothing. GET /daemon serves it to the page,
	// as JSON {"text", "problem"}.
	DaemonStatus func() (text string, problem bool)
	// Unreachable, when given, is told each time a page's connection
	// cannot reach the daemon (the web UI starts it again, R115).
	Unreachable func()
	// SignIn turns the launch link's sign-in on: off by default, every
	// request goes on without a session (Hosts and Origins still checked).
	SignIn bool
}

// Server is the web UI's handler.
type Server struct {
	handler http.Handler
	launch  *httpserver.Launch
}

// ServeHTTP serves a request.
func (thisRef *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	thisRef.handler.ServeHTTP(w, r)
}

// Link returns the page's address base ("http://127.0.0.1:50211/") with a
// new launch token, good once, for ten minutes; base itself with sign-in
// off.
func (thisRef *Server) Link(base string) (string, error) { return thisRef.launch.Link(base) }

// New returns the server. A name in Hosts that is not a Host value
// (host[:port]) is an error, and so is a server with no names: one
// listening off the loopback interface with no Hosts.
func New(config Config) (server *Server, err error) {
	target, err := url.Parse(config.Daemon)
	if err != nil || (target.Scheme != "ws" && target.Scheme != "wss") {
		return nil, fmt.Errorf("the daemon's address %q is not a ws:// or wss:// URL", config.Daemon)
	}
	if _, err := fs.Stat(config.Page, "index.html"); err != nil {
		return nil, err
	}
	page, err := httpserver.Page(config.Page, httpserver.PageSettings{}) // app.js keeps its name: none is hashed
	if err != nil {
		return nil, err
	}
	defer func() { // Hosts and OriginsOf panic on a name that is not a Host value
		if problem := recover(); problem != nil {
			server, err = nil, fmt.Errorf("the server's names (listen %q, hosts %q): %v", config.Listen, config.Hosts, problem)
		}
	}()
	names := append(httpserver.LoopbackNames(config.Listen), config.Hosts...)
	if len(names) == 0 { // Hosts would refuse every request
		return nil, fmt.Errorf("the server's address %q is not on the loopback interface: give the names it is reached by in hosts", config.Listen)
	}
	if config.Token == nil {
		config.Token = func() (string, error) { return "", nil }
	}
	// the cookie named after the port: cookies are not kept to a port, so
	// two office-present-wui (two users') on one machine keep apart
	_, port, _ := net.SplitHostPort(config.Listen)
	launch, err := httpserver.NewLaunch(httpserver.LaunchSettings{Off: !config.SignIn, Cookie: "office-present-wui-" + port, Key: config.Key})
	if err != nil {
		return nil, err
	}
	origins := httpserver.Origins(httpserver.OriginsOf(config.Listen, config.Hosts...)...)
	mux := httpserver.NewMux(httpserver.Hosts(names...), httpserver.SecurityHeaders(""), httpserver.Recover(nil), launch.Require)
	mux.Handle("GET /", page)
	// the page's typefaces, GoFramework UI and Code (goframework's
	// graphics-fonts/webfonts): each face's WOFF2 under /fonts/, and
	// /fonts/fonts.css, their @font-face rules, which the page links
	faces := webfonts.Default()
	mux.Handle("GET /fonts/", http.StripPrefix("/fonts/", webfonts.Handler(faces)))
	mux.Handle("GET /fonts/fonts.css", webfonts.Stylesheet("/fonts/", faces))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(favicon))
	})
	mux.Handle("GET /clients", origins(proxy(target, config.Token, config.Log, config.Unreachable)))
	mux.HandleFunc("GET /daemon", func(w http.ResponseWriter, _ *http.Request) {
		var status struct {
			Text    string `json:"text"`
			Problem bool   `json:"problem"`
		}
		if config.DaemonStatus != nil {
			status.Text, status.Problem = config.DaemonStatus()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("GET /sign-in", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "{\"on\":%t}\n", !launch.Off())
	})
	mux.Handle("POST /logout", origins(launch.Logout()))
	return &Server{handler: mux, launch: launch}, nil
}

// proxy passes the page's WebSocket on to the daemon with the page's Origin
// as the browser sent it, so that the daemon's own check (its Origins:
// the same origins by default) refuses what Origins let through by
// mistake, 403, which comes back to the browser as it is (R25); with
// the browser's address in Forwarded, browsers coming to this server
// directly (R47); and with the daemon's token (token) in Authorization, in
// place of anything the browser sent there, the session cookie staying
// here (R112).
func proxy(target *url.URL, token func() (string, error), log func(string, ...any), unreachable func()) http.Handler {
	upstream := *target
	upstream.Scheme = map[string]string{"ws": "http", "wss": "https"}[target.Scheme]
	forward := httpserver.Forward(httpserver.Proxies{})
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL.Scheme, request.Out.URL.Host, request.Out.URL.Path = upstream.Scheme, upstream.Host, upstream.Path
			request.Out.URL.RawPath = ""
			request.Out.Host = upstream.Host
			forward(request.Out, request.In)
			request.Out.Header.Del("Cookie")
			request.Out.Header.Del("Authorization")
			if token, err := token(); err != nil {
				log("the daemon's token: %v", err)
			} else if token != "" {
				request.Out.Header.Set("Authorization", "Bearer "+token)
			}
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log("passing a page's connection on to office-presentd: %v", err)
			http.Error(w, "office-presentd cannot be reached", http.StatusBadGateway)
			if unreachable != nil {
				unreachable()
			}
		},
	}
}

// favicon is a page with a folded corner and lines of text.
const favicon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path d="M7 2h13l6 6v22H7z" fill="#2b579a"/><path d="M20 2v6h6" fill="#a9c1e8"/><g fill="#fff"><rect x="10" y="12" width="12" height="2" rx="1"/><rect x="10" y="17" width="12" height="2" rx="1"/><rect x="10" y="22" width="8" height="2" rx="1"/></g></svg>`
