package report

import (
	"fmt"
	"testing"

	"hierax/internal/rules"
	"hierax/internal/schema"
)

func TestOpenTables(t *testing.T) {
	got := ""
	for _, p := range openTables([]schema.Table{{Name: "plain"},
		{Name: "open", Rules: &rules.Table{Name: "open", Rows: "rows", Of: "Supabase", Anyone: []string{"read", "delete"}, Site: "a.sql:1"}},
		{Name: "people", Columns: []schema.Column{{Name: "email"}}, Rules: &rules.Table{Name: "people", Rows: "rows", Of: "Supabase", Secured: true, Anyone: []string{"read"}, Site: "a.sql:3"}},
		{Name: "list", Rules: &rules.Table{Name: "list", Rows: "rows", Of: "Supabase", Secured: true, Anyone: []string{"read"}, SignedIn: []string{"add"}, Site: "a.sql:2"}},
		{Name: "closed", Rules: &rules.Table{Name: "closed", Rows: "rows", Of: "Supabase", Secured: true}}}) {
		got += fmt.Sprintf("%s: %s (%s)\n", p.Severity, p.Title, p.Site)
	}
	want := `high: Anyone can read, delete all the rows of open (a.sql:1)
medium: Anyone can read all the rows of people (a.sql:3)
low: Anyone can read all the rows of list (a.sql:2)
medium: Anyone with an account can add rows to list (a.sql:2)
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
