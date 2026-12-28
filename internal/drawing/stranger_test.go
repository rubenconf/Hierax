package drawing

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/code"
	"hierax/internal/hosting"
)

func strangersOf(t *testing.T, files map[string]string, o Hosting) (*Drawing, Strangers) {
	t.Helper()
	root := fstest.MapFS{}
	for name, text := range files {
		root[name] = &fstest.MapFile{Data: []byte(text)}
	}
	r, err := code.AnalyzeFS(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	h := FromCode(r, "shop")
	d := h.OfSystem("shop", r.Containers, r.Reach, r.Data, o)
	return d, h.Strangers(d, r.Containers, r.Data, o)
}

func said(can []Can) (r []string) {
	for _, c := range can {
		r = append(r, c.Kind+": "+c.Text)
	}
	return r
}

var shopRoutes = map[string]string{
	"artisan": "<?php", "composer.json": `{"require":{"laravel/framework":"^11.0"}}`,
	"routes/api.php": `<?php
Route::post('/login', [LoginController::class, 'store']);
Route::delete('/customers/{id}', [CustomerController::class, 'destroy']);
Route::middleware('auth')->get('/orders', [OrderController::class, 'index']);
Route::middleware('role:admin')->delete('/orders/{id}', [OrderController::class, 'destroy']);
`,
	"compose.yml": "services:\n  db:\n    image: postgres:16\n    ports: ['5432:5432']\n  cache:\n    image: redis:7\n    ports: ['127.0.0.1:6379:6379']\n",
}

func TestStrangers(t *testing.T) {
	d, s := strangersOf(t, shopRoutes, Hosting{Scans: []hosting.Scan{{Server: "one.test", Open: []hosting.Open{{Port: 6379, Is: "Redis", NoPassword: true}, {Port: 22, Is: "SSH"}}}}})
	if got, want := said(s.Anyone.Can), []string{"sure: Connect to db, port 5432", "sure: Use Redis without a password, port 6379", "unchecked: Delete a customer", "usual: Send something to /api/login"}; !slices.Equal(got, want) {
		t.Errorf("anyone: %q\nwant %q", got, want)
	}
	if got, want := said(s.Account.Can), []string{"account: Read orders"}; !slices.Equal(got, want) {
		t.Errorf("with an account: %q\nwant %q", got, want)
	}
	for _, x := range []struct {
		id              string
		anyone, account bool
	}{{"outside", true, true}, {"container-db", true, true}, {"container-cache", false, false}, {"server-one.test", true, true}, {"port-one.test-6379", true, true}} {
		if slices.Contains(s.Anyone.Nodes, x.id) != x.anyone || slices.Contains(s.Account.Nodes, x.id) != x.account {
			t.Errorf("%s is lit in the wrong way", x.id)
		}
	}
	for _, n := range d.Nodes {
		for _, e := range n.Evidence {
			if lit := slices.Contains(s.Anyone.Nodes, n.ID); e.Text == "GET /api/orders" && lit && len(n.Evidence) == 1 {
				t.Errorf("%s asks for an account and it is lit", n.ID)
			}
		}
	}
	if a := s.Anyone.Can[2].Ask; !strings.Contains(a, "DELETE /api/customers/{id} at routes/api.php:3") || !strings.Contains(a, "there can be one that it does not see") {
		t.Error(a)
	}
	if text := s.Text(); !strings.Contains(text, "- Delete a customer (DELETE /api/customers/{id} routes/api.php:3)") {
		t.Error(text)
	}
}

func TestStrangersInSupabase(t *testing.T) {
	d, s := strangersOf(t, map[string]string{
		"package.json":              `{"dependencies":{"next":"14.1.0","@supabase/supabase-js":"2.39.0"}}`,
		"app/orders/page.tsx":       `export default function Page() { supabase.from("orders").select("*"); return <p/>; }`,
		"supabase/migrations/1.sql": "create table orders (id int);\nalter table orders enable row level security;\ncreate policy a on orders for select using (true);\ncreate table mine (id int);\nalter table mine enable row level security;\n",
	}, Hosting{})
	if got := said(s.Anyone.Can); !slices.Contains(got, "sure: Read all the rows of orders") {
		t.Errorf("%q", got)
	}
	if !slices.Contains(s.Anyone.Nodes, "table-orders") || slices.Contains(s.Anyone.Nodes, "table-mine") {
		t.Errorf("lit: %q", s.Anyone.Nodes)
	}
	for _, i := range s.Anyone.Lines {
		if f := d.Flows[i]; !slices.Contains(s.Anyone.Nodes, f.From) || !slices.Contains(s.Anyone.Nodes, f.To) {
			t.Error(fmt.Sprint("a lit line goes to a piece that is not: ", f.From, " ", f.To))
		}
	}
}

func TestStrangersOfASmallApp(t *testing.T) {
	r, err := code.AnalyzeFS(t.Context(), fstest.MapFS{"app.py": {Data: []byte("from flask import Flask\napp = Flask(__name__)\n\n@app.delete('/orders/<id>')\ndef gone(id):\n    pass\n")}})
	if err != nil {
		t.Fatal(err)
	}
	h := FromCode(r, "shop")
	s := h.Strangers(h.OfSystem("shop", nil, r.Reach, r.Data, Hosting{}), nil, r.Data, Hosting{})
	if s.Note != "" || len(s.Anyone.Can) != 1 || s.Anyone.Can[0].Text != "Delete an order" {
		t.Errorf("got %+v", s)
	}
}
