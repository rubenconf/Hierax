package drawing

import (
	"slices"
	"strings"

	"hierax/internal/schema"
)

const kindOpen = "open"

func reachedByAnyone(t schema.Table) bool { return t.Rules != nil && len(t.Rules.Anyone) > 0 }

func openFirst(r ranking, tables []schema.Table) ranking {
	var open []string
	for _, t := range tables {
		if reachedByAnyone(t) {
			open = append(open, t.Name)
		}
	}
	rest := slices.DeleteFunc(slices.Clone(r.names), func(n string) bool { return slices.Contains(open, n) })
	all := append(open, rest...)
	if len(all) == 0 {
		return r
	}
	names := slices.Clone(all[:min(tablesShown, len(all))])
	slices.Sort(names)
	return ranking{names, r.left + len(all) - len(names)}
}

func (b *system) exposed(tables []schema.Table) {
	for _, t := range tables {
		if id := "table-" + t.Name; reachedByAnyone(t) && b.drawn(id) {
			b.join("outside", id, strings.Join(t.Rules.Anyone, ", "), true, t.Rules.Site)
			b.Flows[len(b.Flows)-1].Kind = kindOpen
		}
	}
}
