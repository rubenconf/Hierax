package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hierax/internal/llm"
)

func TestListen(t *testing.T) {
	a, changed, err := Listen(0)
	if err != nil || changed {
		t.Fatal(err, changed)
	}
	defer a.Close()
	dir := a.Addr().(*net.TCPAddr)
	if !dir.IP.IsLoopback() || dir.Port == 0 {
		t.Fatalf("address %v", dir)
	}
	b, changed, err := Listen(dir.Port)
	if err != nil || !changed || b.Addr().(*net.TCPAddr).Port == dir.Port {
		t.Fatalf("with the port taken: %v %v", changed, err)
	}
	b.Close()
}

type noModel struct{}

func (noModel) Name() string    { return "test" }
func (noModel) Company() string { return "" }
func (noModel) Ask(context.Context, string, string, string) ([]byte, error) {
	return nil, errors.New("model off")
}

func TestPanel(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}

	maps := filepath.Join(t.TempDir(), "maps")
	p := New(l, maps)
	p.models = func() []llm.Model { return []llm.Model{noModel{}} }
	srv := &http.Server{Handler: p}
	go srv.Serve(l)
	defer srv.Close()
	send := func(method, route, payload string, change func(*http.Request)) (int, string) {
		t.Helper()
		r, _ := http.NewRequest(method, "http://"+p.host+route, strings.NewReader(payload))
		r.Header.Set("X-Hierax", p.accessKey)
		if change != nil {
			change(r)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	noKey := func(r *http.Request) { r.Header.Del("X-Hierax") }
	for _, route := range []string{"/erase", "/analyze", "/draw", "/places"} {
		if c, _ := send("POST", route, "{}", noKey); c != 403 {
			t.Errorf("%s without a key: %d", route, c)
		}
	}
	if c, _ := send("GET", "/facts", "", noKey); c != 403 {
		t.Errorf("facts without a key: %d", c)
	}
	if c, _ := send("GET", "/state", "", noKey); c != 403 {
		t.Errorf("state without a key: %d", c)
	}
	if c, _ := send("GET", "/", "", func(r *http.Request) { r.Host = "bad.test" }); c != 403 {
		t.Errorf("another server name: %d", c)
	}
	if c, b := send("GET", "/", "", noKey); c != 200 || strings.Contains(b, p.accessKey) {
		t.Errorf("the page fails or contains the key: %d", c)
	}

	d := t.TempDir()
	os.WriteFile(filepath.Join(d, ".env"), []byte("DB_PASSWORD=invented-value"), 0o600)
	os.WriteFile(filepath.Join(d, "index.php"), []byte("<?php getenv('DB_PASSWORD'); query('SELECT a FROM clients');"), 0o600)
	send("POST", "/analyze", `{"destination":"`+filepath.ToSlash(d)+`"}`, nil)
	wait := func(text string) string {
		t.Helper()
		for range 100 {
			if _, b := send("GET", "/state", "", nil); strings.Contains(b, text) {
				return b
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s does not arrive", text)
		return ""
	}
	b := wait(`"ready"`)
	if !strings.Contains(b, "clients") || strings.Contains(b, "invented") {
		t.Fatalf("state: %s", b)
	}
	if c, _ := send("POST", "/draw", `{"model":"other"}`, nil); c != 409 {
		t.Errorf("unknown model: %d", c)
	}
	if _, h := send("GET", "/facts", "", nil); !strings.Contains(h, "clients") || strings.Contains(h, "invented") {
		t.Errorf("facts: %s", h)
	}
	send("POST", "/draw", `{"model":"test"}`, nil)
	if b = wait("model off"); !strings.Contains(b, "clients") {
		t.Error("if the model fails, the sketch must be kept")
	}
	saved := func() int { f, _ := filepath.Glob(maps + "/*.json"); return len(f) }
	if saved() != 1 {
		t.Error("the map is not saved")
	}
	send("POST", "/erase", "", nil)
	if saved() != 0 {
		t.Error("erasing the data leaves the saved map")
	}
	if _, b = send("GET", "/state", "", nil); strings.Contains(b, "clients") || !strings.Contains(b, `"empty"`) {
		t.Errorf("not erased: %s", b)
	}
}

func TestAnalyze_noNullLists(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, folder := range []string{t.TempDir(), "../code/testdata/other", "../code/testdata/shop", "../code/testdata/vanilla"} {
		p := New(l, "")
		p.models = func() []llm.Model { return nil }
		p.Analyze(folder)
		var b []byte
		for range 200 {
			p.mu.Lock()
			b, _ = json.Marshal(p.status)
			p.mu.Unlock()
			if strings.Contains(string(b), `"ready"`) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !strings.Contains(string(b), `"ready"`) || strings.Contains(string(b), "null") {
			t.Errorf("%s: %s", folder, b)
		}
	}
}

func TestWhere(t *testing.T) {
	folder := t.TempDir()
	file := folder + "/README.md"
	os.WriteFile(file, nil, 0o600)
	for s, want := range map[string]string{folder: folder, file: "", "http://localhost:8000": "http://localhost:8000", "shop.example.com": "https://shop.example.com", "example.com/app": "https://example.com/app", "github.com/a/b": "https://github.com/a/b", "git@example.com:a/b.git": "git@example.com:a/b.git", "map": "", "none/there": ""} {
		if got, err := Where(s); got != want || (err == nil) != (want != "") {
			t.Errorf("%s: %q, %v", s, got, err)
		}
	}
}
