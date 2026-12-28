package containers

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/yaml"
)

func folder() fstest.MapFS {
	return fstest.MapFS{
		"traefik/docker-compose.yml": {Data: []byte("services:\n  traefik:\n    image: traefik:v3\n    networks: [proxy]\n    volumes: [ /var/run/docker.sock:/s:ro ]\nnetworks:\n  proxy: { name: proxy }\n")},
		"shop/compose.yml": {Data: []byte(`services:
  web:
    image: shop
    environment: { DB_HOST: db, CACHE_URL: "redis://cache:6379" }
    networks: [proxy, back]
    labels:
      - "traefik.http.routers.shop.rule=Host(` + "`shop.example.org`) && PathPrefix(`/x`)" + `"
      - traefik.http.routers.shop.entrypoints=websecure
      - traefik.http.routers.shop.middlewares=auth, slow@file
      - traefik.http.middlewares.auth.basicauth.users=me:invented-hash
      - traefik.http.services.shop.loadbalancer.server.port=8000
  db: { image: postgres, networks: { back: , proxy: { aliases: [store] } } }
  cache:
    image: redis
    networks: [other]
  vpn:
    image: x
    network_mode: service:cache
networks:
  proxy:
    external: true
  back: { internal: true }
  other:
`)},
		"shop/compose.override.yml": {Data: []byte("services:\n  web:\n    privileged: true\n")},
		"shop/compose.test.yml":     {Data: []byte("services:\n  no:\n    image: x\n")},
		"blog/compose.yml": {Data: []byte("name: news\nservices:\n  app:\n    image: ghost\n    environment: [ 'DB=mysql://db:3306' ]\n    labels:\n      traefik.http.routers.b.rule: Host(`b.org`)\n" +
			"  off:\n    image: y\n    network_mode: host\n    labels: { traefik.enable: false, traefik.http.routers.o.rule: Host(`o.org`) }\n  db:\n    image: mysql\n    networks: [default, proxy]\nnetworks:\n  proxy: { external: true }\n")},
	}
}

func TestSeveralApplications(t *testing.T) {
	s := Read(folder())
	got := []string{}
	for _, c := range s.Containers {
		x := c.ID + " " + strings.Join(c.Networks, ",")
		for _, p := range c.Powers {
			x += " !" + p.Text
		}
		for _, r := range c.Routes {
			x += fmt.Sprintf(" <%s %s %s %v>", r.Where, r.Enter, r.Port, r.Before)
		}
		for _, l := range c.Links {
			x += fmt.Sprintf(" (%s:%s %v)", l.To, l.Port, l.Apart)
		}
		got = append(got, x)
	}
	want := `blog/app news_default <b.org   []> (blog/db:3306 false)
blog/off  !uses the network of the computer
blog/db news_default,proxy
shop/web proxy,shop_back !privileged <shop.example.org/x websecure 8000 [auth slow@file]> (shop/db: false) (shop/cache:6379 true)
shop/db shop_back,proxy
shop/cache shop_other
shop/vpn shop_other
traefik/traefik proxy !can talk to Docker (blog/app: true) (shop/web:8000 false)`
	if g := strings.Join(got, "\n"); g != want {
		t.Errorf("got\n%s\nwant\n%s", g, want)
	}
	nets := ""
	for _, n := range s.Networks {
		nets += fmt.Sprint(n.Name, " ", n.External, n.Internal, n.Implicit, "|")
	}
	if !strings.Contains(nets, "proxy false false false|") || !strings.Contains(nets, "shop_back false true false|") || !strings.Contains(nets, "news_default false false true|") {
		t.Error(nets)
	}
	if r := s.Repeated("proxy"); len(r) != 1 || r[0] != "db" {
		t.Error("repeated:", r)
	}
	if fmt.Sprint(s.Apps, s.Others) != "[blog shop traefik] [shop/compose.test.yml]" {
		t.Error(s.Apps, s.Others)
	}
	if strings.Contains(fmt.Sprintf("%+v", s.Containers), "invented-hash") {
		t.Error("a password of the labels has been kept")
	}
}

func TestInline(t *testing.T) {
	for in, want := range map[string]string{
		`{ a: b, "c": [d, "e, f"], g: { h: i }, j }`: `a=b c=(=d =e, f) g=(h=i) j=`,
		`[80:80, { target: 9 }]`:                     `=80:80 =(target=9)`,
		`[]`:                                         ``,
	} {
		all, is := yaml.Inline(in, 1)
		if got := written(all); !is || got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "[", "a", "[a", "${X}"} {
		if _, is := yaml.Inline(in, 1); is {
			t.Errorf("%q is not a list", in)
		}
	}
}

func written(all []*yaml.Entry) string {
	var r []string
	for _, e := range all {
		v := e.Value
		if len(e.Inside) > 0 {
			v = "(" + written(e.Inside) + ")"
		}
		r = append(r, e.Key+"="+v)
	}
	return strings.Join(r, " ")
}
