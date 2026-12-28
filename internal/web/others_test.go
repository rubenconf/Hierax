package web

import (
	"net/url"
	"reflect"
	"testing"

	"hierax/internal/network"
)

func TestOthers(t *testing.T) {
	s := &probe{base: &url.URL{Scheme: "https", Host: "shop.com"}}
	s.others(`<a href="https://join.shop.com/x">Join</a> <a href="https://shop.com/y"> <a class="x" href="https://sponsor.com"> <link rel="canonical" href="https://old.com/"> <link rel="stylesheet" href="https://fonts.com/a.css"><script src="//cdn.com/x.js"></script>`, "/")
	s.others("fetch(`https://api.pay.com/v1`); createClient('https://abc.supabase.co', key); see('https://docs.library.org'); axios.post('https://join.shop.com/api')", "/app.js")
	want := []Other{{"join.shop.com", Asks, "/", nil}, {"sponsor.com", Links, "/", nil}, {"fonts.com", Loads, "/", nil}, {"cdn.com", Loads, "/", nil}, {"api.pay.com", Asks, "/app.js", nil}, {"abc.supabase.co", Asks, "/app.js", nil}}
	if !reflect.DeepEqual(s.named, want) {
		t.Errorf("%+v", s.named)
	}
}

func TestWhatAWebAsksOutside(t *testing.T) {
	s := &probe{base: &url.URL{Scheme: "https", Host: "shop.com"}}
	s.asks("const a=\"https://api.rates.io/v2\",b=l.create({baseURL:\"https://api.maps.io/v1\"});b.get(`/places/${x}`);fetch(`${a}/latest?key=1`);fetch(\"https://api.pay.io/charge\",{method:\"POST\"});fetch(\"/own\")", "/app.js")
	s.allowed("default-src 'self'; connect-src 'self' https://*.track.io wss://live.shop.com/x data:", "/")
	want := []Other{
		{"api.maps.io", Asks, "/app.js", []network.Ask{{Method: "GET", Path: "/v1/places/{x}", Site: "/app.js"}}},
		{"api.rates.io", Asks, "/app.js", []network.Ask{{Method: "GET", Path: "/v2/latest", Site: "/app.js", Sends: "key"}}},
		{"api.pay.io", Asks, "/app.js", []network.Ask{{Method: "POST", Path: "/charge", Site: "/app.js"}}},
		{"track.io", Allowed, "/", nil}, {"live.shop.com", Allowed, "/", nil},
	}
	if !reflect.DeepEqual(s.named, want) {
		t.Errorf("%+v", s.named)
	}
}
