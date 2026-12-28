package hosting

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFamily(t *testing.T) {
	for host, want := range map[string]string{"a.b.Shop.com": "shop.com", "www.shop.com.es": "shop.com.es", "shop.com": "shop.com", "x.shop.es": "shop.es", "me.vercel.app": "me.vercel.app", "localhost": "", "10.0.0.1": "", "::1": ""} {
		if got := Family(host); got != want {
			t.Errorf("%s: %q", host, got)
		}
	}
}

type fewNames map[string]string

func (d fewNames) LookupHost(_ context.Context, h string) ([]string, error) {
	if ip := d[h]; ip != "" {
		return []string{ip}, nil
	}
	return nil, errors.New("no")
}
func (fewNames) LookupAddr(context.Context, string) ([]string, error) { return nil, errors.New("no") }
func (fewNames) LookupTXT(context.Context, string) ([]string, error)  { return nil, errors.New("no") }
func (fewNames) LookupCNAME(context.Context, string) (string, error)  { return "", errors.New("no") }

func TestSubdomains(t *testing.T) {
	asked := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/down" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		asked = r.URL.Query().Get("q")
		fmt.Fprint(w, `[{"name_value":"*.shop.example\nshop.example\nGRAFANA.shop.example"},{"name_value":"old.shop.example\ngrafana.shop.example\nshop.example.evil.com\nnotshop.example"}]`)
	}))
	defer srv.Close()
	names := fewNames{"grafana.shop.example": "8.8.8.8", "staging.shop.example": "10.1.0.1"}
	up, down := srv.URL+"/?q=%25.", srv.URL+"/down?q="
	d, err := Subdomains(t.Context(), []string{up, down}, names, "shop.example", []string{"staging.shop.example", "other.example"})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(d.Names); got != "[{grafana.shop.example [8.8.8.8] public} {staging.shop.example [10.1.0.1] private} {old.shop.example [] gone}]" {
		t.Error(got)
	}
	if notes := strings.Join(d.Notes, " "); asked != "%.shop.example" || !strings.Contains(notes, "did not answer") || !strings.Contains(notes, "*.shop.example") {
		t.Errorf("%q\n%s", asked, notes)
	}
	if _, err := Subdomains(t.Context(), []string{down}, names, "shop.example", nil); err == nil {
		t.Error("an empty list would look as if there were none")
	}
}
