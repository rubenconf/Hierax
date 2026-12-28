package code

import (
	"slices"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

func path0(s string) string {
	s = s[strings.LastIndex(s, "/")+1:]
	return strings.TrimSuffix(s, ".php")
}

func (p *project) is(c *cls, name string) bool {
	return slices.ContainsFunc(p.lineage(c), func(x *cls) bool {
		return short(x.parent) == name || slices.ContainsFunc(x.inter, func(i string) bool { return short(i) == name })
	})
}

func (p *project) implements(n string) *cls {
	c := p.lookup(n)
	if c != nil && c.iface {
		if x := p.lookup(p.providers[strings.ToLower(c.name)]); x != nil {
			return x
		}
	}
	return c
}

func (p *project) property(k *cls, name string) *cls {
	for _, y := range p.lineage(k) {
		if t := y.props[name]; t != "" {
			return p.implements(t)
		}
	}
	return nil
}

func (p *project) gives(m *method, k *cls) *cls {
	switch strings.ToLower(short(m.returns)) {
	case "self", "static", "$this":
		return k
	}
	if c := p.implements(m.returns); c != nil || !p.isModel(k) {
		return c
	}
	return k
}

func (p *project) related(m *method) *cls {
	for i := m.a; i < m.b; i++ {
		if m.f.k(i) == 'i' && relation.MatchString(m.f.ts[i].t) && m.f.is(i-1, "->") && m.f.is(i+1, "(") {
			if ar := m.f.parts(i + 1); len(ar) > 0 {
				if s, ok := m.f.text(ar[0]); ok {
					if k := p.lookup(s); p.isModel(k) {
						return k
					}
				}
			}
		}
	}
	return nil
}

func (p *project) pivot(m *method, from, to *cls) string {
	for i := m.a; i < m.b; i++ {
		if m.f.k(i) != 'i' || !m.f.is(i-1, "->") || !m.f.is(i+1, "(") {
			continue
		}
		var said []string
		for _, a := range m.f.parts(i + 1) {
			s, _ := m.f.text(a)
			said = append(said, s)
		}
		said = append(said, "", "", "")
		switch m.f.ts[i].t {
		case "belongsToMany":
			if k := p.lookup(said[1]); p.isModel(k) {
				t, _ := p.tableOf(k)
				return t
			}
			if said[1] != "" {
				return said[1]
			}
			names := []string{snake(from.name), snake(to.name)}
			slices.Sort(names)
			return strings.Join(names, "_")
		case "morphToMany", "morphedByMany":
			if said[2] != "" {
				return said[2]
			}
			return plural(said[1])
		}
	}
	return ""
}

func snake(class string) string {
	return strings.ToLower(upper.ReplaceAllString(short(class), "${1}_$2"))
}

func (p *project) wire() {
	listens := func(event string, m *method) {
		k := strings.ToLower(event)
		if m != nil && !slices.Contains(p.listeners[k], m) {
			p.listeners[k] = append(p.listeners[k], m)
		}
	}
	for _, r := range sorted(p.sources) {
		f := p.sources[r]
		for i := range f.ts {
			if f.is(i, "$listen") && f.is(i+1, "=") && f.is(i+2, "[") {
				for _, x := range f.list(stretch{"", i + 2, f.par[i+2] + 1}) {
					for _, l := range f.texts(x.v) {
						listens(x.key, p.method(p.lookup(l), "handle"))
					}
				}
			}
			if f.k(i) != 'i' || !f.is(i+1, "(") || !f.is(i-1, "->") && !f.is(i-1, "::") {
				continue
			}
			ar := f.parts(i + 1)
			if len(ar) == 0 {
				continue
			}
			first, _ := f.text(ar[0])
			switch f.ts[i].t {
			case "bind", "singleton", "scoped", "bindIf", "singletonIf":
				if c := p.lookup(first); len(ar) > 1 && c != nil && c.iface {
					if s, ok := f.text(ar[1]); ok && p.lookup(s) != nil {
						p.providers[strings.ToLower(first)] = s
					}
				}
			case "observe":
				if m := p.lookup(f.resolve(f.ts[max(0, i-2)].t)); m != nil {
					p.observes(m, f.texts(ar[0]))
				}
			case "listen":
				if len(ar) > 1 {
					k, n, _ := strings.Cut(f.ref(routeContext{}, ar[1]), "@")
					if n == "__invoke" && p.method(p.lookup(k), n) == nil {
						n = "handle"
					}
					listens(first, p.method(p.lookup(k), n))
				}
			}
		}
	}
	for _, n := range sorted(p.classes) {
		c := p.classes[n]
		p.observes(c, c.observedBy)
		if !strings.Contains(c.f.route, "/Listeners/") {
			continue
		}
		for _, k := range sorted(c.methods) {
			if m := c.methods[k]; strings.HasPrefix(k, "handle") || k == "__invoke" {
				for _, event := range m.params {
					if p.lookup(event) != nil {
						listens(event, m)
					}
				}
			}
		}
	}
}

func (p *project) observes(model *cls, by []string) {
	k := strings.ToLower(model.name)
	for _, s := range by {
		if o := p.lookup(s); o != nil && !slices.Contains(p.observers[k], o) {
			p.observers[k] = append(p.observers[k], o)
		}
	}
}
