package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func at(t *testing.T, address string) *probe {
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return &probe{ctx: t.Context(), base: u, cli: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func TestEntrances(t *testing.T) {
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "HEAD" {
			t.Errorf("it asks for the headers and nothing else: %s", r.Method)
		}
		w.Header().Set("Server", "nginx/1.25")
		http.Redirect(w, r, "https://shop.example/home?key=1", http.StatusMovedPermanently)
	})
	plain, safe := httptest.NewServer(page), httptest.NewTLSServer(page)
	defer plain.Close()
	defer safe.Close()

	e := at(t, plain.URL).entrances()
	if len(e) != 1 || !e[0].Open || e[0].State != 301 || e[0].Goes != "https://shop.example" || !e[0].Encrypts() || e[0].Says[0] != "nginx/1.25" {
		t.Errorf("%+v", e)
	}
	if e := at(t, safe.URL).entrances()[0]; !e.Open || e.Invalid != "who signs it is not known" || e.Until == "" {
		t.Errorf("a certificate that a browser does not accept: %+v", e)
	}
	trusted := at(t, safe.URL)
	trusted.cli.Transport = safe.Client().Transport
	if e := trusted.entrances()[0]; e.Encryption != "TLS 1.3" || e.Invalid != "" || e.Issuer != "Acme Co" {
		t.Errorf("%+v", e)
	}
	plain.Close()
	if e := at(t, plain.URL).entrances()[0]; e.Open {
		t.Errorf("nobody answers: %+v", e)
	}
}
