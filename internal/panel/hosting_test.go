package panel

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type noNames struct{}

func (noNames) LookupHost(_ context.Context, h string) ([]string, error) {
	if h == "api.pay.example" {
		return []string{"10.0.0.9"}, nil
	}
	if net.ParseIP(h) != nil {
		return []string{h}, nil
	}
	return nil, errors.New("no")
}
func (noNames) LookupAddr(context.Context, string) ([]string, error) { return nil, errors.New("no") }
func (noNames) LookupTXT(context.Context, string) ([]string, error)  { return nil, errors.New("no") }
func (noNames) LookupCNAME(context.Context, string) (string, error)  { return "", errors.New("no") }

func TestHosting(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	project := t.TempDir()
	os.WriteFile(filepath.Join(project, "package.json"), []byte(`{"dependencies":{"express":"4"}}`), 0o600)
	os.WriteFile(filepath.Join(project, "app.js"), []byte("const app = require('express')();\napp.get('/pay', () => fetch('https://api.pay.example/v1'));"), 0o600)
	p := New(l, "")
	p.names = noNames{}
	ready(t, p, project)
	defer p.Erase()
	if p.status.Hosts != nil {
		t.Error("nothing is asked until someone wants it")
	}
	if text, err := p.LookBehind(t.Context()); err != nil || !strings.Contains(text, "api.pay.example: on a private network") || p.status.Hosts["api.pay.example"].Name == "" {
		t.Errorf("%v\n%s", err, text)
	}
	if err := p.Knock(t.Context(), "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := p.Knock(t.Context(), "127.0.0.2"); err == nil {
		t.Error("one server at a time")
	}
	if p.knocking() == "" {
		t.Error("it says how it goes")
	}
	p.mu.Lock()
	stop := p.stop
	p.mu.Unlock()
	stop()
	for end := time.Now().Add(20 * time.Second); p.knocking() != ""; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it does not stop")
		}
	}
	if s := p.status.Scans; len(s) != 1 || !s[0].Done || len(s[0].Notes) == 0 {
		t.Errorf("%+v", s)
	}
}
