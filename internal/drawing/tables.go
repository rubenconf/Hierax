package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/rules"
	"hierax/internal/schema"
)

const (
	tablesTogether = 14
	columnsWritten = 6
)

type Use struct {
	Writes []string `json:"writes"`
	Reads  []string `json:"reads"`
}

func (h *Facts) TableUses() map[string]Use {
	r := map[string]Use{}
	add := func(tables []string, q Request, writes bool) {
		for _, t := range tables {
			u := r[t]
			if u.Writes == nil {
				u = Use{[]string{}, []string{}}
			}
			if writes {
				u.Writes = append(u.Writes, q.Method+" "+q.Path)
			} else {
				u.Reads = append(u.Reads, q.Method+" "+q.Path)
			}
			r[t] = u
		}
	}
	for _, q := range h.requests() {
		add(q.Writes, q, true)
		add(q.Reads, q, false)
	}
	return r
}

func OfTables(name string, tables []schema.Table, around string) *Drawing {
	links, near := map[string]int{}, map[string]bool{around: true}
	for _, t := range tables {
		for _, c := range t.Columns {
			if c.To == "" || c.To == t.Name {
				continue
			}
			links[t.Name]++
			links[c.To]++
			if t.Name == around || c.To == around {
				near[t.Name], near[c.To] = true, true
			}
		}
	}
	shown := slices.Clone(tables)
	if around != "" {
		shown = slices.DeleteFunc(shown, func(t schema.Table) bool { return !near[t.Name] })
	}
	total := len(shown)
	slices.SortStableFunc(shown, func(a, b schema.Table) int {
		return cmp.Or(btoi(b.Name == around)-btoi(a.Name == around), links[b.Name]-links[a.Name], cmp.Compare(a.Name, b.Name))
	})
	shown = shown[:min(tablesTogether, len(shown))]
	slices.SortFunc(shown, func(a, b schema.Table) int { return cmp.Compare(a.Name, b.Name) })

	d := &Drawing{Title: name, Journeys: []Journey{}, Missing: []Fact{}}
	if left := total - len(shown); left > 0 {
		d.Note = fmt.Sprintf("%s not drawn: see the list.", plural(left, "table"))
	}
	levels := levelsOf(shown)
	for _, t := range shown {
		d.Nodes = append(d.Nodes, Node{ID: tableID(t.Name), Kind: "data", Shape: "table", Name: limit(t.Name, 30), Parts: rowsOf(t), Refs: []string{}, Evidence: []Fact{{Text: t.Name, Site: t.Site}}, Weight: 1, Level: levels[t.Name]})
	}
	for _, t := range shown {
		for _, c := range t.Columns {
			if c.To != "" && c.To != t.Name && slices.ContainsFunc(shown, func(o schema.Table) bool { return o.Name == c.To }) {
				d.Flows = append(d.Flows, Flow{From: tableID(t.Name), To: tableID(c.To), Carries: c.Name, Seen: !c.Inferred, Both: c.Many, Evidence: []string{c.Name}, Sites: []string{c.Site}})
			}
		}
	}
	d.Flows = oneEach(d.Flows)
	if len(d.Flows) > linesShown && around == "" {
		d.onlyMain()
	}
	d.noNulls()
	return d
}

func btoi(b bool) int { return map[bool]int{true: 1}[b] }

func tableID(name string) string { return "model-" + name }

func rowsOf(t schema.Table) []string {
	cs := slices.Clone(t.Columns)
	order := func(c schema.Column) int {
		return map[bool]int{true: 0, false: map[bool]int{true: 1, false: 2}[c.To != ""]}[c.Key]
	}
	slices.SortStableFunc(cs, func(a, b schema.Column) int { return order(a) - order(b) })
	rows := []string{}
	for i, c := range cs {
		if i == columnsWritten-1 && len(cs) > columnsWritten {
			rows = append(rows, fmt.Sprintf("+ %d more", len(cs)-i))
			break
		}
		rows = append(rows, map[bool]string{true: "# ", false: map[bool]string{true: "> ", false: "- "}[c.To != ""]}[c.Key]+c.Name)
	}
	return rows
}

func levelsOf(tables []schema.Table) map[string]int {
	deep, open := map[string]int{}, map[string]bool{}
	var enter func(t schema.Table) int
	enter = func(t schema.Table) int {
		if deep[t.Name] > 0 {
			return deep[t.Name]
		}
		open[t.Name] = true
		most := 0
		for _, c := range t.Columns {
			if i := slices.IndexFunc(tables, func(o schema.Table) bool { return o.Name == c.To }); i >= 0 && !open[c.To] {
				most = max(most, enter(tables[i]))
			}
		}
		open[t.Name] = false
		deep[t.Name] = most + 1
		return most + 1
	}
	last := 1
	for _, t := range tables {
		last = max(last, enter(t))
	}
	for n := range deep {
		deep[n] = last - deep[n] + 1
	}
	return deep
}

func rulesText(x rules.Table) string {
	var says []string
	if len(x.Anyone) > 0 {
		says = append(says, "anyone without an account can "+strings.Join(x.Anyone, ", ")+" all its "+x.Rows)
	}
	if len(x.SignedIn) > 0 {
		says = append(says, "anyone with an account can "+strings.Join(x.SignedIn, ", ")+" all its "+x.Rows)
	}
	if len(says) == 0 && x.Of != "Supabase" {
		return fmt.Sprintf("%s: no rule opens all its %s (%s)", x.Of, x.Rows, x.Site)
	}
	if len(says) == 0 {
		return fmt.Sprintf("Supabase: row level security is on, and no rule opens all its rows (%s)", x.Site)
	}
	if !x.Secured {
		says = append(says, "row level security is not on")
	}
	return fmt.Sprintf("%s: %s (%s)", x.Of, strings.Join(says, "; "), x.Site)
}

func TablesText(tables []schema.Table) string {
	const most, columns = 80, 30
	var b strings.Builder
	fmt.Fprintf(&b, "DATA MODEL, as the code declares it (%d tables)\n", len(tables))
	for i, t := range tables {
		if i == most {
			fmt.Fprintf(&b, "- and %d more\n", len(tables)-most)
			break
		}
		var cs []string
		for _, c := range t.Columns[:min(columns, len(t.Columns))] {
			s := c.Name
			if c.Key {
				s += " (key)"
			}
			if c.To != "" {
				s += " → " + c.To
			}
			if c.Many {
				s += " (several)"
			}
			if c.Inferred {
				s += " [inferred]"
			}
			cs = append(cs, s)
		}
		if n := len(t.Columns) - columns; n > 0 {
			cs = append(cs, fmt.Sprintf("and %d more", n))
		}
		fmt.Fprintf(&b, "- %s: %s (%s)\n", t.Name, strings.Join(cs, ", "), t.Site)
		if x := t.Rules; x != nil {
			b.WriteString("  " + rulesText(*x) + "\n")
		}
	}
	return b.String()
}
