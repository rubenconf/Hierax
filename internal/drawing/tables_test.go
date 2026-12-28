package drawing

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"hierax/internal/code"
	"hierax/internal/schema"
)

func TestOfTables(t *testing.T) {
	tables := []schema.Table{{Name: "users", Site: "a.sql:1", Columns: []schema.Column{{Name: "name"}, {Name: "id", Key: true}, {Name: "boss_id", To: "users"}}}}
	for i := range 20 {
		tables = append(tables, schema.Table{Name: fmt.Sprintf("t%02d", i), Columns: []schema.Column{{Name: "user_id", To: "users", Inferred: i == 0}}})
	}
	d := OfTables("x", tables, "")
	users := pieceNamed(t, d, "users")
	if strings.Join(users.Parts, "|") != "# id|> boss_id|- name" || len(d.Nodes) != tablesTogether || !strings.HasPrefix(d.Note, "7 tables") {
		t.Errorf("%q, %d nodes, %q", users.Parts, len(d.Nodes), d.Note)
	}
	if f := d.Flows[0]; f.To != users.ID || f.Seen || pieceNamed(t, d, "t00").Level >= users.Level {
		t.Errorf("flow = %+v", f)
	}
	if d = OfTables("x", tables, "t19"); len(d.Nodes) != 2 || d.Note != "" {
		t.Errorf("around t19: %+v", d.Nodes)
	}
}

func TestTableUses(t *testing.T) {
	h := &Facts{routes: []code.Route{{Method: "PUT|PATCH", Path: "/a", Tables: []code.TableUse{{Table: "a", Writes: true}, {Table: "b"}}}}}
	if u := h.TableUses(); !slices.Equal(u["a"].Writes, []string{"PUT /a", "PATCH /a"}) || len(u["b"].Reads) != 2 {
		t.Errorf("uses = %+v", u)
	}
}

func TestTablesText(t *testing.T) {
	g := TablesText([]schema.Table{{Name: "a", Site: "x.sql:3", Columns: []schema.Column{{Name: "id", Key: true}, {Name: "b_id", To: "b", Inferred: true}}}})
	if !strings.Contains(g, "- a: id (key), b_id → b [inferred] (x.sql:3)") {
		t.Error(g)
	}
}
