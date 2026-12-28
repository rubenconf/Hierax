package panel

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hierax/internal/drawing"
)

func TestWhatIsInterpretedIsDrawnInSystem(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	project := t.TempDir()
	os.MkdirAll(filepath.Join(project, "api"), 0o700)
	os.WriteFile(filepath.Join(project, "api", "Dockerfile"), []byte("FROM debian:12\n"), 0o600)
	os.WriteFile(filepath.Join(project, "api", "main.rs"), []byte("const SPEECH: &str = \"https://api.speech.example/v1\";\nfn main() {\n    ask(SPEECH);\n}\n"), 0o600)
	p := New(l, "")
	p.names = noNames{}
	ready(t, p, project)
	defer p.Erase()
	for range 200 {
		if _, err = p.Pending(); err == nil {
			break
		}
	}
	drawn := func() bool {
		return slices.ContainsFunc(p.system().Nodes, func(n drawing.Node) bool { return n.ID == "exit-api.speech.example" })
	}
	if drawn() {
		t.Fatal("it was already known: the test proves nothing")
	}
	before := p.status.Reading
	if err := p.Note("talks", "https://api.speech.example/v1", "api/main.rs:1", ""); err != nil {
		t.Fatal(err)
	}
	if !drawn() || p.status.Reading == before {
		t.Errorf("what was interpreted is not drawn: %+v", p.system().Nodes)
	}
}
