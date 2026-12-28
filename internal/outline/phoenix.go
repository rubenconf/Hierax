package outline

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

type phoenix struct {
	*web
	s     *source
	pipes map[string][]*order
}

type corner struct {
	path, module string
	plugs        []*order
	notes        []Note
}

var (
	itUses    = regexp.MustCompile(`(?m)^\s*use\s+([A-Z][\w.]*)`)
	itImports = regexp.MustCompile(`(?m)^\s*import\s+([A-Z][\w.]*)(?:\{([^}]*)\})?`)
	isRouter  = regexp.MustCompile(`(?m)^\s*(use\s+[\w.]+,\s*:router|use\s+Phoenix\.Router)\b`)
	fromTable = regexp.MustCompile(`\b(?:in|join:\s*\w+\s+in)\s+([A-Z][\w.]*)|\bRepo\.\w+[!?]?\(\s*([A-Z][\w.]*)|([A-Z][\w.]*)(?:\.\w+[!?]?(?:\([^()]*\))?)?\s*\|>`)
	aRecord   = regexp.MustCompile(`%([A-Z][\w.]*)\{|\b([A-Z][\w.]*)\.\w*changeset\b`)
	inRepo    = regexp.MustCompile(`\bRepo\.(\w+)[!?]?(?:\s*\(\s*(\w+))?`)
	repoWrite = regexp.MustCompile(`^(insert|update|delete)`)
	aHook     = regexp.MustCompile(`\{\s*([A-Z][\w.]*)\s*,\s*:?(\w+)`)
	actions   = map[string]string{"destroy": "delete"}
)

func (w *web) phoenix(s *source) {
	if !isRouter.MatchString(s.code) {
		return
	}
	r := &phoenix{w, s, map[string][]*order{}}
	each(s.orders, func(o *order) {
		if o.word == "pipeline" {
			r.pipes[o.first()] = o.inner
		}
	})
	r.read(s.orders, corner{})
}

func (r *phoenix) read(list []*order, in corner) {
	for _, o := range list {
		to, v := in, o.first()
		switch o.word {
		case "pipeline":
			continue
		case "scope":
			at, module := v, ""
			if len(o.values) > 1 {
				module = o.values[1]
			} else if !strings.HasPrefix(v, "/") {
				at, module = "", v
			}
			to.path = join(in.path, cmp.Or(o.option("path"), at))
			to.module = strings.Trim(in.module+"."+cmp.Or(o.option("alias"), module), ".")
		case "pipe_through":
			for _, p := range o.values {
				in.plugs = append(slices.Clone(in.plugs), r.pipe(p, o)...)
			}
		case "live_session":
			for _, m := range aHook.FindAllStringSubmatch(r.s.raw(o.all.a, o.all.b), -1) {
				if t := r.project.named(r.s, dotted(m[1]), false); t != "" {
					to.notes = append(slices.Clone(to.notes), r.filter(r.s, t, m[2], "on_mount", m[2], o))
				}
			}
		case "resources":
			r.resource(o, in)
			continue
		case "get", "post", "put", "patch", "delete", "options", "head":
			r.route(o, strings.ToUpper(o.word), join(in.path, v), o.values[1:], in)
		case "match":
			if len(o.values) > 1 {
				r.route(o, strings.Replace(strings.ToUpper(v), "*", "ANY", 1), join(in.path, o.values[1]), o.values[2:], in)
			}
		case "live":
			r.live(o, in)
		case "forward":
			r.route(o, "ANY", join(in.path, v), nil, in)
		case "live_dashboard":
			r.route(o, "GET", join(in.path, v), nil, in)
		}
		r.read(o.inner, to)
	}
}

func (r *phoenix) pipe(name string, o *order) []*order {
	if list, is := r.pipes[name]; is {
		return list
	}
	return []*order{{word: "plug", values: []string{name}, options: map[string][]string{}, at: o.at}}
}

func (r *phoenix) module(name string, in corner) string {
	full := strings.Trim(in.module+"."+name, ".")
	if len(r.types[full]) > 0 {
		return full
	}
	return r.project.named(r.s, name, false)
}

func (r *phoenix) resource(o *order, in corner) {
	if len(o.values) < 2 {
		return
	}
	module := r.module(o.values[1], in)
	name := cmp.Or(o.option("name"), snake(strings.TrimSuffix(short(o.values[1]), "Controller")))
	key := cmp.Or(o.option("param"), "id")
	all := join(in.path, o.first())
	one, to := all+"/:"+key, in
	to.path = all + "/:" + name + "_" + key
	if o.option("singleton") == "true" {
		one, to.path = all, all
	}
	for _, g := range generated {
		action := cmp.Or(actions[g.action], g.action)
		if !o.includes(action) || o.option("singleton") == "true" && action == "index" {
			continue
		}
		if module != "" && len(r.inside[module][action]) == 0 {
			continue
		}
		rest, isOne := strings.CutPrefix(g.path, ":")
		at := all
		if isOne {
			at = one
		}
		r.route(o, g.method, at+rest, []string{o.values[1], action}, in)
	}
	r.read(o.inner, to)
}

