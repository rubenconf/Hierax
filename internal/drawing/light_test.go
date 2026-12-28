package drawing

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"hierax/internal/code"
	"hierax/internal/network"
)

type tiny struct {
	reply string
	fails error
}

func (tiny) Name() string    { return "tiny" }
func (tiny) Company() string { return "" }
func (p tiny) Ask(context.Context, string, string, string) ([]byte, error) {
	return []byte(p.reply), p.fails
}

func TestSketch_alwaysTheSame(t *testing.T) {
	firstOf := clock(t).Sketch()
	for range 20 {
		if d := clock(t).Sketch(); !reflect.DeepEqual(firstOf, d) {
			t.Fatalf("the same code gave a different drawing:\n%+v\n%+v", firstOf, d)
		}
	}
}

func TestDraw_localOnlyExplains(t *testing.T) {
	sketch, updates := clock(t).Sketch(), 0
	d, err := Draw(context.Background(), tiny{`{"what":"Does something useful.","name":"Do something"}`, nil}, clock(t), false, func(*Drawing) { updates++ })
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Flows, sketch.Flows) || len(d.Nodes) != len(sketch.Nodes) {
		t.Error("a local model cannot change the pieces or the connections")
	}
	for i, n := range d.Nodes {
		if n.ID != sketch.Nodes[i].ID || (n.Name == "Do something") != (i == 0) || n.What != "Does something useful." {
			t.Errorf("node = %+v", n)
		}
	}
	if updates < len(d.Nodes) {
		t.Errorf("%d updates for %d pieces", updates, len(d.Nodes))
	}
	if _, err := Draw(context.Background(), tiny{"", errors.New("off")}, clock(t), false, func(*Drawing) {}); err == nil {
		t.Error("if the model never answers, it must be said")
	}
}

func TestSketch_whatIsMissing(t *testing.T) {
	d := clock(t).Sketch()
	if d.Total == 0 || d.Missing == nil {
		t.Fatalf("total %d, missing %v", d.Total, d.Missing)
	}
	quoted := map[string]bool{}
	for _, n := range d.Nodes {
		for _, r := range n.Refs {
			quoted[r] = true
		}
	}
	if len(quoted)+len(d.Missing) != d.Total {
		t.Errorf("%d drawn and %d left out, of %d", len(quoted), len(d.Missing), d.Total)
	}
}

func TestSketch_portWithoutModel(t *testing.T) {
	h := withNetwork(t)
	h.network = network.Read([]network.File{{Path: "clock.cpp", Text: "httplib::Server server;\nserver.Get(\"/greet\", wrap(greet));\nserver.listen(\"0.0.0.0\", 8080);"}}, "10.0.0.7")
	if len(h.network) != 1 {
		t.Fatalf("network = %+v", h.network)
	}
	h.edges = append(h.edges, code.Snippet{File: "clock.cpp", FirstLine: 1, Lines: []string{`av_find_input_format("dshow");`}})
	shapes := map[string]bool{}
	d := h.Sketch()
	for _, n := range d.Nodes {
		shapes[n.Shape] = true
	}
	if !shapes["computer"] || !shapes["camera"] {
		t.Errorf("shapes = %v", shapes)
	}
	for _, f := range d.Flows {
		if f.Network != nil {
			if b, _ := json.Marshal(f.Network); !strings.Contains(string(b), "/greet") || f.From != "outside-net-0" {
				t.Errorf("flow = %+v", f)
			}
			if strings.Contains(h.Code(), "10.0.0.7") {
				t.Error("this computer's IP is not sent to the model")
			}
			return
		}
	}
	t.Error("the connection through the port is missing")
}
