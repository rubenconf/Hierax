package panel

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hierax/internal/report"
)

func TestAsksOutsideByItself(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.Write([]byte(`{"results":[{"vulns":[{"id":"CVE-2025-1"}]}]}`))
			return
		}
		w.Write([]byte(`{"id":"CVE-2025-1","summary":"It breaks"}`))
	}))
	defer s.Close()
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	project := t.TempDir()
	write := func(version string) {
		os.WriteFile(filepath.Join(project, "requirements.txt"), []byte("flask=="+version+"\n"), 0o600)
	}
	write("2.0.1")
	os.WriteFile(filepath.Join(project, "app.js"), []byte("fetch('https://api.pay.example/orders')\n"), 0o600)
	p := New(l, "")
	p.advisories, p.names = s.URL, noNames{}
	p.AskOutside()
	ready(t, p, project)
	defer p.Erase()
	knows := func(version string) bool {
		for range 400 {
			p.mu.Lock()
			c, hosts := p.status.Checked, len(p.status.Hosts)
			p.mu.Unlock()
			if c != nil && len(c.Findings) == 1 && c.Findings[0].Version == version && hosts > 0 {
				return true
			}
			time.Sleep(20 * time.Millisecond)
		}
		return false
	}
	if !knows("2.0.1") {
		t.Fatalf("checked = %+v, hosts = %+v", p.status.Checked, p.status.Hosts)
	}
	write("2.0.22")
	if !knows("2.0.22") {
		t.Error("a new version is read and checked again")
	}
}

func TestOpeningAWebLooksAround(t *testing.T) {
	site := httptest.NewServer(http.NotFoundHandler())
	defer site.Close()
	open := func(outside, stealth bool) *Panel {
		l, _, err := Listen(0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		p := New(l, "")
		p.names, p.outside, p.stealth = noNames{}, outside, stealth
		ready(t, p, site.URL)
		t.Cleanup(func() { p.Erase() })
		return p
	}
	scanned := func(p *Panel) bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return len(p.status.Scans) == 1 && p.status.Scans[0].Server == "127.0.0.1"
	}
	quiet, light, p := open(false, false), open(true, true), open(true, false)
	for i := 0; i < 200 && !scanned(p); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !scanned(p) {
		t.Error("the ports of a web are tried by themselves")
	}
	if err := p.Knock(t.Context(), "127.0.0.1"); err != nil {
		t.Errorf("asking again for the same server waits for the one that is going: %v", err)
	}
	if scanned(quiet) || scanned(light) {
		t.Error("with -offline or -stealth nothing is tried")
	}
}

func TestLookAroundTellsWhatItCouldNot(t *testing.T) {
	registers := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[{"dns_names":["old.pay.example"]}]`))
	}))
	defer registers.Close()
	p := &Panel{names: noNames{}, registers: []string{registers.URL + "/?q="}}
	p.status.Report = &report.Report{}
	(&analysis{Panel: p}).lookAround(t.Context(), "www.pay.example")
	if len(p.status.Domains) != 1 || len(p.status.Report.Notices) != 1 || !strings.HasPrefix(p.status.Report.Notices[0], "Ports not tried: www.pay.example") {
		t.Errorf("domains = %+v, notices = %q", p.status.Domains, p.status.Report.Notices)
	}
}
