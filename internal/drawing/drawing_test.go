package drawing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hierax/internal/code"
	"hierax/internal/web"
)

type stub struct {
	drawing Drawing
	err     error
}

func (stub) Name() string    { return "test model" }
func (stub) Company() string { return "Test" }
func (f stub) Ask(context.Context, string, string, string) ([]byte, error) {
	b, _ := json.Marshal(f.drawing)
	return b, f.err
}

func shop(t *testing.T) *Facts {
	t.Helper()
	r, err := code.Analyze(context.Background(), "../code/testdata/shop")
	if err != nil {
		t.Fatal(err)
	}
	r.Program = nil
	return FromCode(r, "shop")
}

func (h *Facts) id(t *testing.T, text string) string {
	t.Helper()
	for _, x := range h.list {
		if x.Text == text {
			return x.ID
		}
	}
	t.Fatalf("fact %q is missing", text)
	return ""
}

func TestDraw(t *testing.T) {
	h := shop(t)
	start, listAll := h.id(t, "start"), h.id(t, "GET /products")
	ask, asked := h.id(t, "POST /orders"), h.id(t, "orders")
	d, err := Draw(context.Background(), stub{drawing: Drawing{
		Nodes: []Node{
			{ID: "cover", Kind: "screen", Name: "Cover", Refs: []string{start, "V99"}},
			{ID: "buy", Kind: "backend", Name: "Buy", Weight: 99, Refs: []string{ask, listAll, ask}},
			{ID: "orders", Kind: "data", Name: "Orders", Refs: []string{asked}},
			{ID: "invented", Kind: "external", Name: "Invented", Refs: []string{"P77"}},
			{ID: "odd", Kind: "other", Name: "Unknown kind", Refs: []string{listAll}},
		},
		Flows: []Flow{
			{From: "cover", To: "buy", Carries: "chosen products"},
			{From: "buy", To: "orders", Carries: "order"},
			{From: "cover", To: "orders", Carries: "direct jump"},
			{From: "orders", To: "buy", Carries: "no call"},
			{From: "buy", To: "invented", Carries: "nothing"},
		},
		Journeys: []Journey{{Name: "Buy", Steps: []Step{{Ref: "cover"}, {Ref: "invented"}, {Ref: "buy"}, {Ref: "orders"}}}},
	}}, h, false, func(*Drawing) {})
	if err != nil {
		t.Fatal(err)
	}

	if len(d.Nodes) != 3 || len(d.Nodes[0].Evidence) != 1 || len(d.Nodes[1].Evidence) != 2 || d.Nodes[1].Weight != 5 {
		t.Errorf("nodes = %+v", d.Nodes)
	}
	if len(d.Flows) != 3 {
		t.Fatalf("a screen does not reach the data without going through the backend: %+v", d.Flows)
	}
	if f := d.Flows[0]; !f.Seen || strings.Join(f.Evidence, ",") != "POST /orders,GET /products" && strings.Join(f.Evidence, ",") != "GET /products,POST /orders" {
		t.Errorf("connection with backing = %+v", f)
	}
	if !d.Flows[1].Seen || d.Flows[2].Seen {
		t.Errorf("what is not in the code must be left as inferred: %+v", d.Flows)
	}
	if p := d.Journeys[0].Steps; len(p) != 3 || p[2].Node != "orders" || p[2].CameFrom != "buy" {
		t.Errorf("journey = %+v", p)
	}
	if d.Discarded != 4 || d.Author != "test model" {
		t.Errorf("discarded = %d, author = %q", d.Discarded, d.Author)
	}
}

func TestDraw_withoutBacking(t *testing.T) {
	h := shop(t)
	if _, err := Draw(context.Background(), stub{drawing: Drawing{Nodes: []Node{{ID: "a", Kind: "data", Refs: []string{"T99"}}}}}, h, false, func(*Drawing) {}); err == nil {
		t.Error("a drawing without real facts must not be accepted")
	}
	if _, err := Draw(context.Background(), stub{err: errors.New("no connection")}, h, false, func(*Drawing) {}); err == nil {
		t.Error("the model's error was lost")
	}
}

func TestText(t *testing.T) {
	text := shop(t).Text()
	for _, x := range []string{"POST /orders", "tables:", "calls:", "laravel/framework", "job SaveMessage"} {
		if !strings.Contains(text, x) {
			t.Errorf("missing %q in:\n%s", x, text)
		}
	}
	for _, x := range []string{"testdata", "<?php", "SELECT", "$this"} {
		if strings.Contains(text, x) {
			t.Errorf("%q must not appear", x)
		}
	}
}

func TestFromWeb(t *testing.T) {
	d := FromWeb(&web.Result{Routes: []web.Route{
		{Route: "/", State: 200, Format: "text/html", Group: "used"},
		{Route: "/api/orders", State: 200, Format: "application/json", Group: "used", SeenIn: []string{"/", "/app.js"}},
		{Route: "/nothing", State: 404, Group: "no-signs"},
	}}, "web").Sketch()
	if len(d.Nodes) != 3 || len(d.Flows) != 2 {
		t.Errorf("sketch = %+v", d)
	}
}

func TestSketch(t *testing.T) {
	d := shop(t).Sketch()
	kinds := map[string]int{}
	for _, n := range d.Nodes {
		kinds[n.Kind]++
	}
	if kinds["screen"] == 0 || kinds["backend"] == 0 || kinds["data"] == 0 || len(d.Flows) == 0 || d.Author != "" {
		t.Errorf("sketch = %+v", d)
	}
}
