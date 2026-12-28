package code

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func summary(r *Result) (s []string) {
	for _, x := range r.Routes {
		var a, t, d []string
		for _, c := range x.Access {
			a = append(a, c.Text)
		}
		for _, u := range x.Tables {
			n := u.Table
			if u.Writes {
				n += "*"
			}
			t = append(t, n)
		}
		for _, c := range x.UsedFrom {
			d = append(d, c.Site)
		}
		slices.Sort(t)
		s = append(s, fmt.Sprintf("%s %s | %s | %s | %s | %s", x.Method, x.Path, strings.Join(a, ","), x.Action, strings.Join(t, ","), strings.Join(d, ",")))
	}
	slices.Sort(s)
	return s
}

func compares(t *testing.T, r *Result, expected string) {
	t.Helper()
	q := strings.Split(strings.Trim(expected, "\n"), "\n")
	slices.Sort(q)
	found := summary(r)
	for _, x := range q {
		if !slices.Contains(found, x) {
			t.Errorf("missing: %s", x)
		}
	}
	for _, x := range found {
		if !slices.Contains(q, x) {
			t.Errorf("extra:   %s", x)
		}
	}
}

func TestLaravelShop(t *testing.T) {
	r, err := Analyze(context.Background(), "testdata/shop")
	if err != nil {
		t.Fatal(err)
	}
	compares(t, r, `
GET / |  | HomeController@index | products | 
GET /notice-legal |  | view legal |  | resources/views/start.blade.php:2
GET /products |  | ProductController@index |  | resources/views/start.blade.php:1
GET /products/{product} |  | ProductController@show | cat_products,products | resources/views/products/show.blade.php:1
GET /orders | auth | OrderController@index | orders | 
POST /orders | auth | OrderController@store | orders*,payments* | resources/views/start.blade.php:3
DELETE /orders/{order} | auth,can:delete,order | OrderController@destroy | orders* | 
GET /orders/public |  | function in web.php:19 |  | 
GET /admin/users | auth,can:admin | AdminController@users | roles,users | 
GET|POST /contact |  | ContactController | messages* | resources/views/products/show.blade.php:2
POST /internal/categories | AuthenticateAdmin (group internal) | CategoryController@store | cat_products* | 
DELETE /internal/categories/{category} | AuthenticateAdmin (group internal) | CategoryController@destroy | cat_products* | 
GET /{anything else} |  | HomeController@nothing |  | 
GET /export |  | function in extra.php:3 | users | 
GET /api/v1/stock |  | StockController@index | products | 
PUT /api/v1/stock/{id} | auth:sanctum | StockController@update | products* | resources/js/stock.js:1
`)
	if len(r.Notices) != 1 || !strings.Contains(r.Notices[0], "routes/web.php:26") {
		t.Errorf("notices = %q", r.Notices)
	}
	for _, x := range r.Routes {
		if x.Path == "/orders" && (len(x.Others) != 2 || x.Others[1].Text != "check") {
			t.Errorf("custom middleware must be shown without taking it for access control: %+v", x.Others)
		}
		for _, u := range x.Tables {
			if u.Table == "products" && u.ByConvention || u.Table == "orders" && !u.ByConvention {
				t.Errorf("confidence of the table: %+v", u)
			}
			if x.Method == "POST" && u.Table == "payments" && u.Site != "app/Services/Payments.php:5" {
				t.Errorf("payments site = %s", u.Site)
			}
		}
		if x.Method == "PUT" && x.Access[0].Site != "app/Http/Controllers/StockController.php:5" {
			t.Errorf("access site = %s", x.Access[0].Site)
		}
	}
	var p []string
	for _, x := range r.Packages {
		p = append(p, fmt.Sprint(x.Ecosystem, " ", x.Name, " ", x.Version, " ", x.Direct, " ", x.Development, " ", x.Site))
	}
	if g := strings.Join(p, "\n"); g != `Packagist laravel/framework 12.1.0 true false composer.lock:4
Packagist monolog/monolog 3.8.0 false false composer.lock:8
Packagist phpunit/phpunit 11.0.0 false true composer.lock:14
npm axios 1.7.2 true true package-lock.json:5` {
		t.Errorf("packages:\n%s", g)
	}
}

func TestPlainPHP(t *testing.T) {
	r, err := Analyze(context.Background(), "testdata/vanilla")
	if err != nil {
		t.Fatal(err)
	}
	compares(t, r, `
GET /index.php |  | public/index.php | clients | 
POST /save.php | checks the session | public/save.php | clients*,counters* | public/index.php:7
`)
}

func TestLexer(t *testing.T) {
	ts := lexer("a<b> <?php $x = 'it\\'s'; # note\n#[Table('t')]\n$h = <<<SQL\n  select {$x}\n  SQL;\n$y?->z(\"a $x\"); // fin ?> html <?= 1")
	var g []string
	for _, x := range ts {
		g = append(g, fmt.Sprintf("%c%d:%s", x.k, x.l, x.t))
	}
	q := "v1:$x o1:= s1:it's o1:; o2:#[ i2:Table o2:( s2:t o2:) o2:] v3:$h o3:= s3:  select {$x} o5:; v6:$y o6:-> i6:z o6:( s6:a $x o6:) o6:; n6:1"
	if s := strings.Join(g, " "); s != q {
		t.Errorf("\ngot  %s\nwant %s", s, q)
	}
}

func inFolder(t *testing.T, root fstest.MapFS, folder, from string) {
	t.Helper()
	files := os.DirFS(from)
	fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !d.IsDir() {
			b, _ := fs.ReadFile(files, name)
			root[folder+name] = &fstest.MapFile{Data: b}
		}
		return nil
	})
}

func TestLaravelInsideAFolder(t *testing.T) {
	alone, err := Analyze(context.Background(), "testdata/shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"backend/", "apps/server/"} {
		root := fstest.MapFS{"web/src/main.js": {Data: []byte("fetch('/api/v1/stock')")}}
		inFolder(t, root, folder, "testdata/shop")
		r, err := AnalyzeFS(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		found := strings.ReplaceAll(strings.Join(summary(r), "\n"), folder, "")
		expected := strings.Replace(strings.Join(summary(alone), "\n"), "StockController@index | products | ", "StockController@index | products | web/src/main.js:1", 1)
		if !r.Laravel || found != expected {
			t.Errorf("%s:\n%s\nexpected:\n%s", folder, found, expected)
		}
	}
}

func TestLaravelBesideOtherPHP(t *testing.T) {
	root := fstest.MapFS{"status/index.php": {Data: []byte("<?php echo 'ok';")}}
	inFolder(t, root, "api/", "testdata/shop")
	inFolder(t, root, "store/", "testdata/shop")
	r, err := AnalyzeFS(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	pages := 0
	for _, x := range r.Routes {
		if strings.HasSuffix(x.Path, ".php") {
			pages++
			if x.Path != "/status/index.php" {
				t.Errorf("a class of Laravel is not a page: %s", x.Path)
			}
		}
	}
	if pages != 1 || !strings.Contains(strings.Join(r.Notices, "\n"), "another Laravel application in store/") {
		t.Errorf("pages = %d, notices = %q", pages, r.Notices)
	}
}
