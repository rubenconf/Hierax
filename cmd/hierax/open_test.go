package main

import (
	"net/http"
	"strings"
	"testing"

	"hierax/internal/panel"
)

func TestTheChatDoesNotNeedTheKey(t *testing.T) {
	for _, name := range []string{"LocalAppData", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(name, t.TempDir())
	}
	l, _, err := panel.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	p := panel.New(l, "")
	srv := &http.Server{Handler: p}
	go srv.Serve(l)
	defer srv.Close()
	_, key, _ := strings.Cut(p.Address(), "#")
	name, forget, err := hideAddress(p.Address())
	if err != nil || strings.Contains(name, key) || !isMap(name) {
		t.Fatalf("name = %q, %v", name, err)
	}
	if _, _, err := command([]string{"clear", name}); err != nil {
		t.Errorf("the name should be enough: %v", err)
	}
	forget()
	if _, _, err := command([]string{"clear", name}); err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("a closed map does not answer: %v", err)
	}
	for _, other := range []string{"map-", "map-x", "map-../a", "map-99999", "http://127.0.0.1:3000", "src"} {
		if isMap(other) {
			t.Errorf("%q is not a map", other)
		}
	}
}
