package interpret

import (
	"context"
	"strings"
	"testing"
)

const rust = "use axum::Router;\n// listens on 9999\nasync fn main() {\n    let app = Router::new().route(\"/notes\", get(list));\n    let l = TcpListener::bind(\"0.0.0.0:3000\").await;\n}"

type liar struct{ answer string }

func (liar) Name() string { return "liar" }
func (l liar) Ask(_ context.Context, _, text, _ string) ([]byte, error) {
	for _, part := range []string{"5     let l = TcpListener", "1. line 4: GET /notes → request", "2. line 5: 3000 → port"} {
		if !strings.Contains(text, part) {
			panic(part + " is missing in " + text)
		}
	}
	return []byte(l.answer), nil
}

func TestAsk_onlyWhatIsWritten(t *testing.T) {
	p := Split(map[string]string{"main.rs": rust})[0]
	found, discarded, err := Ask(context.Background(), liar{`{"answers":[{"number":1,"kind":"request"},{"number":2,"kind":"table"},{"number":2,"kind":"port"},{"number":7,"kind":"port"},{"number":1,"kind":"none"}]}`}, p)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, f := range found {
		got = append(got, f.Kind+" "+f.What+" "+f.Site+" "+f.By)
	}
	if want := "request GET /notes main.rs:4 liar|port 3000 main.rs:5 liar"; strings.Join(got, "|") != want || discarded != 2 {
		t.Errorf("%q, %d discarded", got, discarded)
	}
	if _, _, err := Ask(context.Background(), liar{"I think it opens a port"}, p); err == nil {
		t.Error("it is not a response")
	}
}

func TestCandidates(t *testing.T) {
	for line, want := range map[string]string{
		`@DeleteMapping("/{id}")`:                               "DELETE /{id}:request",
		`@PreAuthorize("hasRole('ADMIN')")`:                     "@PreAuthorize:access hasRole('ADMIN'):access",
		`embeddedServer(Netty, port = 8080) {`:                  "8080:port",
		`app.MapGet("/notes", async () => x)`:                   "GET /notes:request",
		`db.query("SELECT a FROM notes JOIN users ON 1")`:       "notes:table users:table",
		`Command::new("ffmpeg").arg("-i")`:                      "ffmpeg:runs,file",
		`rest.getForObject("https://api.shop.org/x", S.class);`: "https://api.shop.org/x:talks",
		`fs::read("data/config.toml")`:                          "data/config.toml:file",
		`app.MapPost("/x", f => File.Write("/srv/x.txt"));`:     "POST /x:request /srv/x.txt:file",
		`app.Run("http://0.0.0.0:5000");`:                       "5000:port",
		`const string Kind = "application/json";`:               "",
		`println("Hello, user 8080");`:                          "",
		`// listen(8080)`:                                       "",
		`import org.springframework.security.Secured;`:          "",
	} {
		got := []string{}
		for _, c := range (Part{File: "a", First: 1, Lines: []string{line}}).candidates() {
			got = append(got, c.what+":"+strings.Join(c.kinds, ","))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s = %q", line, got)
		}
	}
}

func TestNote(t *testing.T) {
	parts := Split(map[string]string{"main.rs": rust})
	if q := parts[0].Questions(); !strings.HasPrefix(q, "main.rs\n1. line ") || !strings.Contains(q, "line 5: 3000 → port") {
		t.Errorf("the chat is told where to look: %s", q)
	}
	if f, err := Note(parts, "port", "3000", "main.rs:5"); err != nil || f.By != "the chat" {
		t.Error(f, err)
	}
	for _, x := range [][3]string{{"port", "3001", "main.rs:5"}, {"port", "3000", "main.rs:4"}, {"port", "3000", "other.rs:5"}, {"port", "3000", "../main.rs:5"}, {"vulnerable", "3000", "main.rs:5"}} {
		if f, err := Note(parts, x[0], x[1], x[2]); err == nil {
			t.Errorf("%v was noted: %+v", x, f)
		}
	}
}

func TestKeep(t *testing.T) {
	f, _ := Note(Split(map[string]string{"main.rs": rust}), "port", "3000", "main.rs:5")
	if r := Keep([]Finding{f}, Split(map[string]string{"main.rs": "\n\n" + rust})); len(r) != 1 || r[0].Site != "main.rs:7" {
		t.Errorf("it has moved: %+v", r)
	}
	if r := Keep([]Finding{f}, Split(map[string]string{"main.rs": strings.ReplaceAll(rust, "3000", "4000")})); len(r) != 0 {
		t.Errorf("that line is no longer there: %+v", r)
	}
}

func TestSplit(t *testing.T) {
	parts := Split(map[string]string{"a.rs": strings.Repeat("let a = 1;\n", 200), "b.rs": "let password = \"hunter2hunter2\";\nlisten(port);"})
	if len(parts) != 4 || parts[0].File != "b.rs" || strings.Contains(parts[0].Lines[0], "hunter2") || parts[2].First != 81 {
		t.Errorf("%d parts: %v", len(parts), parts)
	}
}
