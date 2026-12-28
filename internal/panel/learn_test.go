package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hierax/internal/drawing"
)

func TestWhatIsLearntCompletesTheMapAndIsKept(t *testing.T) {
	project, maps := t.TempDir(), t.TempDir()
	for name, text := range map[string]string{
		"app.js":        "const express = require('express');\nconst app = express();\nconst inside = express.Router();\ninside.get('/all', (req, res) => res.end());\napp.use('/whole', inside);\napp.get('/health', (req, res) => res.end());\n",
		"r/orders.js":   "const orders = require('../orders');\ndeclare(router, 'get', '/', [], orders.list);\ndeclare(router, 'post', '/', [mustEnter], orders.add);\ndeclare(router, 'delete', '/:id', [mustEnter], orders.drop);\ndeclare(router, 'get', '/old/all', [], orders.list);\ndeclare(router, 'get', '/new/all', [], orders.list);\n",
		"orders.js":     "exports.list = function (req, res) {};\nexports.add = function (req, res) {};\nexports.drop = function (req, res) {};\n",
		"r/shops.js":    "declare(router, 'get', '/', [], shops.list);\n",
		"test/other.js": "declare(router, 'get', '/never', [], x);\n",
	} {
		os.MkdirAll(filepath.Join(project, filepath.Dir(name)), 0o700)
		os.WriteFile(filepath.Join(project, name), []byte(text), 0o600)
	}
	open := func() *Panel {
		l, _, err := Listen(0)
		if err != nil {
			t.Fatal(err)
		}
		p := New(l, maps)
		p.names = noNames{}
		t.Cleanup(func() { p.Erase(); l.Close() })
		ready(t, p, project)
		return p
	}
	p := open()
	if text, err := p.Review(); err != nil || !strings.Contains(text, "- declare, 3 times, as in r/orders.js:4") {
		t.Fatalf("the word is not offered: %v\n%s", err, text)
	}
	if _, err := p.Learn("request", "r/orders.js:4", []string{"DELETE /api/orders/{id}"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Learn("access", "r/orders.js:3", []string{"mustEnter"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Learn("under", "r/shops.js:1", []string{"/api/shops"}, ""); err != nil {
		t.Fatal(err)
	}
	complete := func(p *Panel, when string) {
		p.mu.Lock()
		defer p.mu.Unlock()
		for text, enters := range map[string]bool{"GET /health": false, "GET /api/orders": false, "POST /api/orders": true, "DELETE /api/orders/{id}": true, "GET /api/shops": false} {
			q := ask(p, text)
			if q == nil || (len(q.Access) > 0) != enters {
				t.Errorf("%s, %s: %+v", when, text, q)
			}
		}
		if ask(p, "GET /never") != nil || len(p.read().Requests()) != 8 {
			t.Errorf("%s there are %d requests", when, len(p.read().Requests()))
		}
		if at := p.last.HandlerOf(drawing.Request{Method: "POST", Path: "/api/orders"}); at != "orders.js:2" {
			t.Errorf("%s its code is at %s", when, at)
		}
	}
	complete(p, "just learnt")
	if _, err := p.Learn("request", "app.js:6", []string{"GET /health"}, ""); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	if ask(p, "GET /whole/all") == nil || ask(p, "GET /all") != nil {
		t.Error("an address that was whole has been cut")
	}
	p.mu.Unlock()
	p.Erase()
	again := open()
	complete(again, "after opening it again")
	if _, err := again.Unlearn("r/shops.js"); err != nil {
		t.Fatal(err)
	}
	if _, err := again.Unlearn("r"); err != nil {
		t.Fatal(err)
	}
	again.mu.Lock()
	if n := len(again.read().Requests()); n != 2 {
		t.Errorf("with its folder left out there are %d", n)
	}
	again.mu.Unlock()
	if _, err := again.Unlearn("declare"); err != nil {
		t.Fatal(err)
	}
	again.mu.Lock()
	defer again.mu.Unlock()
	if n := len(again.read().Requests()); n != 2 {
		t.Errorf("after forgetting it there are %d", n)
	}
}
