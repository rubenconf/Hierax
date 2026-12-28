package drawing

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"hierax/internal/calls"
	"hierax/internal/code"
	"hierax/internal/web"
)

func theShop(t *testing.T) *Facts {
	t.Helper()
	r, err := code.Analyze(context.Background(), "../code/testdata/shop")
	if err != nil {
		t.Fatal(err)
	}
	return FromCode(r, "shop")
}

func pieceNamed(t *testing.T, d *Drawing, name string) Node {
	t.Helper()
	i := slices.IndexFunc(d.Nodes, func(n Node) bool { return n.Name == name })
	if i < 0 {
		t.Fatalf("there is no piece %s", name)
	}
	return d.Nodes[i]
}

func TestAPI_methods(t *testing.T) {
	h := &Facts{name: "x", followed: true, routes: []code.Route{
		{Method: "DELETE", Path: "/orders/{order}", Action: "OrderController.destroy()"}, {Method: "GET", Path: "/orders/{id}", Action: "OrderController.show()", Access: []code.Quote{{Text: "auth"}}},
		{Method: "GET", Path: "/orders", Page: true, UsedFrom: []code.Quote{{Text: "src/lib.rs"}}},
	}}
	d, areas := h.API("")
	if len(areas) != 2 || len(d.Nodes) != 2 {
		t.Fatalf("areas = %+v", areas)
	}
	if n := pieceNamed(t, d, "/orders/{order}"); strings.Join(n.Parts, "|") != "GET show|DELETE destroy|- 1 no access control" {
		t.Errorf("parts = %q", n.Parts)
	}
}

func TestAPI_whoAsksAndWhereItEnds(t *testing.T) {
	h := theShop(t)
	d, _ := h.API("")
	for _, f := range d.Flows {
		if !strings.HasPrefix(f.From, "from-") && f.To == "table-orders" && strings.Contains(f.Carries, "writes") && f.Sites[0] == "" {
			t.Errorf("without its place: %+v", f)
		}
	}
	if !slices.ContainsFunc(d.Flows, func(f Flow) bool { return f.To == "table-orders" && strings.Contains(f.Carries, "writes") }) {
		t.Errorf("nobody writes the orders: %+v", d.Flows)
	}
	if !slices.ContainsFunc(d.Flows, func(f Flow) bool { return strings.HasPrefix(f.From, "from-") }) {
		t.Error("no screen asks for anything")
	}
	for _, n := range d.Nodes {
		if n.Place == nil {
			t.Errorf("%s has no place", n.ID)
		}
	}
}

func TestAPI_groups(t *testing.T) {
	h := &Facts{name: "x"}
	for i := range 30 {
		h.routes = append(h.routes, code.Route{Method: "GET", Path: fmt.Sprint("/api/songs/", i)})
	}
	h.routes = append(h.routes, code.Route{Method: "PUT|PATCH", Path: "/api/songs"}, code.Route{Method: "POST", Path: "/login"}, code.Route{Method: "GET", Path: "/songster"})
	d, areas := h.API("")
	if len(areas) != shownAtOnce || !slices.Contains(pieceNamed(t, d, "18 more").Parts, "GET 17") {
		t.Fatalf("areas = %+v", areas)
	}
	d, areas = h.API("under /api/songs")
	if len(areas) != shownAtOnce || len(d.Nodes) != shownAtOnce || areas[15].Name != "16 more" {
		t.Errorf("%d areas, %d nodes", len(areas), len(d.Nodes))
	}
	if _, more := h.API(areas[15].ID); len(more) != 16 {
		t.Errorf("%d in the rest", len(more))
	}
	if d, _ = h.API("under /nothing"); d != nil {
		t.Error("that address does not exist")
	}
}

func TestAPI_fromOutside(t *testing.T) {
	h := FromWeb(&web.Result{Routes: []web.Route{
		{Route: "/", Methods: []string{"GET"}, State: 200, Format: "text/html", Reading: "answers"},
		{Route: "/api/cart", Methods: []string{"POST"}, Allows: []string{"GET", "HEAD", "POST", "DELETE"}, SeenIn: []string{"/js/app.js"}, State: 405},
	}}, "x")
	d, areas := h.API("")
	if n := pieceNamed(t, d, "/api/cart"); strings.Join(n.Parts, "|") != "GET|POST|DELETE" {
		t.Errorf("parts = %q", n.Parts)
	}
	pieceNamed(t, d, "app.js")
	says := map[string]string{}
	for _, q := range areas[len(areas)-1].Requests {
		says[q.Method] = q.Says
	}
	if says["POST"] != "used by the web" || says["DELETE"] != "the server says it accepts it" {
		t.Errorf("says = %q", says)
	}
}

