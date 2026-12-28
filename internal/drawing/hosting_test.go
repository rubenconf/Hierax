package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/code"
	"hierax/internal/hosting"
	"hierax/internal/web"
)

var cdn = hosting.Host{Name: "shop.example", IPs: []string{"104.16.0.1"}, Parties: []hosting.Party{{Name: "Cloudflare", Front: true, Why: "its address is Cloudflare, Inc."}, {Name: "CloudFront", Front: true, Why: "its answers carry X-Amz-Cf-Id"}}}

func nodeOf(d *Drawing, id string) *Node {
	i := slices.IndexFunc(d.Nodes, func(n Node) bool { return n.ID == id })
	if i < 0 {
		return nil
	}
	return &d.Nodes[i]
}

func joined(d *Drawing, from, to string) bool {
	return slices.ContainsFunc(d.Flows, func(f Flow) bool { return f.From == from && f.To == to })
}

func TestSystemShowsWhoIsInFront(t *testing.T) {
	r := &web.Result{URL: "https://shop.example", Routes: []web.Route{{Route: "/api/orders", State: 200, Methods: []string{"GET"}, Group: "used"}}}
	h := FromWeb(r, r.URL)
	before := h.OfSystem("shop.example", nil, nil, nil, Hosting{Web: "shop.example"})
	scan := hosting.Scan{Server: "5.9.0.1", Done: true, Open: []hosting.Open{{Port: 22, Is: "SSH", Version: "OpenSSH_9.6"}, {Port: 3307, Is: "MySQL"}, {Port: 5432, Usual: "PostgreSQL"}, {Port: 9999}}}
	d := h.OfSystem("shop.example", nil, nil, nil, Hosting{Web: "shop.example", Hosts: map[string]hosting.Host{"shop.example": cdn}, Scans: []hosting.Scan{scan},
		Entrances: []web.Entrance{{Port: "80", Open: true}, {Port: "443", Open: true}, {Port: "8080"}}})
	if i := slices.IndexFunc(d.Flows, func(f Flow) bool { return f.To == "front-Cloudflare" }); i < 0 || d.Flows[i].Ports != "80, 443" {
		t.Error("the line of who comes in says by which ports")
	}
	if !joined(d, "outside", "front-Cloudflare") || !joined(d, "front-Cloudflare", "front-CloudFront") || slices.ContainsFunc(d.Flows, func(f Flow) bool { return f.From == "outside" && strings.HasPrefix(f.To, "room-") }) {
		t.Errorf("a visit goes by both, in order: %+v", d.Flows)
	}
	if n := nodeOf(d, "front-Cloudflare"); n == nil || n.Role != "in front" || len(n.Inside) != 1 || n.Inside[0].Name != "104.16.0.1" {
		t.Errorf("the address goes inside: %+v", n)
	}
	s := nodeOf(d, "server-5.9.0.1")
	if s == nil || s.Shape != "machine" || !joined(d, "outside", "server-5.9.0.1") {
		t.Fatalf("the server is seen, without going by who is in front: %+v", s)
	}
	for id, want := range map[string]string{"22": "SSH machine", "3307": "MySQL data", "5432": "PostgreSQL? data", "not-known": "Not known external"} {
		n := nodeOf(d, "port-5.9.0.1-"+id)
		if n == nil || n.Name+" "+cmp.Or(n.Shape, n.Kind) != want || !slices.ContainsFunc(d.Zones, func(z Zone) bool { return z.Name == "5.9.0.1" && slices.Contains(z.Nodes, n.ID) }) {
			t.Errorf("each thing that answers is a piece of its kind: %s %+v", id, n)
		}
	}
	for _, z := range before.Zones {
		if i := slices.IndexFunc(d.Zones, func(x Zone) bool { return x.ID == z.ID }); z.Place != nil && *d.Zones[i].Place != (Place{z.Place.Column + 2, z.Place.Row}) {
			t.Error("the rooms make room for the two in front, and nothing else changes")
		}
	}
	if !strings.HasPrefix(d.Note, "What it answers from outside") {
		t.Errorf("note = %q", d.Note)
	}
	seen := map[Place]string{}
	for _, n := range d.Nodes {
		if strings.HasPrefix(n.ID, "front-") || strings.HasPrefix(n.ID, "server-") || strings.HasPrefix(n.ID, "port-") || n.ID == "outside" {
			if o := seen[*n.Place]; o != "" {
				t.Errorf("%s is over %s", n.ID, o)
			}
			seen[*n.Place] = n.ID
			if n.Place.Column < 0 {
				t.Errorf("%s is before the first column: the page cannot draw it", n.ID)
			}
		}
	}
}

func TestServicesDoNotMove(t *testing.T) {
	var s hosting.Scan
	for i, name := range []string{"HTTP", "SMTP", "IMAP", "MySQL", "SSH", "FTP", "HTTP", "HTTP", "HTTP", "HTTP", "Redis"} {
		s.Open = append(s.Open, hosting.Open{Port: 100 + i, Is: name})
	}
	had := map[string]int{}
	for i := range s.Open {
		of := map[string]int{}
		for _, n := range servicesOf(hosting.Scan{Open: s.Open[:i+1]}) {
			if n.Role == "2 ports" && n.Name != "Mail" {
				t.Errorf("%+v", n)
			}
			key := n.Kind + n.Shape
			if n.Name != "Mail" && had[n.ID] != 0 && had[n.ID] != of[key]+1 {
				t.Errorf("%s moved", n.ID)
			}
			of[key]++
			had[n.ID] = of[key]
		}
	}
	many := hosting.Scan{}
	for i := range 90 {
		many.Open = append(many.Open, hosting.Open{Port: 1000 + i, Is: "HTTP"})
	}
	if r := servicesOf(many); len(r) != servicesOfOne+1 || r[len(r)-1].Role != fmt.Sprint(90-servicesOfOne, " ports") {
		t.Errorf("%d pieces: the rest is told together", len(r))
	}
}

