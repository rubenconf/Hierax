package saved

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hierax/internal/drawing"
	"hierax/internal/network"
)

func TestSave(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "maps")
	d := &drawing.Drawing{
		Nodes: []drawing.Node{{ID: "Clock", Name: "Clock", Place: &drawing.Place{Column: 2, Row: -1.5}, Evidence: []drawing.Fact{{Text: "Clock", Site: "clock.cpp:3", Says: "invented-comment"}}}},
		Flows: []drawing.Flow{{From: "phone", To: "Clock", Sites: []string{"clock.cpp:9"},
			Code:    []drawing.Chunk{{Text: "invented-code();"}},
			Network: &network.Server{Template: "https://{ip}:1/", Address: "https://10.1.2.3:1/"}}},
		Journeys: []drawing.Journey{{Steps: []drawing.Step{{Says: "invented-comment"}}}},
	}
	if err := Save(folder, "x/My Shop", d, [][2]string{{"Save", "Disk"}}, Kept{}); err != nil {
		t.Fatal(err)
	}
	if err := Save(folder, "y/My Shop", d, nil, Kept{}); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(folder, "my-shop-*.json"))
	if len(files) != 2 {
		t.Fatalf("two projects with the same name = %v", files)
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if s := string(b); strings.Contains(s, "invented") || strings.Contains(s, "10.1.2.3") || !strings.Contains(s, "clock.cpp:9") {
			t.Errorf("saved = %s", s)
		}
	}
	if d.Flows[0].Code[0].Text == "" || d.Flows[0].Network.Address != "https://10.1.2.3:1/" || d.Nodes[0].Evidence[0].Says == "" {
		t.Error("saving changes the drawing on screen")
	}
	m := Load(folder, "x/My Shop")
	if m == nil || *m.Drawing.Nodes[0].Place != (drawing.Place{Column: 2, Row: -1.5}) || m.Asked[0] != [2]string{"Save", "Disk"} {
		t.Fatalf("loaded = %+v", m)
	}
	if Load(folder, "other") != nil {
		t.Error("a map that does not exist")
	}

	if err := Delete(folder, "x/My Shop"); err != nil || Load(folder, "x/My Shop") != nil || Load(folder, "y/My Shop") == nil {
		t.Errorf("deleting one: %v", err)
	}
}

func TestLoad_brokenFile(t *testing.T) {
	folder := t.TempDir()
	for _, s := range []string{"{", `{"format":99,"drawing":{}}`, `{"format":1}`} {
		os.WriteFile(file(folder, "x"), []byte(s), 0o600)
		if Load(folder, "x") != nil {
			t.Errorf("%s should be ignored", s)
		}
	}
}
