package drawing

import (
	"slices"
	"strings"
	"testing"
)

func TestReachOfAStranger(t *testing.T) {
	_, s := strangersOf(t, map[string]string{
		"index.php": `<?php
$app->get('/people', function () { $db->query("SELECT name, card FROM people"); });
$app->post('/people', function () { $db->query("INSERT INTO people VALUES (1)"); });
$app->get('/login', function () { $db->query("SELECT id FROM sessions"); });
`,
		"compose.yml": "services:\n  db:\n    image: postgres:16\n    ports: ['5432:5432']\n",
	}, Hosting{})
	d := s.Anyone.Draw
	if d == nil {
		t.Fatal("there is no drawing")
	}
	var lines []string
	for _, f := range d.Flows {
		lines = append(lines, f.From+" → "+f.To+": "+f.Carries)
		if f.Kind != kindOpen || f.Seen != (f.Carries != "no check found") {
			t.Errorf("the way in is not marked: %+v", f)
		}
	}
	slices.Sort(lines)
	want := []string{
		"outside → container-db: open", "outside → way-GET /people: no check found", "outside → way-POST /people: no check found",
		"way-GET /people → table-people: reads", "way-POST /people → table-people: writes",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got  %q\nwant %q", lines, want)
	}
	for _, n := range d.Nodes {
		if n.ID == "table-people" && (n.Role != "name, card" || len(n.Evidence) != 2) {
			t.Errorf("the table does not say what is read: %+v", n)
		}
		if n.Place == nil {
			t.Errorf("%s has no place", n.ID)
		}
	}
	if !strings.Contains(s.Text(), "the code behind it reads people: name, card") {
		t.Error(s.Text())
	}
	if s.Account.Draw != nil {
		t.Error("nothing asks for an account and it is drawn")
	}
}