func TestSystemOfAWebWithoutAPI(t *testing.T) {
	r := &web.Result{URL: "https://shop.example", Routes: []web.Route{{Route: "/", State: 200, Format: "text/html", Methods: []string{"GET"}, Group: "used"}}}
	d := FromWeb(r, r.URL).OfSystem("shop.example", nil, nil, nil, Hosting{Web: "shop.example", Hosts: map[string]hosting.Host{"shop.example": cdn}, Entrances: []web.Entrance{{Port: "443", Open: true}}, Others: []web.Other{{Host: "join.shop.example", How: web.Kin, SeenIn: "/"}, {Host: "sponsor.example", How: web.Links, SeenIn: "/"}}})
	if nodeOf(d, "exit-sponsor.example") != nil || !strings.Contains(d.Note, "links to 1 other server") {
		t.Errorf("a plain link is counted and not drawn: %q", d.Note)
	}
	if n := nodeOf(d, "exit-join.shop.example"); n == nil || n.Place == nil || !slices.ContainsFunc(d.Flows, func(f Flow) bool { return f.To == n.ID && f.From != "outside" }) {
		t.Errorf("the servers it names are there too: %+v", d.Nodes)
	}
	if !joined(d, "outside", "front-Cloudflare") || !slices.ContainsFunc(d.Zones, func(z Zone) bool { return z.Name == "shop.example" && z.Place != nil }) {
		t.Errorf("%+v\n%+v", d.Flows, d.Zones)
	}
	d = FromWeb(&web.Result{}, "x").OfSystem("shop.example", nil, nil, nil, Hosting{Web: "shop.example", Hosts: map[string]hosting.Host{"shop.example": cdn}})
	for _, n := range d.Nodes {
		if n.Place != nil && (n.Place.Row > 1e6 || n.Place.Row < -1e6) {
			t.Errorf("%s is too far: %+v", n.ID, n.Place)
		}
	}
}

func TestSystemSaysWhoIsBehindAService(t *testing.T) {
	r, err := code.AnalyzeFS(t.Context(), fstest.MapFS{"package.json": {Data: []byte(`{"dependencies":{"express":"4"}}`)},
		"app.js": {Data: []byte("const app = require('express')();\napp.get('/pay', (req, res) => { fetch('https://api.pay.example/v1'); fetch(process.env.PAY || 'https://api.pay.example/v2'); res.json({}); });")}})
	if err != nil {
		t.Fatal(err)
	}
	if names := slices.Compact(NamesOf(r.Reach, nil)); !slices.Equal(names, []string{"api.pay.example"}) {
		t.Fatalf("names = %v", names)
	}
	h := cdn
	h.Name = "api.pay.example"
	d := FromCode(r, "shop").OfSystem("shop", nil, r.Reach, nil, Hosting{Hosts: map[string]hosting.Host{h.Name: h}})
	if n := nodeOf(d, "exit-api.pay.example"); n == nil || n.Role != "behind Cloudflare" || n.Host != h.Name {
		t.Errorf("%+v", n)
	}
	if n := len(slices.DeleteFunc(d.Nodes, func(n Node) bool { return n.ID != "exit-api.pay.example" })); n != 1 {
		t.Errorf("the same service is drawn %d times", n)
	}
}

func TestSystemShowsWhoIsInFrontOfADomain(t *testing.T) {
	d := systemWith(t, map[string]string{"compose.yml": "services:\n  proxy:\n    image: traefik:3\n    ports: [\"443:443\"]\n    volumes: [\"/var/run/docker.sock:/var/run/docker.sock\"]\n  web:\n    image: nginx\n    labels:\n      - traefik.http.routers.web.rule=Host(`shop.example`)\n"},
		Hosting{Hosts: map[string]hosting.Host{"shop.example": cdn}})
	if !joined(d, "outside", "front-Cloudflare") || !joined(d, "front-CloudFront", "container-proxy") || joined(d, "outside", "container-proxy") {
		t.Errorf("%+v", d.Flows)
	}
}

func TestHostingText(t *testing.T) {
	text := HostingText(Hosting{Hosts: map[string]hosting.Host{"shop.example": cdn, "db.lan": {Name: "db.lan", IPs: []string{"10.0.0.7"}, Private: true}},
		Scans: []hosting.Scan{{Server: "mine", Tried: 9, Total: 9, Done: true, Open: []hosting.Open{{Port: 5432, Usual: "PostgreSQL"}, {Port: 7001, Is: "Redis", NoPassword: true}}}}})
	for _, want := range []string{"shop.example: behind Cloudflare (104.16.0.1)", "db.lan: on a private network\n", "could be PostgreSQL, but it did not say", "7001: Redis, and it obeys without a password", "does not prove that it is closed"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing:\n%s", want, text)
		}
	}
	if strings.Contains(text, "10.0.0.7") {
		t.Error("the addresses of the private network are not told")
	}
}
