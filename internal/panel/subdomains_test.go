package panel

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFindSubdomains(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		fmt.Fprint(w, `[{"dns_names":["api.pay.example","old.pay.example"]}]`)
	}))
	defer srv.Close()
	p := &Panel{names: noNames{}, registers: []string{srv.URL + "/?q="}}
	if _, err := p.FindSubdomains(t.Context(), "10.0.0.9"); err == nil || asked != 0 {
		t.Error("an address has no subdomains, and is not sent")
	}
	for range 2 {
		text, err := p.FindSubdomains(t.Context(), "www.pay.example")
		if err != nil || !strings.Contains(text, "old.pay.example: it leads nowhere") || !strings.Contains(text, "api.pay.example: an address of a private network") || strings.Contains(text, "10.0.0.9") {
			t.Errorf("%v\n%s", err, text)
		}
	}
	if len(p.status.Domains) != 1 || len(p.status.Domains[0].Names) != 3 {
		t.Errorf("%+v", p.status.Domains)
	}
}
