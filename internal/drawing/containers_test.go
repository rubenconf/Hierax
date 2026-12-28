package drawing

import (
	"strings"
	"testing"

	"hierax/internal/containers"
)

func TestOfContainers(t *testing.T) {
	s := &containers.System{File: "compose.yml", Hidden: []string{"web"}, Containers: []containers.Container{
		{ID: "db", Name: "db", Image: "postgres:16", Data: true, Ports: []containers.Port{{Outside: "5432", Inside: "5432", Computer: true}}, Links: []containers.Link{{To: "web", Waits: true}}},
		{ID: "web", Name: "web", Built: "Dockerfile", Ports: []containers.Port{{Outside: "80", Inside: "80"}, {Inside: "80"}, {Inside: "9"}},
			Links: []containers.Link{{To: "db", Via: "DB_HOST"}, {To: "db", Via: "DB_URL", Port: "5432"}, {To: "mail", Waits: true, Via: "waits for it to start"}}},
		{ID: "mail", Name: "mail", Image: "mailpit"},
	}}
	d := OfContainers("shop", s)
	kinds, flows := "", []string{}
	for _, n := range d.Nodes {
		kinds += n.Name + ":" + n.Kind + " "
	}
	for _, f := range d.Flows {
		flows = append(flows, f.From+">"+f.To+" "+f.Carries+map[bool]string{false: " dashed"}[f.Seen])
	}
	if kinds != "db:data web:backend mail:external Whoever connects:external " {
		t.Error(kinds)
	}
	want := `outside>container-db port 5432, only from this computer
container-db>container-web  dashed
outside>container-web port 80
container-web>container-db DB_HOST, DB_URL · port 5432
container-web>container-mail waits for it to start dashed`
	if g := strings.Join(flows, "\n"); g != want {
		t.Errorf("got\n%s\nwant\n%s", g, want)
	}
	places := map[Place]bool{}
	for _, n := range d.Nodes {
		if places[*n.Place] {
			t.Errorf("%s is on top of another", n.Name)
		}
		places[*n.Place] = true
	}
	if parts := strings.Join(d.Nodes[1].Parts, "|"); parts != "|port 80|port 9, only inside" {
		t.Error(parts)
	}
	text := ContainersText(s)
	for _, x := range []string{"does not prove that they talk", "only from this computer", "open on every network", "Not read: the files with variables of web"} {
		if !strings.Contains(text, x) {
			t.Errorf("%q is missing in\n%s", x, text)
		}
	}
}

func TestOfNetworks(t *testing.T) {
	s := &containers.System{Apps: []string{"a", "x/b"}, Networks: []containers.Network{{Name: "proxy", External: true}, {Name: "a_default", Implicit: true}}, Containers: []containers.Container{
		{ID: "a/web", App: "a", Name: "web", Networks: []string{"proxy", "a_default"}, Routes: []containers.Route{{Where: "a.org", Port: "80"}}, Links: []containers.Link{{To: "b/db", Via: "DB", Apart: true}}},
		{ID: "b/db", App: "x/b", Name: "db", Networks: []string{"proxy"}, Powers: []containers.Note{{Text: "privileged"}}},
		{ID: "a/db", App: "a", Name: "db", Networks: []string{"proxy"}},
	}}
	d := OfContainers("x", s)
	wires := 0
	for _, f := range d.Flows {
		if f.Wire {
			wires++
		} else if !f.Closed {
			t.Errorf("without a network in common it does not get there: %+v", f)
		}
	}
	if wires != 3 || len(d.Zones) != 5 || d.Zones[1].Name != "B" || d.Zones[3].Name != "proxy + a_default" || len(d.Zones[3].Nets) != 2 {
		t.Errorf("wires = %d, zones = %+v", wires, d.Zones)
	}
	if n := pieceNamed(t, d, "proxy"); n.Shape != "plate" || n.Parts[0] != "created outside" {
		t.Errorf("%+v", n)
	}
	text := ContainersText(s)
	for _, x := range []string{"2 applications (a, x/b)", "Traefik gives it a.org, to its port 80, no middleware in the labels", "✗ b/db, by DB: no network lets them talk", "proxy: a/web, b/db, a/db [created outside", `answer to the name "db"`} {
		if !strings.Contains(text, x) {
			t.Errorf("%q is missing in\n%s", x, text)
		}
	}
}

func TestVolumesInText(t *testing.T) {
	s := &containers.System{Hidden: []string{"b"}, Containers: []containers.Container{{ID: "a", Name: "a", Mode: "host"}, {ID: "b", Name: "b", Reach: containers.Reach{Containers: []string{"c"}, Unused: []string{"c"}, Internet: "no", Path: []string{"a", "b"}}}},
		Networks: []containers.Network{{Name: "lan", Physical: true, Ranges: []string{"192.0.2.0/24"}}, {Name: "back", Ranges: []string{"10.0.0.0/24"}}},
		Stores: []containers.Store{
			{Kind: "volume", Name: "data", Users: []containers.Use{{ID: "a", To: "/d"}, {ID: "b", To: "/e", ReadOnly: true}}},
			{Kind: "folder", Name: "/srv", Users: []containers.Use{{ID: "a", To: "/s"}}},
			{Kind: "project", Name: "x.conf", Users: []containers.Use{{ID: "a", To: "/x"}}},
		}}
	text := ContainersText(s)
	for _, x := range []string{"data, volume [shared by 2]", "b reads it at /e", "reaches everything the computer reaches", "nothing written says that it uses c. It has a file of variables that is not read", "2 steps, by a → b", "range 10.0.0.0/24"} {
		if !strings.Contains(text, x) {
			t.Errorf("%q is missing in\n%s", x, text)
		}
	}
	if strings.Contains(text, "192.0.2.") {
		t.Error("the addresses of the network of the computer are only for the page")
	}
}
