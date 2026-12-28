package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func opened(t *testing.T, folder, project string) *Panel {
	t.Helper()
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	p := New(l, "")
	t.Cleanup(p.Erase)
	p.folder, p.names = folder, noNames{}
	ready(t, p, project)
	return p
}

func TestWhatWasReviewedIsKept(t *testing.T) {
	folder, project := t.TempDir(), t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(project, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("app.js", `const express = require('express');
const app = express();
app.get('/orders', require('./orders').all);
app.delete('/users/:id', require('./users').remove);
custom('/hidden/reports', reports);
`)
	write("orders.js", "exports.all = function all(req, res) {\n  mustBeStaff(req);\n  res.end();\n}\n")
	write("users.js", "exports.remove = function remove(req, res) {\n  res.end();\n}\n")
	p := opened(t, folder, project)
	if text, _ := p.Review(); strings.Contains(text, "SINCE THE LAST TIME") || !strings.Contains(text, "DELETE /users/:id") {
		t.Fatal(text)
	}
	for _, n := range [][4]string{{"access", "mustBeStaff", "orders.js:2", "GET /orders"}, {"request", "GET /hidden/reports", "app.js:5", ""}} {
		if err := p.Note(n[0], n[1], n[2], n[3]); err != nil {
			t.Fatal(err)
		}
	}
	p.Erase()

	p = opened(t, folder, project)
	text, _ := p.Review()
	if !strings.Contains(text, "no file has changed") || !strings.Contains(text, "2 notes") || strings.Contains(text, "DELETE /users/:id (") {
		t.Error(text)
	}
	if q := ask(p, "GET /orders"); q == nil || len(q.Access) != 1 {
		t.Errorf("the note is lost: %+v", q)
	}
	if ask(p, "ANY /hidden/reports") == nil {
		t.Error("the noted request is lost")
	}
	p.Erase()

	write("orders.js", "exports.all = function all(req, res) {\n  res.end();\n}\n")
	p = opened(t, folder, project)
	text, _ = p.Review()
	if !strings.Contains(text, "1 files have changed: orders.js") || !strings.Contains(text, "GET /orders (") || strings.Contains(text, "DELETE /users/:id (") {
		t.Error(text)
	}
	saved, _ := filepath.Glob(filepath.Join(folder, "*.json"))
	if len(saved) != 1 {
		t.Fatal(saved)
	}
	if b, _ := os.ReadFile(saved[0]); strings.Contains(string(b), "res.end") {
		t.Error("it saves code")
	}
}
