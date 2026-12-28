package web

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

type shop struct {
	sync.Mutex
	answersAll bool
	methods    map[string]int
	withData   int
	erased     int
}

func (t *shop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	t.Lock()
	defer t.Unlock()
	t.methods[r.Method]++
	if r.ContentLength > 0 || r.URL.RawQuery != "" {
		t.withData++
	}
	only := func(m string) bool {
		if r.Method == m {
			return true
		}
		w.Header().Set("Allow", m)
		w.WriteHeader(405)
		return false
	}
	page := func(s string) { w.Header().Set("Content-Type", "text/html; charset=utf-8"); w.Write([]byte(s)) }
	switch r.URL.Path {
	case "/":
		page(`<html><a href="/orders?id=3">x</a><a href="https://outside.test/no">y</a><a href="/delete?id=1">z</a>
			<form method="post" action="/login"></form><script src="/js/app.js"></script><script>fetch('/api/products')</script></html>`)
	case "/js/app.js":
		w.Header().Set("Content-Type", "text/javascript")
		w.Write([]byte("axios.post('/api/cart',d);axios.get('/api/me');fetch(`/api/orders/${id}`,{headers:h,method:'DELETE'});const k='sk_" + "live_aB3dE5fG7hJ9kL2mN4pQ6rS8';\n//# sourceMappingURL=app.js.map\n"))
	case "/js/app.js.map":
		if r.Method != "HEAD" {
			t.erased++
		}
		w.Header().Set("Content-Type", "application/json")
	case "/robots.txt":
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("User-agent: *\nDisallow: /delete\nDisallow: /orders\nDisallow: /*.gif$\n"))
	case "/orders":
		page("<html>orders</html>")
	case "/delete":
		t.erased++
	case "/login", "/api/cart":
		only("POST")
	case "/api/products":
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"id":1}]`))
	case "/api/export":
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"mail":"invented-person@example.test"}]`))
	case "/admin", "/api/me":
		w.WriteHeader(403)
	case "/.env":
		w.Write([]byte("APP_KEY=invented-value-a\nDB_PASSWORD=invented-value-b\n"))
	default:
		if strings.HasPrefix(r.URL.Path, "/admin/") {
			w.WriteHeader(403)
			return
		}
		if t.answersAll {
			page("<html>app " + strings.Repeat("filler ", 100) + r.URL.Path + "</html>")
			return
		}
		http.NotFound(w, r)
	}
}