func TestAccess(t *testing.T) {
	ask := func(method, path string, access, others []code.Quote) code.Route {
		return code.Route{Method: method, Path: path, Access: access, Others: others}
	}
	signed := []code.Quote{{Text: "authenticated()", Site: "S.java:3"}}
	gives, checks := &calls.Function{Method: true, Owner: "Tokens", Name: "give", Token: "gives", TokenSite: "T.java:2"}, &calls.Function{Method: true, Owner: "Tokens", Name: "who", Token: "checks", TokenSite: "T.java:5"}
	login, filter := &calls.Function{Method: true, Owner: "Api", Name: "login", CallsTo: []calls.Call{{To: gives}}}, &calls.Function{Method: true, Owner: "Filter", Name: "do", CallsTo: []calls.Call{{To: checks}}}
	h := FromCode(&code.Result{Followed: true, Open: []code.Quote{{Text: "/actuator/**"}},
		Routes:  []code.Route{ask("POST", "/login", nil, []code.Quote{{Text: "permitAll()", Site: "S.java:1"}}), ask("GET", "/a", signed, nil), ask("GET", "/b", signed, nil), ask("GET", "/c", nil, nil)},
		Program: &calls.Program{Sites: map[string]string{}, Functions: []*calls.Function{login, filter, gives, checks}, Triggers: []calls.Trigger{{Kind: "request", Text: "POST /login", F: login}, {Kind: "guard", Text: "do", F: filter}}}}, "x")
	a := h.Access()
	var got []string
	for _, g := range a.Gates {
		got = append(got, fmt.Sprint(g.Kind, " ", g.Name, " ", len(g.Requests)))
	}
	if strings.Join(got, "|") != "none no access control found 1|open permitAll() 1|asks authenticated() 2" {
		t.Errorf("gates = %q", got)
	}
	if len(a.SignIn.Gives) != 1 || a.SignIn.Gives[0].Who != "POST /login" || len(a.SignIn.Checks) != 1 || a.SignIn.Checks[0].Who != "Filter" || len(a.Also) != 1 {
		t.Errorf("sign in = %+v, also = %+v", a.SignIn, a.Also)
	}
	pieceNamed(t, a.Draw, "Filter")
	if i := slices.IndexFunc(a.Draw.Flows, func(f Flow) bool { return f.From == "guard-Filter" }); i < 0 || a.Draw.Flows[i].Seen || a.Draw.Flows[i].To != "gate-authenticated()" {
		t.Errorf("the code does not say that the filter goes before: %+v", a.Draw.Flows)
	}
	if text := h.AccessText(); !strings.Contains(text, "permitAll(): 1 request, open on purpose (S.java:1)") {
		t.Error(text)
	}
}

func TestSelect(t *testing.T) {
	h := theShop(t)
	before := h.Sketch()
	in, err := h.Select("post /orders")
	if err != nil {
		t.Fatal(err)
	}
	pieceNamed(t, in, "Payments")
	pieceNamed(t, in, "OrderController")
	if slices.ContainsFunc(in.Nodes, func(n Node) bool { return n.Name == "StockController" }) {
		t.Errorf("it does not work for that request: %+v", in.Nodes)
	}
	for _, j := range in.Journeys {
		if !strings.Contains(j.Name, "/orders") {
			t.Errorf("%s is not of this request", j.Name)
		}
	}
	if after := h.Sketch(); len(after.Nodes) != len(before.Nodes) {
		t.Error("choosing must not change the map")
	}
	if in, err = h.Select("Payments"); err != nil || len(in.Nodes) < 2 {
		t.Errorf("a class alone comes with the ones around it: %v, %v", in, err)
	}
	if in, err = h.Select("Payments", "StockController"); err != nil || len(in.Nodes) != 2 {
		t.Errorf("two classes are only two: %v, %v", in, err)
	}
	if _, err := h.Select("nothing"); err == nil {
		t.Error("that place does not exist")
	}
}

func TestAccess_fromOutside(t *testing.T) {
	h := FromWeb(&web.Result{Routes: []web.Route{
		{Route: "/", Methods: []string{"GET"}, State: 200, Format: "text/html"},
		{Route: "/api/orders", State: 401},
		{Route: "/api/health", State: 200, Format: "application/json"},
		{Route: "/api/advisor", State: 405},
	}}, "x")
	got := ""
	for _, g := range h.Access().Gates {
		got += g.Kind + ": " + g.Requests[0].Text + "\n"
	}
	if want := "none: GET /api/health\nunknown: POST? /api/advisor\npage: GET /\nasks: GET /api/orders\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
