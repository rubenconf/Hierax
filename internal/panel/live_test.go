package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	project := t.TempDir()
	for _, n := range []string{"clock.h", "clock.cpp"} {
		b, _ := os.ReadFile("../calls/testdata/" + n)
		os.WriteFile(filepath.Join(project, n), b, 0o600)
	}
	p := New(l, filepath.Join(t.TempDir(), "maps"))
	ready(t, p, project)
	defer p.Erase()
	if said, err := p.Show("system"); err != nil || !p.status.Whole || !strings.Contains(said, "Control") {
		t.Errorf("the system of a desktop program is all of it: %v %s", err, said)
	}
	if _, err := p.Highlight("Save", "Disk"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(project, "clock.cpp")
	b, _ := os.ReadFile(file)
	text := strings.Replace(string(b), "d.disk.write(", "d.disk.full(); d.disk.write(", 1)
	if text == string(b) {
		t.Fatal("the test changes nothing")
	}
	os.WriteFile(file, []byte(text), 0o600)
	started := time.Now()
	for {
		p.mu.Lock()
		e := p.status
		p.mu.Unlock()
		if len(e.Changes) > 0 {
			if c := e.Changes[0]; c.What != "changed" || c.Name != "Control.save()" || c.Node != "Control" || !c.Fresh {
				t.Errorf("change = %+v", c)
			}
			if e.Painted == nil {
				t.Error("what the chat had marked is lost")
			}
			break
		}
		if time.Since(started) > 5*time.Second {
			t.Fatal("the change is not seen")
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Log("seen in", time.Since(started))
	p.Seen()
	if len(p.status.Changes) > 0 {
		t.Error("they are still there")
	}
	os.WriteFile(filepath.Join(project, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0o600)
	for started = time.Now(); ; time.Sleep(20 * time.Millisecond) {
		p.mu.Lock()
		there := p.status.System
		p.mu.Unlock()
		if there {
			break
		}
		if time.Since(started) > 5*time.Second {
			t.Fatal("the new file of Docker is not seen")
		}
	}
}
