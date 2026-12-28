package drawing

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/schema"
)

const (
	tilesShown     = 25
	functionsShown = 7
)

var onlyData = regexp.MustCompile(`^((get|set|is|has)[A-Z]\w*|equals|hashCode|toString|__\w+__)$`)

var accessor = regexp.MustCompile(`^(?:get|set|is|has)([A-Z]\w*)$`)

func fieldsIn(functions []string) (r []string) {
	for _, f := range functions {
		name, _, _ := strings.Cut(f, "(")
		if m := accessor.FindStringSubmatch(name); m != nil {
			if field := "- " + strings.ToLower(m[1][:1]) + m[1][1:]; !slices.Contains(r, field) {
				r = append(r, field)
			}
		}
	}
	return r
}

func (b *system) fill(tables []schema.Table) {
	classes := map[string][]owner{}
	if b.facts.program != nil {
		for _, o := range b.facts.inventory() {
			classes[fileOf(o.site)] = append(classes[fileOf(o.site)], o)
		}
	}
	answers := map[string]string{}
	for _, x := range b.facts.routes {
		answers[fileOf(cmp.Or(x.ActionSite, x.Site))+" "+lastName(x.Action)] = x.Method
	}
	for i := range b.Nodes {
		n := &b.Nodes[i]
		switch {
		case b.groups[n.ID] != nil:
			for _, p := range shareOut(b.groups[n.ID]) {
				n.Inside = append(n.Inside, b.facts.pieceOf(areaOf(p)))
			}
		case b.files[n.ID] != nil:
			for _, f := range b.files[n.ID] {
				n.Inside = append(n.Inside, tilesOf(f, classes[f], tables, answers)...)
			}
		case strings.HasPrefix(n.ID, "table-"):
			if t := slices.IndexFunc(tables, func(t schema.Table) bool { return "table-"+t.Name == n.ID }); t >= 0 {
				n.Inside = []Node{tableTile(tables[t])}
			}
		}
		slices.SortStableFunc(n.Inside, func(x, y Node) int {
			return cmp.Or(y.Weight-x.Weight, len(y.Parts)-len(x.Parts), cmp.Compare(x.Name, y.Name))
		})
		if left := len(n.Inside) - tilesShown + 1; left > 1 {
			n.Inside = append(n.Inside[:tilesShown-1], tile("external", "", fmt.Sprintf("%d more", left), "", nil))
		}
	}
}

func tile(kind, shape, name, site string, parts []string) Node {
	return Node{Kind: kind, Shape: shape, Name: limit(name, 30), Parts: append([]string{}, parts...), Refs: []string{}, Evidence: []Fact{{Text: name, Site: site}}, Weight: 1}
}

func tableTile(t schema.Table) Node { return tile("data", "table", t.Name, t.Site, rowsOf(t)) }

func tilesOf(file string, classes []owner, tables []schema.Table, answers map[string]string) (r []Node) {
	for _, o := range classes {
		parts, weight := []string{}, 0
		for _, f := range o.functions {
			name, _, _ := strings.Cut(f, "(")
			method := "-"
			if m := answers[file+" "+name]; m != "" {
				method, _, _ = strings.Cut(m, "|")
				weight += 100
			} else if !onlyData.MatchString(name) && name != path.Base(o.name) {
				weight++
			}
			parts = append(parts, method+" "+name)
		}
		if fields := fieldsIn(o.functions); weight == 0 && fields != nil {
			parts = fields
		}
		slices.SortStableFunc(parts, func(x, y string) int { return byMethod(x) - byMethod(y) })
		if left := len(parts) - functionsShown + 1; left > 1 {
			parts = append(parts[:functionsShown-1], fmt.Sprintf("- %d more", left))
		}
		t := tile("backend", "class", path.Base(o.name), o.site, parts)
		t.Weight = weight
		r = append(r, t)
	}
	for _, t := range tables {
		if fileOf(t.Site) == file {
			r = append(r, tableTile(t))
		}
	}
	if name := path.Base(file); r == nil && !strings.HasPrefix(name, "__init__") {
		r = []Node{tile("backend", "class", name, file, nil)}
	}
	return r
}
