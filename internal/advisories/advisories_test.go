package advisories

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hierax/internal/code"
)

func database(t *testing.T, sent *[]string) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var q struct{ Queries []query }
			json.NewDecoder(r.Body).Decode(&q)
			var rs []string
			for _, x := range q.Queries {
				b, _ := json.Marshal(x)
				*sent = append(*sent, string(b))
				switch {
				case x.Page != "":
					rs = append(rs, `{"vulns":[{"id":"GHSA-2"},{"id":"GO-1"}]}`)
				case x.Package != nil && x.Package.Name == "cart":
					rs = append(rs, `{"vulns":[{"id":"GHSA-1"},{"id":"GHSA-old"}],"next_page_token":"p2"}`)
				case x.Package != nil && x.Package.Ecosystem == "GIT":
					rs = append(rs, `{"vulns":[{"id":"CVE-2025-3"}]}`)
				default:
					rs = append(rs, `{}`)
				}
			}
			fmt.Fprintf(w, `{"results":[%s]}`, strings.Join(rs, ","))
		case "/v1/vulns/GO-1":
			fmt.Fprint(w, `{"id":"GO-1","aliases":["CVE-2025-1","GHSA-1"],"summary":"The same, told by others"}`)
		case "/v1/vulns/GHSA-1", "/v1/vulns/GHSA-2":
			fmt.Fprint(w, `{"id":"GHSA-1","aliases":["CVE-2025-1"],"summary":"It breaks","database_specific":{"severity":"MODERATE"},
				"affected":[{"package":{"name":"cart"},"ranges":[{"events":[{"introduced":"1.0"},{"fixed":"1.0.5"}]},{"events":[{"introduced":"2.0"},{"fixed":"2.10.0"}]}]},
				{"package":{"name":"other"},"ranges":[{"events":[{"fixed":"9.9"}]}]}]}`)
		case "/v1/vulns/GHSA-old":
			fmt.Fprint(w, `{"id":"GHSA-old","withdrawn":"2025-01-01T00:00:00Z"}`)
		case "/v1/vulns/CVE-2025-3":
			fmt.Fprint(w, `{"id":"CVE-2025-3","details":"Long text\nmore","severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}],
				"affected":[{"ranges":[{"repo":"https://example.org/Net","events":[{"fixed":"`+strings.Repeat("a", 40)+`"}],"database_specific":{"extracted_events":[{"range":[{"fixed":"0.20.1"}]}]}}]}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestCheck(t *testing.T) {
	var sent []string
	s := database(t, &sent)
	fs, err := Check(context.Background(), s.URL, []code.Package{
		{Ecosystem: "npm", Name: "cart", Version: "2.9.0", Site: "package-lock.json:3"}, {Ecosystem: "npm", Name: "clean", Version: "1.0.0"},
		{Ecosystem: "GIT", Name: "https://example.org/net.git", Version: "v0.15.0"}, {Ecosystem: "GIT", Name: "https://example.org/x", Version: strings.Repeat("b", 40)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 {
		t.Fatalf("findings = %+v", fs)
	}
	if f := fs[0]; f.ID != "CVE-2025-3" || f.Severity != "critical" || f.Summary != "Long text" || fmt.Sprint(f.Fixed) != "[0.20.1]" {
		t.Errorf("the repository: %+v", f)
	}
	if f := fs[1]; f.ID != "CVE-2025-1" || f.Severity != "moderate" || f.Site != "package-lock.json:3" || fmt.Sprint(f.Fixed) != "[2.10.0]" {
		t.Errorf("the package: %+v", f)
	}
	if sent[0] != `{"version":"2.9.0","package":{"name":"cart","ecosystem":"npm"}}` || sent[3] != `{"commit":"`+strings.Repeat("b", 40)+`"}` {
		t.Errorf("sent = %q", sent)
	}
}

func TestFindingName(t *testing.T) {
	p := code.Package{Name: "cart", Version: "1.0"}
	if f := (&advisory{ID: "GO-4", Aliases: []string{"GHSA-4"}}).finding(p); f.ID != "GHSA-4" {
		t.Errorf("without a CVE, the name that others share = %s", f.ID)
	}
}

func TestCheck_noAnswer(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "", http.StatusTooManyRequests) }))
	defer s.Close()
	if fs, err := Check(context.Background(), s.URL, []code.Package{{Ecosystem: "npm", Name: "a", Version: "1"}}); err == nil || fs != nil {
		t.Errorf("without an answer it cannot look clean: %v", fs)
	}
}

func TestScore(t *testing.T) {
	for vector, expected := range map[string]float64{
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H": 9.8, "CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N": 6.1,
		"CVSS:3.0/AV:N/AC:H/PR:N/UI:R/S:U/C:L/I:N/A:N": 3.1, "CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:C/C:H/I:H/A:H": 9.9, "nonsense": 0,
	} {
		if n := score(vector); n != expected {
			t.Errorf("%s = %v, and should be %v", vector, n, expected)
		}
	}
}
