package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hierax/internal/drawing"
)

func reviewed(t *testing.T) *Panel {
	t.Helper()
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	project := t.TempDir()
	for name, text := range map[string]string{
		"app.js": `const express = require('express');
const app = express();
app.get('/orders', (req, res) => res.json(all()));
app.delete('/orders/:id', remove);
function remove(req, res) {
  mustBeStaff(req);
  const key = "password=verysecretvalue123";
  res.end();
}
function another() { return "not of it"; }
custom('/hidden/reports', reports);
`,
		".env":        "TOKEN=invented\n",
		"haproxy.cfg": "frontend x\n",
	} {
		if err := os.WriteFile(filepath.Join(project, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p := New(l, "")
	t.Cleanup(p.Erase)
	p.names = noNames{}
	ready(t, p, project)
	return p
}

func ask(p *Panel, text string) *drawing.Request {
	for _, q := range p.read().Requests() {
		if q.Text == text {
			return &q
		}
	}
	return nil
}

func TestReviewGivesTheCodeOfWhatIsInDoubt(t *testing.T) {
	p := reviewed(t)
	text, err := p.Review()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"haproxy.cfg was not read", "DELETE /orders/:id", "mustBeStaff(req)", "No request is left"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "not of it") {
		t.Error("it goes beyond the end of the function")
	}
	if strings.Contains(text, "verysecretvalue123") {
		t.Error("it shows a secret")
	}
	if strings.Index(text, "DELETE /orders") > strings.Index(text, "GET /orders") {
		t.Error("what deletes goes first")
	}
	if again, _ := p.Review(); strings.Contains(again, "mustBeStaff") {
		t.Error("it repeats what was already given")
	}
}

func TestWhatTheChatNotesIsDrawn(t *testing.T) {
	p := reviewed(t)
	if err := p.Note("access", "mustBeStaff", "app.js:6", "DELETE /orders/:id"); err != nil {
		t.Fatal(err)
	}
	if q := ask(p, "DELETE /orders/:id"); q == nil || len(q.Access) != 1 || q.Access[0] != "mustBeStaff (interpreted)" {
		t.Errorf("the access is not on the request: %+v", q)
	}
	if err := p.Note("request", "GET /hidden/reports", "app.js:11", ""); err != nil {
		t.Fatal(err)
	}
	if ask(p, "/hidden/reports") == nil && ask(p, "ANY /hidden/reports") == nil {
		t.Errorf("the request is not drawn: %+v", p.read().Requests())
	}
	for _, wrong := range [][4]string{
		{"access", "isAdmin", "app.js:6", "DELETE /orders/:id"}, {"access", "mustBeStaff", "app.js:6", "GET /invented"},
		{"request", "GET /other", "app.js:11", ""}, {"access", "TOKEN", ".env:1", ""},
	} {
		if p.Note(wrong[0], wrong[1], wrong[2], wrong[3]) == nil {
			t.Errorf("it notes what is not in the code: %v", wrong)
		}
	}
}

func TestTheCodeIsReadWithoutLeavingTheProject(t *testing.T) {
	p := reviewed(t)
	if text, err := p.Code("app.js:4"); err != nil || !strings.Contains(text, "app.js:4  app.delete") || strings.Contains(text, "verysecretvalue123") {
		t.Errorf("%v\n%s", err, text)
	}
	for _, site := range []string{".env", "../app.js", "C:/Windows/win.ini", "/etc/passwd", "none.js"} {
		if _, err := p.Code(site); err == nil {
			t.Errorf("it reads %s", site)
		}
	}
	if text, err := p.Find("MUSTBE"); err != nil || !strings.HasPrefix(text, "app.js:6  mustBeStaff(req)") {
		t.Errorf("%v %q", err, text)
	}
	if text, _ := p.Find("invented"); strings.Contains(text, ".env") {
		t.Errorf("it finds in the .env: %q", text)
	}
}
