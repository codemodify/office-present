package e2e

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/codemodify/office-present/deckapi"
	"goframework.io/app-plugin/apptest"
	client "goframework.io/app-plugin/client"
)

// TestOnlyTheUserComesIn (goframework R112): the socket admits the user's
// programs without a token, and refuses a wrong one; the ws:// listener,
// which every user of the machine reaches, admits only a client presenting
// the token of office-presentd.token (made only the user may read it)
// or one of Config.Tokens; no token or a wrong one is refused.
func TestOnlyTheUserComesIn(t *testing.T) {
	binary, places, port := apptest.Build(t, "../daemon"), apptest.NewPlaces(t), apptest.Address(t)
	settings := filepath.Join(places.Config, "office-present", "office-presentd.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"tokens": {"a-token-given-by-hand": "laptop"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	socket, websocket, _ := daemon(t, binary, places, port)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	file := filepath.Join(places.Runtime, "office-present", deckapi.TokenFile)
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the token file: %v %v", info, err)
	}
	token := readToken(t, places)
	for _, each := range []struct {
		name, address, token string
		admitted             bool
	}{
		{"the socket, no token", socket, "", true},
		{"the socket, a wrong token", socket, "guessed", false},
		{"ws://, no token", websocket, "", false},
		{"ws://, a wrong token", websocket, "guessed", false},
		{"ws://, the token file's", websocket, token, true},
		{"ws://, one of Config.Tokens", websocket, "a-token-given-by-hand", true},
	} {
		connecting, stop := context.WithTimeout(ctx, 10*time.Second)
		connection, err := client.Connect(connecting, client.Options{Address: each.address, Name: "e2e", Version: "test", Token: each.token})
		stop()
		if each.admitted != (err == nil) {
			t.Errorf("%s: %v, admitted %v", each.name, err, err == nil)
		}
		if err == nil {
			if _, err := deckapi.NewPresentations(connection).State(ctx); err != nil {
				t.Errorf("%s: a call: %v", each.name, err)
			}
			connection.Close()
		}
	}
}
