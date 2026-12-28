package report

import (
	"context"
	"testing"

	"hierax/internal/code"
	"hierax/internal/web"
)

func TestFromCode(t *testing.T) {
	r, err := code.Analyze(context.Background(), "../code/testdata/shop")
	if err != nil {
		t.Fatal(err)
	}
	r.Variables = []code.Variable{
		{Name: "VITE_API_SECRET", Browser: true, WasRead: []string{"a.js:1"}},
		{Name: "VITE_NAME", Browser: true, WasRead: []string{"a.js:2"}},
		{Name: "KEY", OutsideConfig: []string{"app/X.php:3"}},
	}
	i := FromCode(r)
	if len(i.Problems) != 2 || i.Problems[0].Site != "a.js:1" || i.Problems[1].Site != "app/X.php:3" {
		t.Errorf("problems = %+v", i.Problems)
	}
	if len(i.Routes) != len(r.Routes) || i.Summary[0] != "Laravel 12.1.0, PHP ^8.2." {
		t.Errorf("summary = %q", i.Summary)
	}
}

func TestFromWeb(t *testing.T) {
	i := FromWeb(&web.Result{Routes: []web.Route{
		{Route: "/.env", State: 200, Group: "file", Names: []string{"APP_KEY"}},
		{Route: "/api/export", State: 200, Group: "unused"},
		{Route: "/nothing", State: 404, Group: "no-signs"},
	}})
	if len(i.Problems) != 1 || len(i.Routes) != 2 || !i.Routes[1].Unlisted {
		t.Errorf("report = %+v", i)
	}
}
