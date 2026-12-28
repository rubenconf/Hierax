package report

import (
	"testing"

	"hierax/internal/web"
)

func TestServed(t *testing.T) {
	good := []web.Entrance{{Port: "80", Scheme: "http", Open: true, State: 301, Goes: "https://shop.example"}, {Port: "443", Scheme: "https", Open: true, State: 200, Until: "2030-01-01", Days: 900}}
	if p := served(good); len(p) != 0 {
		t.Errorf("%+v", p)
	}
	bad := []web.Entrance{{Port: "80", Scheme: "http", Open: true, State: 200}, {Port: "443", Scheme: "https", Open: true, Invalid: "it is out of date", Until: "2020-01-01", Days: -9}, {Port: "8443", Scheme: "https", Open: true, State: 200, Until: "2026-01-05", Days: 5}, {Port: "81", Scheme: "http"}}
	if p := served(bad); len(p) != 3 || p[0].Severity != "medium" || p[1].Severity != "high" || p[2].Severity != "medium" {
		t.Errorf("%+v", p)
	}
	if p := served(bad[:1]); p != nil {
		t.Error("on this computer there is no need for encryption")
	}
}
