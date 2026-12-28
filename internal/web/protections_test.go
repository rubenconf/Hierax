package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestLacks(t *testing.T) {
	for _, c := range []struct {
		headers http.Header
		page    string
		want    string
	}{
		{http.Header{}, "", "Strict-Transport-Security Content-Security-Policy X-Frame-Options X-Content-Type-Options"},
		{http.Header{}, `<meta http-equiv="Content-Security-Policy" content="x">`, "Strict-Transport-Security X-Frame-Options X-Content-Type-Options"},
		{http.Header{"Content-Security-Policy": {"frame-ancestors 'none'"}, "Strict-Transport-Security": {"max-age=1"}, "X-Content-Type-Options": {"nosniff"}}, "", ""},
	} {
		if got := strings.Join(lacks(&response{headers: c.headers, payload: []byte(c.page)}, "shop.com"), " "); got != c.want {
			t.Errorf("%v: %q, expected %q", c.headers, got, c.want)
		}
	}
}

func TestLacks_alwaysEncrypted(t *testing.T) {
	if got := lacks(&response{headers: http.Header{}}, "shop.dev"); slices.Contains(got, "Strict-Transport-Security") {
		t.Errorf("%v: the browser already encrypts it", got)
	}
}

func TestForeign(t *testing.T) {
	all := map[string]*Route{
		"/api/history":         {Route: "/api/history", Group: "permission", State: 401, Origin: []string{"front"}},
		"/api/history/{value}": {Route: "/api/history/{value}", Group: "untested", Origin: []string{"front"}},
		"/v2/logout":           {Route: "/v2/logout", Group: "untested", Origin: []string{"front"}},
		"/api/pay":             {Route: "/api/pay", Group: "untested", Methods: []string{"POST"}, Origin: []string{"front"}},
	}
	for name, want := range map[string]bool{"/api/history": false, "/api/history/{value}": false, "/v2/logout": true, "/api/pay": false} {
		if foreign(all[name], all) != want {
			t.Errorf("%s: expected %v", name, want)
		}
	}
}
