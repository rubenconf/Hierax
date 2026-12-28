package drawing

import (
	"context"
	"os"
	"testing"

	"hierax/internal/calls"
	"hierax/internal/code"
)

func clock(t *testing.T) *Facts {
	t.Helper()
	var as []calls.File
	for _, n := range []string{"clock.h", "clock.cpp"} {
		b, err := os.ReadFile("../calls/testdata/" + n)
		if err != nil {
			t.Fatal(err)
		}
		as = append(as, calls.File{Path: n, Text: string(b)})
	}
	return FromCode(&code.Result{Program: calls.Read(as)}, "clock")
}

func TestDraw_calls(t *testing.T) {
	h := clock(t)
	d, err := Draw(context.Background(), stub{drawing: Drawing{
		Nodes: []Node{
			{ID: "disk", Kind: "data", Refs: []string{h.id(t, "Disk")}},
			{ID: "window", Kind: "screen", Refs: []string{h.id(t, "Window")}},
			{ID: "control", Kind: "backend", Refs: []string{h.id(t, "Control")}},
			{ID: "start", Kind: "start", Refs: []string{h.id(t, "clock")}},
		},
		Flows: []Flow{{From: "disk", To: "window", Carries: "invented"}},
		Journeys: []Journey{{Name: "Save is pressed", When: h.id(t, "used «Save» in Window"), Steps: []Step{
			{Ref: h.id(t, "Disk.write()"), What: "Writes."},
			{Ref: h.id(t, "Control.save()"), What: "Decides."},
			{Ref: h.id(t, "Control.check()"), What: "Not reached from the button."},
			{Ref: "F999", What: "Does not exist."},
		}}},
	}}, h, false, func(*Drawing) {})
	if err != nil {
		t.Fatal(err)
	}
	p := d.Journeys[0].Steps
	if len(p) != 2 || p[0].Function != "Control.save()" || p[0].CameFrom != "window" || p[1].CameFrom != "control" || !p[1].Sometimes || p[1].Site != "clock.cpp:21" {
		t.Errorf("steps = %+v", p)
	}
	if d.Discarded != 2 {
		t.Errorf("discarded = %d", d.Discarded)
	}
	for _, f := range d.Flows {
		if f.From == "disk" {
			t.Error("the lines come from the code, not from the model")
		}
	}
	level := map[string]int{}
	for _, n := range d.Nodes {
		level[n.ID] = n.Level
	}
	if level["start"] != 0 || level["window"] != 1 || level["control"] != 2 || level["disk"] != 3 {
		t.Errorf("levels = %v", level)
	}
}

func TestSketch_calls(t *testing.T) {
	if d := clock(t).Sketch(); len(d.Nodes) < 3 || len(d.Flows) == 0 || d.Nodes[0].Kind != "start" {
		t.Errorf("sketch = %+v", d)
	}
}