func analyzes(t *testing.T, ti *shop) map[string]Route {
	t.Helper()
	ti.methods = map[string]int{}
	srv := httptest.NewServer(ti)
	defer srv.Close()
	res, err := Analyze(context.Background(), srv.URL, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if j, _ := json.Marshal(res); strings.Contains(string(j), "invented-") {
		t.Error("the result contains data from the responses")
	}
	m := map[string]Route{}
	for _, r := range res.Routes {
		m[r.Route] = r
	}
	return m
}

func TestAnalyze(t *testing.T) {
	for _, full := range []bool{false, true} {
		ti := &shop{answersAll: full}
		m := analyzes(t, ti)
		for route, group := range map[string]string{
			"/": "used", "/orders": "used", "/api/products": "used", "/login": "used", "/api/cart": "used",
			"/api/export": "unused", "/admin": "permission", "/api/me": "permission", "/.env": "file", "/delete": "untested", "/api/orders/{value}": "untested",
		} {
			if m[route].Group != group {
				t.Errorf("answersAll=%v %s: group %q, expected %q", full, route, m[route].Group, group)
			}
			delete(m, route)
		}
		if len(m) != 0 {
			t.Errorf("answersAll=%v: extra routes: %v", full, m)
		}
		if ti.erased != 0 || ti.withData != 0 {
			t.Errorf("something was changed or data was sent: %d, %d", ti.erased, ti.withData)
		}
		for met := range ti.methods {
			if met != "GET" && met != "HEAD" && met != "OPTIONS" {
				t.Errorf("%s was sent", met)
			}
		}
	}
	m := analyzes(t, &shop{})
	if r := m["/api/cart"]; !slices.Equal(r.Methods, []string{"POST"}) || !slices.Equal(r.Allows, []string{"POST"}) || r.State != 405 {
		t.Errorf("/api/cart = %+v", r)
	}
	if r := m["/orders"]; !slices.Contains(r.SeenIn, "/robots.txt") {
		t.Errorf("/orders = %+v", r)
	}
	if r := m["/.env"]; !slices.Equal(r.Names, []string{"APP_KEY", "DB_PASSWORD"}) {
		t.Errorf("/.env = %+v", r)
	}
	if r := m["/api/orders/{value}"]; !slices.Equal(r.Methods, []string{"DELETE"}) {
		t.Errorf("orders = %+v", r)
	}
}

func TestGiven(t *testing.T) {
	srv := httptest.NewServer(&shop{methods: map[string]int{}})
	defer srv.Close()
	r, err := Analyze(t.Context(), srv.URL, Options{})
	if err != nil || !slices.Equal(r.Keys, []Key{{"Stripe", "/js/app.js"}}) || !slices.Equal(r.Maps, []string{"/js/app.js.map"}) {
		t.Errorf("keys %v, maps %v, %v", r.Keys, r.Maps, err)
	}
	if b, _ := json.Marshal(r); strings.Contains(string(b), "aB3dE5") {
		t.Error("the value of the key was kept")
	}
}

func TestStealth(t *testing.T) {
	asked := []string{}
	shop := &shop{methods: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		if r.Header.Get("User-Agent") != "Hierax" {
			t.Error("it does not hide who it is")
		}
		shop.ServeHTTP(w, r)
	}))
	defer srv.Close()
	res, err := Analyze(t.Context(), srv.URL, Options{Stealth: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range asked {
		if x != "GET /" && x != "HEAD /" && !strings.HasSuffix(x, ".js") {
			t.Errorf("%s was asked for", x)
		}
	}
	found := map[string]string{}
	for _, x := range res.Routes {
		found[x.Route] = x.Group
	}
	if found["/"] != "used" || found["/api/products"] != "untested" || found["/.env"] != "" || len(res.Notices) != 1 {
		t.Errorf("routes = %v, notices = %q, asked = %q", found, res.Notices, asked)
	}
}

func TestPublishedGoesSlower(t *testing.T) {
	for address, want := range map[string]bool{"http://192.0.2.1": true, "http://127.0.0.1": false} {
		s, err := newProbe(t.Context(), address, Options{})
		if err != nil || s.published != want || s.op.Pause >= publishedPause != want {
			t.Errorf("%s: %+v, %v", address, s, err)
		}
	}
	for ip, want := range map[string]bool{"127.0.0.1": true, "::1": true, "192.168.1.4": true, "172.20.0.3": true, "8.8.8.8": false} {
		if Local(net.ParseIP(ip)) != want {
			t.Errorf("Local(%s) != %v", ip, want)
		}
	}
}

func TestDoesNotFollowRedirects(t *testing.T) {
	foreign := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreign++ }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/?key=x", http.StatusFound)
	}))
	defer srv.Close()
	res, err := Analyze(context.Background(), srv.URL, Options{})
	if err != nil || foreign != 0 {
		t.Fatalf("err=%v, requests to another server=%d", err, foreign)
	}
	if j, _ := json.Marshal(res); strings.Contains(string(j), "key=x") {
		t.Error("keeps the parameters of the redirect")
	}
}

func TestPublishedDoesNotReadFiles(t *testing.T) {
	read := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/.env":
			if r.Method != "HEAD" {
				read++
			}
			w.Header().Set("Content-Type", "application/octet-stream")
		case r.URL.Path == "/":
			w.Header().Set("Content-Type", "text/html")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := newProbe(context.Background(), srv.URL, Options{})
	if err != nil {
		t.Fatal(err)
	}
	s.published = true
	res, err := s.analyze()
	if err != nil || read != 0 {
		t.Fatalf("err=%v, times it was read=%d", err, read)
	}
	if i := slices.IndexFunc(res.Routes, func(r Route) bool { return r.Route == "/.env" }); i < 0 || res.Routes[i].Reading != Unread || len(res.Routes[i].Names) > 0 {
		t.Errorf("routes = %+v", res.Routes)
	}
	if slices.ContainsFunc(res.Routes, func(r Route) bool { return r.Route == "/dump.sql" }) {
		t.Error("a file that is not there is told")
	}
}
