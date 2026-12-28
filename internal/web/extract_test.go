package web

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestExtractJS(t *testing.T) {
	for js, want := range map[string]string{
		`fetch("/api/a",{method:"PUT"})`:                            "PUT /api/a",
		`$.ajax({url:'/pay',type:'POST',data:d})`:                   "POST /pay",
		`axios({method:"delete",url:"/api/b"})`:                     "DELETE /api/b",
		`x.open("PATCH","/c",!0)`:                                   "PATCH /c",
		`navigator.sendBeacon("/seen",d)`:                           "POST /seen",
		`http.delete("/orders/"+e.id+"/lines")`:                     "DELETE /orders/{value}/lines",
		`http.get("/orders/".concat(e))`:                            "GET /orders/{value}",
		`caches.open("v1");window.open("/x")`:                       "",
		`fetch("https://other.test/a");router.push({path:"/home"})`: "",
	} {
		got := []string{}
		for _, m := range extractJS(js) {
			if s := m.method + " " + m.route; m.method != "" && !slices.Contains(got, s) {
				got = append(got, s)
			}
		}
		if g := strings.Join(got, ", "); g != want {
			t.Errorf("%s: %q, want %q", js, g, want)
		}
	}
}

func TestExtractHTML_methods(t *testing.T) {
	base, _ := url.Parse("http://shop.test")
	e := extractHTML(`<form method="post" action="/orders/3"><input type="hidden" name="_method" value="delete"></form>
		<button formaction="/draft">x</button><a hx-post="/like">x</a><link rel="modulepreload" href="/b.js">`, base, "/")
	got := []string{}
	for _, m := range e.routes {
		got = append(got, m.method+" "+m.route)
	}
	if g := strings.Join(got, ", "); g != "DELETE /orders/3, POST /draft, POST /like" || !slices.Equal(e.scripts, []string{"/b.js"}) {
		t.Errorf("%q, scripts %q", g, e.scripts)
	}
}

func TestScriptsOf(t *testing.T) {
	if g := scriptsOf(`import("./chunk-a.js");["assets/b.js","/c.mjs","vue.js"]`, "/assets/app.js"); !slices.Equal(g, []string{"/assets/chunk-a.js", "/assets/b.js", "/c.mjs"}) {
		t.Errorf("scripts = %q", g)
	}
}
