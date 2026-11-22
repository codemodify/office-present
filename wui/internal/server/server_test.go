package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/codemodify/office-present/wui/internal/frontend"
	httpserver "goframework.io/networking-http-server"
)

// The server answers to its own names only, and passes on only its own
// page's WebSocket: a page of another site, open in the same browser, or
// one whose name was pointed at this machine, cannot drive the daemon.
func TestOnlyItsOwnPage(t *testing.T) {
	handler, err := New(Config{
		SignIn: true,
		Daemon: "ws://127.0.0.1:1/clients", // nothing there: a request let through is a 502
		Page:   fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Log:    func(string, ...any) {},
		Listen: "127.0.0.1:50211",
		Hosts:  []string{"slides.lan:50211"},
	})
	if err != nil {
		t.Fatal(err)
	}
	session := signInTo(t, handler, "127.0.0.1:50211")
	for _, c := range []struct {
		name, host, path, origin string
		want                     int
	}{
		{"the page", "127.0.0.1:50211", "/", "", http.StatusOK},
		{"the page by localhost", "localhost:50211", "/", "", http.StatusOK},
		{"the page by a name given", "slides.lan:50211", "/", "", http.StatusOK},
		{"a rebound name", "evil.example:50211", "/", "", http.StatusMisdirectedRequest},
		{"a rebound name's WebSocket", "evil.example:50211", "/clients", "http://evil.example:50211", http.StatusMisdirectedRequest},
		{"another site's page", "127.0.0.1:50211", "/clients", "https://evil.example", http.StatusForbidden},
		{"another port's page", "127.0.0.1:50211", "/clients", "http://127.0.0.1:8080", http.StatusForbidden},
		{"another site's page by its own name", "127.0.0.1:50211", "/clients", "http://evil.example", http.StatusForbidden},
		{"a sandboxed page", "127.0.0.1:50211", "/clients", "null", http.StatusForbidden},
		{"its own page", "127.0.0.1:50211", "/clients", "http://127.0.0.1:50211", http.StatusBadGateway},
		{"its own page by localhost", "127.0.0.1:50211", "/clients", "http://localhost:50211", http.StatusBadGateway},
		{"its own page by a name given", "slides.lan:50211", "/clients", "http://slides.lan:50211", http.StatusBadGateway},
		{"a program, no Origin", "127.0.0.1:50211", "/clients", "", http.StatusBadGateway},
	} {
		request := httptest.NewRequest(http.MethodGet, "http://"+c.host+c.path, nil)
		if c.origin != "" {
			request.Header.Set("Origin", c.origin)
		}
		request.AddCookie(session)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != c.want {
			t.Errorf("%s: %d, want %d", c.name, recorder.Code, c.want)
		}
	}
}

// The page is sent with its content's ETag and revalidated each time
// (no-cache), so a browser gets a 304 while the page is the same and the
// next build's page at once; every answer carries PagePolicy; a name the
// server does not have is told so (R38).
func TestThePage(t *testing.T) {
	handler, err := New(Config{
		SignIn: true,
		Daemon: "ws://127.0.0.1:1/clients",
		Page:   fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}, "app.js": {Data: []byte("export {}")}},
		Log:    func(string, ...any) {},
		Listen: "127.0.0.1:50211",
	})
	if err != nil {
		t.Fatal(err)
	}
	session := signInTo(t, handler, "127.0.0.1:50211")
	get := func(host, path, etag string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		if etag != "" {
			request.Header.Set("If-None-Match", etag)
		}
		request.AddCookie(session)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	for _, path := range []string{"/", "/app.js"} {
		first := get("127.0.0.1:50211", path, "")
		etag := first.Header().Get("Etag")
		if first.Code != http.StatusOK || etag == "" || first.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d, ETag %q, Cache-Control %q; want 200, an ETag, no-cache", path, first.Code, etag, first.Header().Get("Cache-Control"))
		}
		if got := first.Header().Get("Content-Security-Policy"); got != httpserver.PagePolicy {
			t.Errorf("%s: Content-Security-Policy %q, want PagePolicy", path, got)
		}
		if again := get("127.0.0.1:50211", path, etag); again.Code != http.StatusNotModified {
			t.Errorf("%s revalidated: %d, want 304", path, again.Code)
		}
	}
	if got := get("127.0.0.1:50211", "/favicon.ico", ""); got.Code != http.StatusOK || got.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(got.Body.Bytes(), []byte("\x89PNG")) {
		t.Errorf("/favicon.ico: %d %q", got.Code, got.Header().Get("Content-Type"))
	}
	if got := get("127.0.0.1:50211", "/nothing", ""); got.Code != http.StatusNotFound {
		t.Errorf("/nothing: %d, want 404", got.Code)
	}
	if got := get("evil.example:50211", "/", ""); strings.TrimSpace(got.Body.String()) != "Misdirected Request" {
		t.Errorf("a rebound name: %d %q, want 421 Misdirected Request", got.Code, got.Body.String())
	}
}

// A name that is not a Host value, or a server with no names, is an error,
// not a panic or a server refusing everything; the built page serves.
func TestNamesThatAreNot(t *testing.T) {
	if _, err := New(Config{SignIn: true, Daemon: "ws://127.0.0.1:1/clients", Page: frontend.Files, Log: func(string, ...any) {}, Listen: "127.0.0.1:50211"}); err != nil {
		t.Errorf("the built page: %v", err)
	}
	page := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}
	for _, config := range []Config{
		{Listen: "127.0.0.1:50211", Hosts: []string{"http://slides.lan:50211"}},
		{Listen: "192.0.2.1:50211"},
	} {
		config.Daemon, config.Page, config.Log = "ws://127.0.0.1:1/clients", page, func(string, ...any) {}
		if _, err := New(config); err == nil {
			t.Errorf("listen %q, hosts %q: no error", config.Listen, config.Hosts)
		}
	}
}