func (r *phoenix) route(o *order, method, at string, to []string, in corner) {
	h, notes := (*fn)(nil), slices.Clone(in.notes)
	for _, p := range in.plugs {
		notes = append(notes, r.plug(r.s, p)...)
	}
	if len(to) > 1 {
		module := r.module(to[0], in)
		if all := r.inside[module][to[1]]; len(all) > 0 {
			h = all[0]
		}
		for _, t := range r.types[module] {
			each(t.src.orders, func(p *order) {
				if t.src.typeAt(p.at) == t && p.covers(t.src, to[1]) {
					notes = append(notes, r.plug(t.src, p)...)
				}
			})
		}
	}
	r.add(r.s, o.at, method, at, h, span{}, notes)
}

func (r *phoenix) live(o *order, in corner) {
	if len(o.values) > 1 {
		r.route(o, "GET", join(in.path, o.first()), []string{o.values[1], "mount"}, in)
	}
}

func (r *phoenix) plug(s *source, o *order) []Note {
	name := o.first()
	if o.word != "plug" || name == "" {
		return nil
	}
	class, does := "", name
	if name[0] >= 'A' && name[0] <= 'Z' {
		class, does = r.project.named(s, name, false), "call"
	} else if t := s.typeAt(o.at); t != nil {
		class = t.name
	}
	if class != "" && len(r.project.inside[class][does]) == 0 {
		class = r.lender(s, does)
	}
	label := name
	for _, v := range o.values[1:] {
		if v[0] >= 'A' && v[0] <= 'Z' {
			label += " " + v
		}
	}
	return []Note{r.filter(s, class, name, does, label, o)}
}

func (p *project) tableOf(s *source, who string) string {
	who = s.whole(who)
	if t := p.tables[who]; t != "" {
		return t
	}
	for _, t := range p.ends[short(who)] {
		if strings.HasSuffix(t.name, "."+who) && p.tables[t.name] != "" {
			return p.tables[t.name]
		}
	}
	return ""
}

func (p *project) schemas() {
	for _, s := range p.files {
		if cmp.Or(alike[s.ext], s.ext) != ".ex" {
			continue
		}
		each(s.orders, func(o *order) {
			if t := s.typeAt(o.at); o.word == "schema" && t != nil {
				p.tables[t.name] = o.first()
			}
		})
	}
}

func (p *project) stored(s *source, f *fn, x span, put func(at int, table string, writes, guess bool)) {
	body := s.cut(x.a, x.b)
	names := func(e *regexp.Regexp, do func(at int, table string)) {
		for _, m := range e.FindAllStringSubmatchIndex(body, -1) {
			for g := 2; g < len(m); g += 2 {
				if m[g] < 0 {
					continue
				}
				if t := p.tableOf(s, dotted(body[m[g]:m[g+1]])); t != "" {
					do(m[g], t)
				}
			}
		}
	}
	used, last := []string{}, ""
	names(aRecord, func(_ int, t string) { used = append(used, t) })
	reads := map[int]string{}
	names(fromTable, func(at int, t string) { used, reads[at] = append(used, t), t })
	writes := false
	for _, m := range inRepo.FindAllStringSubmatchIndex(body, -1) {
		if !repoWrite.MatchString(body[m[2]:m[3]]) {
			continue
		}
		writes, last = true, ""
		if m[4] >= 0 {
			last = p.tableOf(s, camel(body[m[4]:m[5]]))
		}
		all := slices.Compact(slices.Sorted(slices.Values(used)))
		switch {
		case last != "":
			put(m[0], last, true, !slices.Contains(all, last))
		case len(all) > 0:
			for _, t := range all {
				put(m[0], t, true, len(all) > 1)
			}
		case f.of != nil && p.tables[f.of.name] != "":
			put(m[0], p.tables[f.of.name], true, true)
		}
	}
	for at, t := range reads {
		if !writes || !strings.Contains(body[at:min(len(body), at+400)], "|>") {
			put(at, t, false, false)
		}
	}
}

func several(start, list string) (r []string) {
	for _, n := range strings.FieldsFunc(list, func(c rune) bool { return c == ',' || c <= ' ' }) {
		r = append(r, start+n)
	}
	if list == "" {
		return []string{start}
	}
	return r
}

func (r *phoenix) lender(s *source, does string) string {
	for _, name := range r.lenders(s) {
		if len(r.project.inside[name][does]) > 0 {
			return name
		}
	}
	return ""
}

func (r *phoenix) lenders(s *source) (names []string) {
	if r.lent == nil {
		r.lent = map[*source][]string{}
	}
	if known, is := r.lent[s]; is {
		return known
	}
	code := s.code
	for _, m := range itUses.FindAllStringSubmatch(s.code, -1) {
		for _, t := range r.types[m[1]] {
			code += "\n" + t.src.cut(t.body.a, t.body.b)
		}
	}
	for _, m := range itImports.FindAllStringSubmatch(code, -1) {
		names = append(names, several(m[1], m[2])...)
	}
	r.lent[s] = names
	return names
}
