package drawing

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/code"
	"hierax/internal/containers"
)

func TestTrip(t *testing.T) {
	s := &containers.System{Containers: []containers.Container{
		{ID: "result", Name: "result", Ports: []containers.Port{{Outside: "8081", Inside: "80", Site: "compose.yml:9"}}, Links: []containers.Link{{To: "db", Via: "server.js", Site: "server.js:21"}}},
		{ID: "vote", Name: "vote", Links: []containers.Link{{To: "db", Waits: true, Site: "compose.yml:4"}}},
		{ID: "db", Name: "db"},
	}}
	d := OfContainers("shop", s)
	trip, err := d.Trip([]string{"user", "result", "db", "result", "user"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Path != nil || len(trip.Path.Steps) != 5 || trip.Path.Steps[2].Back || !trip.Path.Steps[3].Back || trip.Path.Steps[2].Site != "server.js:21" {
		t.Errorf("steps = %+v", trip.Path.Steps)
	}
	if text := trip.TripText(); !strings.Contains(text, "3. result → db: server.js (server.js:21)") || !strings.Contains(text, "Not used: vote") {
		t.Errorf("text = %s", text)
	}
	for _, bad := range [][]string{{"user"}, {"user", "db"}, {"vote", "db"}, {"user", "nobody"}} {
		if _, err := d.Trip(bad); err == nil {
			t.Errorf("%v should not be drawn", bad)
		}
	}
	if _, err := d.Trip([]string{"user", "db"}); !strings.Contains(err.Error(), "one can go to: result") {
		t.Errorf("it does not say where one can go: %v", err)
	}
}

func TestTripInCode(t *testing.T) {
	h := factsOf(t, map[string]string{
		"pom.xml": "<project/>",
		"src/UserController.java": `@RestController
public class UserController {
    private final CreateUser create;
    @PostMapping("/users")
    public void add() { create.run(); }
}`,
		"src/CreateUser.java": `public class CreateUser {
    private final Users users;
    private final Mailer mailer;
    public void run() { users.exists(); users.insert(); mailer.send(); }
}`,
		"src/Users.java": `public class Users {
    private JdbcTemplate db;
    public void exists() { db.query("SELECT id FROM people"); }
    public void insert() { db.update("INSERT INTO people (name) VALUES (?)"); }
}`,
		"src/Mailer.java": "public class Mailer {\n    public void send() { }\n}",
	})
	d := h.Sketch()
	_, trip, err := h.Trip(d, []string{"user", "POST /users", "people.read", "people.write", "UserController"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range trip.Path.Steps {
		got = append(got, map[bool]string{true: "back to "}[s.Back]+s.Function)
	}
	want := "POST /users, UserController.add(), CreateUser.run(), Users.exists(), people.read(), back to Users.exists(), back to CreateUser.run(), Users.insert(), people.write(), back to Users.insert(), back to CreateUser.run(), back to UserController.add()"
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("trip = %s\nwant   %s", s, want)
	}
	if _, _, err := h.Trip(d, []string{"Mailer", "people"}); err == nil {
		t.Error("the mailer calls nobody")
	}
}

func factsOf(t *testing.T, files map[string]string) *Facts {
	t.Helper()
	root := fstest.MapFS{}
	for name, text := range files {
		root[name] = &fstest.MapFile{Data: []byte(text)}
	}
	r, err := code.AnalyzeFS(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return FromCode(r, "example")
}

func TestCallsOfAProjectWithoutKnownRequests(t *testing.T) {
	h := factsOf(t, map[string]string{
		"lib/order.rb": "class Order\n  def close\n    Invoice.send_all\n  end\nend\n",
		"lib/bill.rb":  "class Invoice\n  def self.send_all\n    Mailer.deliver\n  end\nend\n",
		"lib/mail.rb":  "class Mailer\n  def self.deliver\n    1\n  end\nend\n",
	})
	d := h.Sketch()
	if len(d.Nodes) != 3 || len(d.Flows) != 2 {
		t.Errorf("%d pieces and %d connections", len(d.Nodes), len(d.Flows))
	}
	_, painted, err := h.Paint(d, "Order.close", "Mailer.deliver")
	if err != nil || len(painted.Path.Steps) != 3 {
		t.Errorf("%v %+v", err, painted)
	}
	if h.followed {
		t.Error("its requests were not read, and it says that they were")
	}
}

func TestCallsNextToAnotherLanguage(t *testing.T) {
	order := "class Order\n  def close\n    Invoice.send_all\n  end\nend\nclass Invoice\n  def self.send_all\n    1\n  end\nend\n"
	java := "class Main { public static void main(String[] a) { new Job().run(); } }\nclass Job { void run() { Runtime.getRuntime().exec(\"ffmpeg\"); } }\n"
	h := factsOf(t, map[string]string{"lib/order.rb": order, "lib/other.rb": "class Other\nend\n", "Main.java": java})
	if _, _, err := h.Paint(h.Sketch(), "Order.close", "Invoice.send_all"); err != nil || h.followed {
		t.Error(err, h.followed)
	}
	h = factsOf(t, map[string]string{"a.c": "int one() { return 1; }\n", "b.c": "int two() { return 2; }\n", "tool.lua": "function go() return 1 end\n"})
	if h.program != nil {
		t.Error("a script on the side has taken the place of the project")
	}
}
