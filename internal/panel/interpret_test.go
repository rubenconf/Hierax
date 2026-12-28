package panel

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hierax/internal/llm"
	"hierax/internal/report"
	"hierax/internal/saved"
)

type reader struct{ answer string }

func (reader) Name() string    { return "reader" }
func (reader) Company() string { return "" }
func (r reader) Ask(context.Context, string, string, string) ([]byte, error) {
	return []byte(r.answer), nil
}

func TestInterpret(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "main.rs")
	os.WriteFile(file, []byte("fn main() {\n    let l = bind(\"0.0.0.0:3000\");\n    ask(\"https://api.shop.org/x\");\n}\n"), 0o600)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	folder := t.TempDir()
	saved.SetModel(folder, withoutModel)
	p := New(l, folder)
	p.models = func() []llm.Model {
		return []llm.Model{reader{`{"answers":[{"number":1,"kind":"port"},{"number":2,"kind":"table"}]}`}}
	}
	until := func(what string, f func() bool) {
		t.Helper()
		for range 100 {
			p.mu.Lock()
			ok := f()
			p.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("it did not get to: " + what)
	}
	p.Analyze(d)
	defer p.Erase()
	until("the map", func() bool { return p.status.Phase == "ready" && p.status.Unread != nil })
	if u := p.status.Unread; u == nil || u.Languages[0] != "Rust" || u.Left != 1 || len(u.Found) != 0 {
		t.Fatalf("Rust is only read in part: %+v", u)
	}
	if err := p.Interpret("another"); err == nil || !strings.Contains(err.Error(), "reader") {
		t.Error("only one that was chosen from the list:", err)
	}
	if err := p.Interpret("reader"); err != nil {
		t.Fatal(err)
	}
	until("the interpretation", func() bool { return p.status.Unread.By == "" })
	u := p.status.Unread
	if len(u.Found) != 1 || u.Found[0].What != "3000" || u.Discarded != 1 || u.Left != 0 {
		t.Errorf("%+v", u)
	}
	if err := p.Note("talks", "https://api.shop.org/x", "main.rs:3", ""); err != nil {
		t.Error(err)
	}
	if err := p.Note("talks", "https://evil.shop.org", "main.rs:3", ""); err == nil {
		t.Error("that address is not in the code")
	}
	p.mu.Lock()
	r := p.withInterpreted()
	p.mu.Unlock()
	if len(r.Doors) != 1 || !r.Doors[0].Guessed || r.Doors[0].Network.Can != "maybe" || len(r.Exits) != 1 || r.Exits[0].Host != "api.shop.org" || !r.Exits[0].Guessed {
		t.Errorf("on the network: %+v", r)
	}
	if s := u.text(); !strings.Contains(s, "opens the port 3000 (main.rs:2) [by reader]") {
		t.Error(s)
	}
	os.WriteFile(file, []byte("\nfn main() {\n    ask(\"https://api.shop.org/x\");\n}\n"), 0o600)
	until("the change", func() bool {
		u := p.status.Unread
		return u != nil && len(u.Found) == 1 && u.Found[0].Site == "main.rs:3" && u.Left == 1
	})
}

func TestLimitsAreToldToTheChat(t *testing.T) {
	p := &Panel{}
	if s := p.limits(); s != "" {
		t.Errorf("without a report: %q", s)
	}
	p.status.Report = &report.Report{Notices: []string{"11 calls are not drawn."}}
	if s := p.limits(); !strings.Contains(s, "- 11 calls are not drawn.") {
		t.Errorf("the limits are missing: %q", s)
	}
}
