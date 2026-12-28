package code

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRouterWrittenByHand(t *testing.T) {
	r, err := Analyze(context.Background(), "testdata/router")
	if err != nil {
		t.Fatal(err)
	}
	compares(t, r, `
GET / |  | App/Views/home.php |  | 
GET /about |  | App/Views/about.php |  | 
POST /api/orders |  | OrderController@create | orders* | js/orders.js:2
DELETE /api/orders/last | checks the session | OrderController@remove | orders* | 
GET /status.php |  | status.php |  | 
ANY /login |  | OrderController@enter |  | 
ANY /help |  | function |  | 
ANY /mine |  | OrderController@mine | 24_shelves | 
GET /api/orders |  | OrderController@all | orders | js/orders.js:1
`)
	if n := strings.Join(r.Notices, "\n"); !strings.Contains(n, "compared by hand") || !strings.Contains(n, ".htaccess") {
		t.Errorf("it does not say what may be missing:\n%s", n)
	}
}

func TestWhatTheServerAsksCountsForTheRoute(t *testing.T) {
	d := t.TempDir()
	for name, text := range map[string]string{
		"main.go":    "package main\n\nimport \"net/http\"\n\nfunc main() {\n\thttp.HandleFunc(\"GET /admin/users\", users)\n\thttp.HandleFunc(\"GET /orders\", users)\n}\n\nfunc users(w http.ResponseWriter, r *http.Request) {}\n",
		"nginx.conf": "server {\n  location /admin { auth_basic x; proxy_pass http://app; }\n  location / { proxy_pass http://app; }\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Analyze(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]Quote{}
	for _, x := range r.Routes {
		got[x.Path] = x.Access
	}
	if a := got["/admin/users"]; len(a) != 1 || a[0] != (Quote{"a password, asked by nginx", "nginx.conf:2", true}) || len(got["/orders"]) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestRoutersOfPHPLibraries(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "index.php"), []byte(`<?php
use App\Orders;
require 'Orders.php';
$app->get('/orders', [Orders::class, 'all']);
$app->group('/admin', function ($group) {
    $group->delete('/orders/{id}', Orders::class . ':remove');
});
$app->post('/hello', function ($request, $response) { return $response; });
$r->addRoute(['GET', 'POST'], '/both', 'App\Orders@all');
$routes->get('list/(:num)', 'Orders::all/$1');
$cache->get('/not-a-route', 'x');
`), 0o600)
	os.WriteFile(filepath.Join(d, "Orders.php"), []byte(`<?php
namespace App;
class Orders {
    public function all() { return $this->db->query("SELECT id FROM orders"); }
    public function remove() { $this->db->query("DELETE FROM orders"); }
}
`), 0o600)
	r, err := Analyze(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	compares(t, r, `
POST /hello |  | function |  | 
GET /Orders.php |  | Orders.php |  | 
GET /orders |  | Orders@all | orders | 
DELETE /admin/orders/{id} |  | Orders@remove | orders* | 
GET /both |  | Orders@all | orders | 
GET /list/(:num) |  | Orders@all | orders | 
POST /both |  | Orders@all | orders | 
`)
}
