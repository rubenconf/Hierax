package rules

import (
	"fmt"
	"testing"
	"testing/fstest"
)

func read(files map[string]string) (r []string) {
	root := fstest.MapFS{}
	for n, text := range files {
		root[n] = &fstest.MapFile{Data: []byte(text)}
	}
	for _, t := range Read(root) {
		r = append(r, fmt.Sprint(t.Name, " anyone", t.Anyone, " signed in", t.SignedIn, " ", t.Site))
	}
	return r
}

func TestRead(t *testing.T) {
	got := read(map[string]string{
		"supabase/migrations/1_first.sql": `-- alter table open enable row level security;
create table open (id int);
create table if not exists public."Notes" (id int, body text default 'a;b');
create table private.hidden (id int);
create table orders (id int);
create table gone (id int);
create table kept (id int);
create table members (id int);
alter table public."Notes" enable row level security;
alter table orders enable row level security;
alter table members enable row level security;
create policy "all see" on orders for select using (true);
create policy "it's anyone" on orders for insert to anon with check ( true );
create policy mine on public."Notes" using (auth.uid() = owner);
create policy m on members to authenticated using (true);
create function f() returns void as $$ begin drop table open; end $$ language plpgsql;`,
		"supabase/migrations/2_later.sql": `drop table gone;
revoke all on table kept from anon, authenticated;
drop policy "all see" on orders;`,
		"db/other.sql": `create table elsewhere (id int);`,
	})
	want := []string{
		"Notes anyone[] signed in[] supabase/migrations/1_first.sql:3",
		"members anyone[] signed in[read add change delete] supabase/migrations/1_first.sql:15",
		"open anyone[read add change delete] signed in[] supabase/migrations/1_first.sql:2",
		"orders anyone[add] signed in[] supabase/migrations/1_first.sql:13",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("tables:\n%v\nwant:\n%v", got, want)
	}
}

func TestRead_narrowed(t *testing.T) {
	got := read(map[string]string{"supabase/schemas/a.sql": `create table a (id int); alter table a enable row level security;
create policy x on a using (true); create policy y on a as restrictive for delete using (false);`})
	if want := "[a anyone[read add change] signed in[] supabase/schemas/a.sql:2]"; fmt.Sprint(got) != want {
		t.Errorf("got %v, want %s", got, want)
	}
}

func TestRead_unsure(t *testing.T) {
	got := read(map[string]string{"supabase/migrations/1.sql": `create table a (id int);
do $$ begin execute format('alter table %I enable row level security', 'a'); end $$;`})
	if len(got) != 0 {
		t.Errorf("the database secures it by itself, and it is told as open: %v", got)
	}
}
