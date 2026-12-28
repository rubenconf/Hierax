package panel

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"hierax/internal/llm"
)

type outsider struct{ noModel }

func (outsider) Name() string    { return "outsider" }
func (outsider) Company() string { return "Far" }

func TestModelInUse(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	folder := t.TempDir()
	open := func(ms ...llm.Model) (*Panel, string) {
		p := New(l, folder)
		p.models = func() []llm.Model { return ms }
		return p, p.inUse(names(ms))
	}
	local := reader{}
	if _, m := open(outsider{}); m != "" {
		t.Errorf("one from outside is not used without choosing it: %q", m)
	}
	p, m := open(outsider{}, local)
	if m != local.Name() {
		t.Errorf("by default, the one of this computer: %q", m)
	}
	if p.Use("another") == nil {
		t.Error("only one of the list")
	}
	if err := p.Use("outsider"); err != nil {
		t.Fatal(err)
	}
	if _, m := open(outsider{}, local); m != "outsider" {
		t.Errorf("the chosen one is remembered: %q", m)
	}
	if _, m := open(local); m != local.Name() {
		t.Errorf("if it is not there, the one of this computer: %q", m)
	}
	os.Remove(filepath.Join(folder, "settings.json"))
	p = New(l, folder)
	p.ReadByChat()
	if m := p.inUse(names([]llm.Model{outsider{}, local})); m != "" {
		t.Errorf("opened from a chat, its model is enough: %q", m)
	}
	p.Use("")
	if _, m := open(outsider{}, local); m != "" {
		t.Errorf("without a model is remembered too: %q", m)
	}
}
