package panel

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"hierax/internal/drawing"
	"hierax/internal/llm"
)

func ready(t *testing.T, p *Panel, folder string) *drawing.Drawing {
	t.Helper()
	p.models = func() []llm.Model { return nil }
	p.Analyze(folder)
	for range 200 {
		p.mu.Lock()
		e := p.status
		p.mu.Unlock()
		if e.Phase == "ready" {
			return e.Drawing
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("it does not finish")
	return nil
}

func TestSavedMap(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	project, maps := t.TempDir(), filepath.Join(t.TempDir(), "maps")
	for _, n := range []string{"clock.h", "clock.cpp"} {
		b, _ := os.ReadFile("../calls/testdata/" + n)
		os.WriteFile(filepath.Join(project, n), b, 0o600)
	}
	p := New(l, maps)
	d := ready(t, p, project)
	places := map[string]drawing.Place{}
	for i, n := range d.Nodes {
		places[n.ID] = drawing.Place{Column: i, Row: float64(i) / 2}
	}
	p.Place(places)
	p.Place(map[string]drawing.Place{"Window": {Column: 99}})
	if _, err := p.Highlight("Save", "Disk"); err != nil {
		t.Fatal(err)
	}

	os.WriteFile(filepath.Join(project, "new.cpp"), []byte("#include \"clock.h\"\nclass Alarm { public: void ring() { disk.write(\"x\"); disk.full(); } app::Disk disk{1}; };\n"), 0o600)
	p = New(l, maps)
	d = ready(t, p, project)
	for _, n := range d.Nodes {
		if was, known := places[n.ID]; known && (n.Place == nil || *n.Place != was) {
			t.Errorf("%s has moved: %v", n.ID, n.Place)
		}
		delete(places, n.ID)
	}
	if len(places) > 0 || len(p.asked) != 1 {
		t.Errorf("lost: %v, asked = %v", places, p.asked)
	}
	p.Erase()
	if f, _ := filepath.Glob(maps + "/*.json"); len(f) != 1 {
		t.Errorf("closing must not delete the map: %v", f)
	}
}
