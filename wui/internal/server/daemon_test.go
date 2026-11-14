package server

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

// A page that cannot reach the daemon tells the web UI (which starts it
// again, R115), and GET /daemon says what the page shows meanwhile; both
// behind the session, as every path.
func TestTheDaemonAway(t *testing.T) {
	gone, err := net.Listen("tcp", "127.0.0.1:0") // an address nothing answers at
	if err != nil {
		t.Fatal(err)
	}
	daemon := gone.Addr().String()
	gone.Close()
	page := httptest.NewUnstartedServer(nil)
	address := page.Listener.Addr().String()
	var unreachable atomic.Int32
	web, err := New(Config{
		SignIn:       true,
		Daemon:       "ws://" + daemon + "/clients",
		Page:         fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Log:          func(string, ...any) {},
		Listen:       address,
		DaemonStatus: func() (string, bool) { return "office-presentd not found next to this program or on PATH", true },
		Unreachable:  func() { unreachable.Add(1) },
	})
	if err != nil {
		t.Fatal(err)
	}
	page.Config.Handler = web
	page.Start()
	defer page.Close()
	session := signInTo(t, web, address)
	if got := upgrade(t, address, "http://"+address, session); got != http.StatusBadGateway || unreachable.Load() != 1 {
		t.Fatalf("%d, told %d times; want 502, once", got, unreachable.Load())
	}
	get := func(session *http.Cookie) *http.Response {
		request, _ := http.NewRequest(http.MethodGet, "http://"+address+"/daemon", nil)
		if session != nil {
			request.AddCookie(session)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	response := get(session)
	var status struct {
		Text    string
		Problem bool
	}
	err = json.NewDecoder(response.Body).Decode(&status)
	response.Body.Close()
	if err != nil || response.Header.Get("Content-Type") != "application/json" || status.Text != "office-presentd not found next to this program or on PATH" || !status.Problem {
		t.Fatalf("%+v %v", status, err)
	}
	if response := get(nil); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", response.StatusCode)
	}
}
