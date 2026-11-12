package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	httpserver "goframework.io/networking-http-server"
	disk "goframework.io/vfs-source-disk"
)

// pageAddress: where a link points for each listen address.
func TestPageAddress(t *testing.T) {
	for listen, want := range map[string]string{
		"127.0.0.1:50211":  "http://127.0.0.1:50211/",
		"0.0.0.0:50211":    "http://127.0.0.1:50211/",
		":50211":           "http://127.0.0.1:50211/",
		"[::]:50211":       "http://127.0.0.1:50211/",
		"[::1]:50211":      "http://[::1]:50211/",
		"localhost:50211":  "http://localhost:50211/",
		"192.0.2.10:50211": "http://192.0.2.10:50211/",
	} {
		if got := pageAddress(listen); got != want {
			t.Errorf("%s: %s, want %s", listen, got, want)
		}
	}
}

// The key in office-present-wui.key is made once, only the user may
// read it, and a link another process makes with it
// (office-present-wui link) signs a browser in to the server's Launch,
// once.
func TestTheLinkCommandsKey(t *testing.T) {
	places := disk.Places{Runtime: filepath.Join(t.TempDir(), "run")}
	server, err := launchKey(places)
	if err != nil {
		t.Fatal(err)
	}
	command, err := launchKey(places)
	if err != nil || string(command) != string(server) {
		t.Fatalf("the key read again: %v", err)
	}
	if info, err := os.Stat(filepath.Join(places.Runtime, KeyFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the key file: %v %v", info, err)
	}
	launch, err := httpserver.NewLaunch(httpserver.LaunchSettings{Cookie: "office-present-wui-50211", Key: server})
	if err != nil {
		t.Fatal(err)
	}
	link, err := httpserver.LaunchLink(command, pageAddress("127.0.0.1:50211"))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{http.StatusOK, http.StatusUnauthorized} {
		recorder := httptest.NewRecorder()
		launch.Require(http.NotFoundHandler()).ServeHTTP(recorder, httptest.NewRequest("GET", link, nil))
		if recorder.Code != want || want == http.StatusOK && len(recorder.Result().Cookies()) != 1 {
			t.Errorf("the command's link, use %d: %d, want %d", i+1, recorder.Code, want)
		}
	}
}

// open's page is the user's alone, refreshes to the link, escaped, and
// replaces the one before.
func TestTheOpenPage(t *testing.T) {
	folder := t.TempDir()
	for _, link := range []string{"http://127.0.0.1:50211/?launch=first", `http://127.0.0.1:50211/?launch=a&b="<c>"`} {
		page, err := writeOpenPage(folder, link)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(page)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("the page: %v %v", info, err)
		}
		data, _ := os.ReadFile(page)
		escaped := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;").Replace(link)
		if !strings.Contains(string(data), `content="0;url=`+escaped+`"`) || strings.Contains(string(data), "<c>") {
			t.Errorf("the page for %s: %s", link, data)
		}
	}
}
