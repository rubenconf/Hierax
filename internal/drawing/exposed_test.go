package drawing

import (
	"fmt"
	"testing"
)

func TestOpenTables(t *testing.T) {
	files := map[string]string{
		"package.json":        `{"dependencies":{"next":"14.1.0","@supabase/supabase-js":"2.39.0"}}`,
		"app/orders/page.tsx": `export default function Page() { supabase.from("orders").select("*"); return <p/>; }`,
		"supabase/migrations/1.sql": "create table orders (id int);\nalter table orders enable row level security;\ncreate policy a on orders for select using (true);\n" +
			"create table mine (id int);\nalter table mine enable row level security;\n",
	}
	for i := range tablesShown + 3 {
		files["supabase/migrations/1.sql"] += fmt.Sprintf("create table a%d (id int);\nalter table a%d enable row level security;\n", i, i)
	}
	got := ""
	for _, f := range systemOf(t, files).Flows {
		if f.Kind == kindOpen {
			got += fmt.Sprintln(f.From, f.To, f.Carries, f.Seen, f.Sites)
		}
	}
	if want := "outside table-orders read true [supabase/migrations/1.sql:3]\n"; got != want {
		t.Errorf("open lines:\n%s\nwant\n%s", got, want)
	}
}
