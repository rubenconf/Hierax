package panel

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hierax/internal/drawing"
)

func TestCheckSoftware(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.Write([]byte(`{"results":[{"vulns":[{"id":"CVE-2025-1"}]}]}`))
			return
		}
		w.Write([]byte(`{"id":"CVE-2025-1","summary":"It breaks","affected":[{"package":{"name":"flask"},"ranges":[{"events":[{"fixed":"2.0.2"}]}]}]}`))
	}))
	defer s.Close()
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	project := t.TempDir()
	os.WriteFile(filepath.Join(project, "requirements.txt"), []byte("flask==2.0.1\n"), 0o600)
	p := New(l, "")
	p.advisories = s.URL
	ready(t, p, project)
	defer p.Erase()
	if p.status.Checked != nil {
		t.Error("nothing is asked until someone wants it")
	}
	text, err := p.CheckSoftware(t.Context())
	if err != nil || !strings.Contains(text, "CVE-2025-1 [severity not given] flask 2.0.1: It breaks. Fixed in 2.0.2 (requirements.txt:1)") {
		t.Errorf("%v\n%s", err, text)
	}
	if p.status.Checked == nil || len(p.status.Checked.Findings) != 1 {
		t.Errorf("checked = %+v", p.status.Checked)
	}
	p.status.putPackages(nil)
	if p.status.Checked != nil {
		t.Error("with other versions the previous check is not valid")
	}
}

func TestVersionsAreDrawnInAnyProject(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no containers":            {map[string]string{"requirements.txt": "flask==2.0.1\n"}, "packages ."},
		"a Dockerfile in a folder": {map[string]string{"api/Dockerfile": "FROM python:3.12\n", "api/requirements.txt": "flask==2.0.1\n", "page/requirements.txt": "jinja2==3.0.0\n"}, "container-,packages page"},
	} {
		l, _, err := Listen(0)
		if err != nil {
			t.Fatal(err)
		}
		project := t.TempDir()
		for file, text := range c.files {
			os.MkdirAll(filepath.Dir(filepath.Join(project, file)), 0o700)
			os.WriteFile(filepath.Join(project, file), []byte(text), 0o600)
		}
		p := New(l, "")
		ready(t, p, project)
		v, err := p.versionsView(nil)
		if err != nil {
			t.Fatal(err)
		}
		d := v.(map[string]any)["drawing"].(*drawing.Drawing)
		ids := []string{}
		for _, n := range d.Nodes {
			ids = append(ids, n.ID)
		}
		if got := strings.Join(ids, ","); got != c.want || d.Flows == nil {
			t.Errorf("%s: %s, flows = %v", name, got, d.Flows)
		}
		if held := v.(map[string]any)["software"].(map[string]runs)[strings.TrimPrefix(ids[0], "container-")]; len(held.Packages) == 0 {
			t.Errorf("%s: its packages are not in it: %+v", name, held)
		}
		p.Erase()
		l.Close()
	}
}
