package main

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"hierax/internal/panel"
)

func TestCommand(t *testing.T) {
	l, _, err := panel.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	p := panel.New(l, "")
	srv := &http.Server{Handler: p}
	go srv.Serve(l)
	defer srv.Close()
	dir := p.Address()
	if _, _, err := command([]string{"map", dir}); err == nil {
		t.Error("with nothing analyzed there is no map")
	}
	project := t.TempDir()
	for _, n := range []string{"clock.h", "clock.cpp"} {
		b, _ := os.ReadFile("../../internal/calls/testdata/" + n)
		os.WriteFile(project+"/"+n, b, 0o600)
	}
	p.Analyze(project)
	var text string
	for range 100 {
		if text, _, err = command([]string{"paint", dir, "Save", "Disk"}); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(text, "Disk.write()") {
		t.Errorf("paint = %q, %v", text, err)
	}
	if _, _, err := command([]string{"clear", dir}); err != nil {
		t.Error(err)
	}
	defer func() {
		if _, _, err := command([]string{"forget", dir}); err != nil {
			t.Error(err)
		}
		if text, _, err := command([]string{"map", dir}); err == nil {
			t.Errorf("after forgetting there is no map: %s", text)
		}
	}()
	for _, bad := range []string{strings.Split(dir, "#")[0], "http://example.com/#x", dir + "x"} {
		if _, ok, err := command([]string{"map", bad}); !ok || err == nil {
			t.Errorf("%s should not be valid", bad)
		}
	}
	if _, ok, _ := command([]string{"a-folder"}); ok {
		t.Error("a folder is not a command")
	}
}

func TestChangesOfAFolder(t *testing.T) {
	text, ok, err := command([]string{"changes", t.TempDir()})
	if !ok || err == nil || text != "" {
		t.Errorf("without git there is nothing to compare with: %q, %v, %v", text, ok, err)
	}
}
