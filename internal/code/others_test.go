package code

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hierax/internal/calls"
)

func TestFollowOthers(t *testing.T) {
	d := t.TempDir()
	for name, text := range map[string]string{
		"src/main.rs":       "fn main() { let app = Router::new().route(\"/notes\", get(list)); let l = TcpListener::bind(\"0.0.0.0:3000\"); }\nasync fn list(u: AuthUser) { sqlx::query(\"select a from notes\") }\n#[cfg(test)]\nmod tests { fn x() { call(\"https://a.test.org\"); } }\n",
		"web/index.html":    "<script>fetch('/notes')</script>\n",
		"migrations/x.rs":   "fn up() { table(\"other\") }\n",
		"other/Worker.java": "class Worker { public static void main(String[] a) { new Job().run(); } }\nclass Job { void run() { Runtime.getRuntime().exec(\"ffmpeg\"); } }\n",
	} {
		os.MkdirAll(filepath.Join(d, filepath.Dir(name)), 0o700)
		os.WriteFile(filepath.Join(d, name), []byte(text), 0o600)
	}
	r, err := Analyze(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Routes) != 1 || r.Routes[0].Access[0].Text != "AuthUser" || !r.Routes[0].Access[0].Inferred || r.Routes[0].Tables[0].Table != "notes" || r.Routes[0].UsedFrom[0].Text != "web/index.html" {
		t.Fatalf("%+v", r.Routes)
	}
	if n := len(r.Program.Triggers); n != 3 || !slices.ContainsFunc(r.Program.Functions, func(f *calls.Function) bool { return f.Kind == "screen" && f.CallsTo[0].To == r.Routes[0].fn }) {
		t.Errorf("%d starts, or the page does not ask for it", n)
	}
	if len(r.Reach.Doors) != 1 || r.Reach.Doors[0].Port != "3000" {
		t.Errorf("%+v", r.Reach.Doors)
	}
	asks := []string{}
	for _, p := range r.Unread() {
		if p.Asks() {
			asks = append(asks, p.File)
		}
	}
	if !slices.Equal(asks, []string{"other/Worker.java"}) {
		t.Errorf("only what is not clear is asked: %q", asks)
	}
}
