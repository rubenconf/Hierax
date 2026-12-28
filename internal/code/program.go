package code

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/schema"
)

func (p *project) program() {
	t := p.trace
	out := &calls.Program{Sites: t.sites, Comments: map[string]string{}}
	isOften := regexp.MustCompile(`^(cron|every\w*|hourly\w*|daily\w*|twiceDaily\w*|weekly\w*|monthly\w*|quarterly\w*|yearly\w*)$`)
	screens := map[string]*calls.Function{}
	for i := range p.r.Routes {
		x := &p.r.Routes[i]
		fn := x.fn
		fn.Says = says(x.Access)
		out.Triggers = append(out.Triggers, calls.Trigger{Kind: "request", Text: fn.Name, F: fn})
		for _, u := range x.UsedFrom {
			if !strings.HasPrefix(u.Text, p.home+"resources/") {
				continue
			}
			s := screens[u.Text]
			if s == nil {
				s = t.screen(u.Text)
				screens[u.Text] = s
			}
			s.CallsTo = append(s.CallsTo, calls.Call{To: fn, Site: u.Site, Asks: true})
		}
	}
	p.commands(out, isOften)
	for _, d := range out.Triggers {
		d.F.Starts = true
	}
	out.Functions = t.order
	p.r.Program = out
}

func (p *project) commands(out *calls.Program, isOften *regexp.Regexp) {
	named := map[string]*method{}
	for _, n := range sorted(p.classes) {
		c := p.classes[n]
		m := c.methods["handle"]
		if m == nil || !p.is(c, "Command") {
			continue
		}
		named[n] = m
		name, _, _ := strings.Cut(c.signature, " ")
		if name = strings.TrimSpace(name); name == "" {
			name = short(c.name)
		}
		named[name] = m
		out.Triggers = append(out.Triggers, calls.Trigger{Kind: "command", Text: name, F: p.trace.method(m, c)})
	}
	for _, r := range sorted(p.sources) {
		f := p.sources[r]
		for i := range f.ts {
			if !(f.is(i, "$schedule") && f.is(i+1, "->")) && !(f.is(i, "Schedule") && f.is(i+1, "::")) {
				continue
			}
			cs, _ := f.chain(i + 1)
			if len(cs) == 0 || len(cs[0].args) == 0 {
				continue
			}
			a := cs[0].args[0]
			s, _ := f.text(a)
			if f.is(a.a, "new") {
				s = f.resolve(f.ts[a.a+1].t)
			}
			name, _, _ := strings.Cut(s, " ")
			m := named[name]
			if c := p.lookup(s); c != nil {
				m = p.method(c, "handle")
			}
			often := slices.IndexFunc(cs, func(c call) bool { return isOften.MatchString(c.n) })
			if m != nil && often >= 0 {
				out.Triggers = append(out.Triggers, calls.Trigger{Kind: "repeats", Text: cs[often].n, F: p.trace.method(m, m.c)})
			}
		}
	}
}

func reached(fn *calls.Function) (tables []TableUse, view string) {
	seen := map[*calls.Function]bool{}
	var enters func(f *calls.Function)
	enters = func(f *calls.Function) {
		if seen[f] {
			return
		}
		seen[f] = true
		for _, l := range f.CallsTo {
			if l.To.Kind == "screen" && view == "" {
				view = strings.TrimSuffix(l.To.Site, ":1")
			}
			if u := l.To; u.Table != "" {
				i := slices.IndexFunc(tables, func(x TableUse) bool { return x.Table == u.Table })
				if i < 0 {
					tables = append(tables, TableUse{Table: u.Table, Model: u.Owner, Writes: u.Writes, Site: l.Site, ByConvention: u.Guess})
					i = len(tables) - 1
				} else if u.Writes && !tables[i].Writes {
					tables[i].Writes, tables[i].Site = true, l.Site
				}
				tables[i].Columns = schema.WithColumns(tables[i].Columns, l.Columns...)
			}
			if !l.Asks {
				enters(l.To)
			}
		}
	}
	enters(fn)
	slices.SortFunc(tables, func(a, b TableUse) int { return strings.Compare(a.Table, b.Table) })
	return tables, view
}
