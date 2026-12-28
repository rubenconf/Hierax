package drawing

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"hierax/internal/code"
)

func TestPaint_realPath(t *testing.T) {
	h := clock(t)
	base := h.Sketch()
	_, d, err := h.Paint(base, "Save", "Disk")
	if err != nil {
		t.Fatal(err)
	}
	p := d.Path.Steps
	if end := p[len(p)-1]; end.Function != "Disk.write()" || end.Site != "clock.cpp:21" || !end.Sometimes {
		t.Errorf("steps = %+v", p)
	}
	for _, x := range p {
		if x.Node == "" && h.id(t, x.Ref) != "" {
			t.Errorf("%s was left out of the drawing", x.Function)
		}
	}
	if base.Path != nil {
		t.Error("marking must not change the original drawing")
	}
	if s := d.Path.AsText(d); !strings.Contains(s, "Disk.write() (clock.cpp:21) [only on a condition]") {
		t.Errorf("text = %s", s)
	}
}

func TestPaint_neverInvents(t *testing.T) {
	h := clock(t)
	d := h.Sketch()
	for _, c := range [][3]string{{"Disk", "Window", "no call"}, {"Disk", "Mars", "was not found"}, {"", "", "say what"}} {
		if _, _, err := h.Paint(d, c[0], c[1]); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s → %s: %v", c[0], c[1], err)
		}
	}
}

func TestPaint_withoutCalls(t *testing.T) {
	r := &code.Result{}
	h := FromCode(r, "x")
	d := &Drawing{Nodes: []Node{{ID: "a", Name: "Start"}, {ID: "b", Name: "Orders"}, {ID: "c", Name: "Table"}},
		Flows: []Flow{{From: "a", To: "b", Seen: true}, {From: "b", To: "c"}}}
	_, p, err := h.Paint(d, "start", "table")
	if err != nil || len(p.Path.Steps) != 3 || !p.Path.Steps[2].Unsure {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, _, err := h.Paint(d, "table", "start"); err == nil {
		t.Error("there is no way back")
	}
}

func TestAsText_noIP(t *testing.T) {
	h := withNetwork(t)
	if s := h.AsText(h.Sketch()); !strings.Contains(s, "CONNECTIONS") || !strings.Contains(s, "clock.cpp:") {
		t.Errorf("text = %s", s)
	}
}

func TestJoin_movesNothing(t *testing.T) {
	h := clock(t)
	d := h.Sketch()
	d.Nodes = slices.DeleteFunc(d.Nodes, func(n Node) bool { return n.ID == "Disk" })
	h.check(d)
	d.Put(map[string]Place{"Window": {1, 2.5}})
	base, _, err := h.Paint(d, "Save", "Disk")
	if err != nil {
		t.Fatal(err)
	}
	if len(base.Nodes) != len(d.Nodes)+1 || base.Nodes[len(d.Nodes)].ID != "Disk" {
		t.Fatalf("nodes = %+v", base.Nodes)
	}
	for i, n := range d.Nodes {
		if base.Nodes[i].ID != n.ID || base.Nodes[i].Name != n.Name || (n.Place == nil) != (base.Nodes[i].Place == nil) {
			t.Errorf("%s changed: %+v", n.ID, base.Nodes[i])
		}
	}
	if p := base.Places()["Window"]; p != (Place{1, 2.5}) {
		t.Errorf("place = %+v", p)
	}
	if a, b := h.Join(base), h.Join(base); !reflect.DeepEqual(a, b) || !reflect.DeepEqual(a.Journeys, base.Journeys) {
		t.Error("joining twice changes the drawing")
	}
}
