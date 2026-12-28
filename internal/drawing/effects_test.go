package drawing

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/code"
)

func changedClinic(t *testing.T, change map[string][]string) *Facts {
	t.Helper()
	m, root := fstest.MapFS{}, os.DirFS("../code/testdata/clinic")
	fs.WalkDir(root, ".", func(n string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(root, n)
			text := string(b)
			if c := change[n]; c != nil {
				if !strings.Contains(text, c[0]) {
					t.Fatalf("%s does not contain %q", n, c[0])
				}
				text = strings.Replace(text, c[0], c[1], 1)
			}
			m[n] = &fstest.MapFile{Data: []byte(text)}
		}
		return nil
	})
	r, err := code.AnalyzeFS(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	return FromCode(r, "clinic")
}

func TestEffects(t *testing.T) {
	post := "Route::post('/visits', [VisitController::class, 'store'])->middleware('open');"
	protected := map[string][]string{"routes/web.php": {post, strings.Replace(post, "'open'", "['open', 'auth']", 1)}}
	before := changedClinic(t, protected)
	now := changedClinic(t, map[string][]string{
		"routes/web.php":                           {post, post + "\nRoute::delete('/visits/{visit}', [VisitController::class, 'destroy']);"},
		"app/Services/SharedAgenda.php":            {"return $visit;", "\\DB::table('invoices')->insert([]); Http::post('https://pay.example.net/charge'); return $visit;"},
		"app/Http/Controllers/VisitController.php": {"public function index", "public function destroy(Visit $visit) { $visit->delete(); }\n    public function index"},
	})
	var got []string
	for _, e := range now.Effects(before) {
		got = append(got, e.String())
	}
	expected := []string{
		"POST /visits now calls pay.example.net [look at this first] (app/Services/SharedAgenda.php:11)",
		"POST /visits no longer asks for auth [look at this first] (routes/web.php:6)",
		"DELETE /visits/{visit} is new: no access control found, writes the table visits [look at this first] (routes/web.php:7)",
		"The application now talks to pay.example.net [look at this first] (app/Services/SharedAgenda.php:11)",
		"POST /visits now writes the table invoices (app/Services/SharedAgenda.php:11)",
	}
	if !slices.Equal(got, expected) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(expected, "\n"))
	}
	for _, c := range now.Since(before) {
		if c.Name == "SharedAgenda.book()" && !slices.Equal(c.UsedBy, []string{"POST /visits"}) {
			t.Errorf("used by %q", c.UsedBy)
		}
	}
	before.Leaves = func(string) bool { return true }
	if e, c := now.Effects(before), now.Since(before); len(e) != 0 || len(c) != 0 {
		t.Errorf("what git ignores is not a change: %v, %v", e, c)
	}
	if e := now.Effects(now); len(e) != 0 {
		t.Errorf("the same code does the same: %+v", e)
	}
}

func TestOpened(t *testing.T) {
	read := func(rule, port string) *Facts {
		r, err := code.AnalyzeFS(t.Context(), fstest.MapFS{
			"package.json":       {Data: []byte(`{"dependencies":{"next":"14.1.0"}}`)},
			"app/page.tsx":       {Data: []byte("export default function Page() { return <p/>; }")},
			"firestore.rules":    {Data: []byte("service cloud.firestore {\n match /databases/{database}/documents {\n  match /orders/{id} { allow read: if " + rule + "; }\n }\n}")},
			"docker-compose.yml": {Data: []byte("services:\n  db:\n    image: postgres:16\n    ports: ['" + port + "5432:5432']\n")},
		})
		if err != nil {
			t.Fatal(err)
		}
		return FromCode(r, "shop")
	}
	var got []string
	for _, e := range read("true", "").Effects(read("request.auth != null", "127.0.0.1:")) {
		got = append(got, e.String())
	}
	want := []string{
		"The application now lets anyone connect to db, port 5432 [look at this first] (docker-compose.yml:4)",
		"The application now lets anyone without an account read all the documents of orders [look at this first] (firestore.rules:3)",
		"The application now opens the port 5432 of docker-compose.yml, reachable from other devices on the network [look at this first] (docker-compose.yml:4)",
		"The application no longer opens the port 5432 of docker-compose.yml, reachable from this computer (docker-compose.yml:4)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}
