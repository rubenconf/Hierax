package drawing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hierax/internal/code"
)

type bySchema struct {
	stub
	foreign string
	fails   error
}

func (p bySchema) Ask(ctx context.Context, system, text, schema string) ([]byte, error) {
	if strings.Contains(schema, `"devices"`) {
		return []byte(p.foreign), p.fails
	}
	return p.stub.Ask(ctx, system, text, schema)
}

func withNetwork(t *testing.T) *Facts {
	h := clock(t)
	h.edges = []code.Snippet{
		{File: "clock.cpp", FirstLine: 14, Lines: []string{"    auto& d = *inside_;", "    d.clock.start(100, [this] { check(); });", `    server.Get("/greet", wrap(greet));`, "    int port{18'443};"}},
		{File: "web/phone.html", FirstLine: 7, Lines: []string{"  await fetch('/greet');"}},
	}
	return h
}

const foreign = `{"devices":[{"id":"tel","shape":"phone","name":"Phone","what":"A phone.","parts":[]},{"id":"nothing","shape":"service","name":"Invented","what":"","parts":[]}],
"links":[{"device":"tel","direction":"enters","via":"HTTP","port":"18443","carries":"a greeting","what":"Greets.","code":[
 {"side":"outside","what":"Asks.","file":"web/phone.html","line":99,"text":"await fetch('/greet');"},
 {"side":"inside","what":"Serves.","file":"clock.cpp","line":16,"text":"server.Get(\"/greet\", wrap(greet));"},
 {"side":"inside","what":"Does not exist.","file":"clock.cpp","line":16,"text":"this is not in the code"}]},
 {"device":"nothing","direction":"exits","via":"HTTP","port":"","carries":"","what":"","code":[{"side":"inside","what":"","file":"clock.cpp","line":1,"text":"this is not written either"}]}]}`

func piecesOf(t *testing.T, h *Facts) stub {
	return stub{drawing: Drawing{Nodes: []Node{
		{ID: "window", Kind: "screen", Refs: []string{h.id(t, "Window")}},
		{ID: "control", Kind: "external", Refs: []string{h.id(t, "Control")}},
	}}}
}

func TestDraw_outside(t *testing.T) {
	h := withNetwork(t)
	d, err := Draw(context.Background(), bySchema{piecesOf(t, h), foreign, nil}, h, true, func(*Drawing) {})
	if err != nil {
		t.Fatal(err)
	}
	f := d.Flows[len(d.Flows)-1]
	if f.From != "outside-tel" || f.To == "" || f.Port != "18443" || len(f.Code) != 2 {
		t.Fatalf("flow = %+v", f)
	}
	if c := f.Code[0]; c.Line != 7 || !strings.Contains(c.Text, "fetch") {
		t.Errorf("the line is corrected with the quoted text: %+v", c)
	}
	for _, n := range d.Nodes {
		if n.Name == "Invented" || n.ID == "control" && n.Kind != "backend" {
			t.Errorf("extra or wrong %+v", n)
		}
	}
	b, _ := json.Marshal(d)
	if strings.Contains(string(b), ":null") {
		t.Errorf("there are null lists: %s", b)
	}
}

func TestDraw_outsideFails(t *testing.T) {
	h := withNetwork(t)
	d, err := Draw(context.Background(), bySchema{piecesOf(t, h), "", errors.New("no connection")}, h, true, func(*Drawing) {})
	if err != nil || len(d.Nodes) != 2 || !strings.Contains(d.Note, "no connection") {
		t.Errorf("keeps the pieces and says so: %+v %v", d, err)
	}
	d, err = Draw(context.Background(), bySchema{stub{}, foreign, nil}, h, true, func(*Drawing) {})
	if err != nil || d.Note == "" || d.Nodes[len(d.Nodes)-1].Shape != "phone" {
		t.Errorf("keeps the outside on top of the sketch: %+v %v", d, err)
	}
}
