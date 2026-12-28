package outline

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

type spot struct {
	path, all, one     string
	base               string
	shallow            bool
	module, controller string
	notes              []Note
}

type rails struct {
	*web
	s     *source
	saved map[string]*order
}

var (
	isRoutes  = regexp.MustCompile(`\broutes(\.\w+)?\.draw\b`)
	redirects = regexp.MustCompile(`^redirect\b`)
	optional  = regexp.MustCompile(`\([^()]*\)`)
	aVerb     = regexp.MustCompile(`^(get|post|put|patch|delete|match|root)$`)
	isFilter  = regexp.MustCompile(`^(?:(skip)_|(?:prepend|append)_)?before_(?:action|filter)$`)
	generated = []struct{ action, method, path string }{
		{"index", "GET", ""}, {"new", "GET", "/new"}, {"create", "POST", ""}, {"show", "GET", ":"}, {"edit", "GET", ":/edit"}, {"update", "PATCH", ":"}, {"destroy", "DELETE", ":"},
	}
)

func (w *web) rails(s *source) {
	if isRoutes.MatchString(s.bare) || strings.Contains(s.path, "config/routes/") {
		r := &rails{w, s, map[string]*order{}}
		r.read(s.orders, spot{})
	}
}

func (r *rails) read(list []*order, in spot) {
	for _, o := range list {
		to, v := in, o.first()
		switch o.word {
		case "namespace":
			to.path, to.base = join(in.path, cmp.Or(o.option("path"), v)), join(in.base, cmp.Or(o.option("path"), v))
			to.module = in.module + cmp.Or(o.option("module"), v) + "/"
		case "scope":
			at := cmp.Or(o.option("path"), strings.Join(o.values, "/"))
			to.path, to.base = join(in.path, at), join(in.base, at)
			if m := o.option("module"); m != "" {
				to.module += m + "/"
			}
			to.controller = cmp.Or(o.option("controller"), in.controller)
		case "shallow":
			to.shallow = true
		case "controller":
			to.controller = v
		case "collection":
			to.path = in.all
		case "member":
			to.path = in.one
		case "authenticate", "authenticated":
			to.notes = append(slices.Clone(in.notes), Note{"signed in: " + cmp.Or(v, "any"), r.s.site(o.at), false})
		case "concern":
			r.saved[v] = o
			continue
		case "concerns":
			r.share(o.values, in)
		case "resources", "resource":
			for _, name := range o.values {
				r.resource(o, name, in)
			}
			continue
		case "mount":
			r.add(r.s, o.at, "ANY", join(in.path, cmp.Or(o.option("at", "to"), v)), nil, span{}, in.notes)
		}
		if aVerb.MatchString(o.word) {
			r.verb(o, in)
			continue
		}
		r.read(o.inner, to)
	}
}

func (r *rails) share(names []string, in spot) {
	for _, n := range names {
		if o := r.saved[n]; o != nil {
			r.read(o.inner, in)
		}
	}
}

func (r *rails) resource(o *order, name string, in spot) {
	single := o.word == "resource"
	to := in
	to.controller = cmp.Or(o.option("controller"), name)
	if single {
		to.controller = cmp.Or(o.option("controller"), plural(name))
	}
	if m := o.option("module"); m != "" {
		to.module += m + "/"
	}
	key := cmp.Or(o.option("param"), "id")
	to.all = join(in.path, cmp.Or(o.option("path"), name))
	own := to.all
	if in.shallow {
		own = join(in.base, cmp.Or(o.option("path"), name))
	}
	to.shallow = in.shallow || o.option("shallow") == "true"
	to.one, to.path = own+"/:"+key, own+"/:"+singular(name)+"_"+key
	if single {
		to.one, to.path = to.all, to.all
	}
	for _, g := range generated {
		if !o.includes(g.action) || single && g.action == "index" {
			continue
		}
		t, h := r.handler(to.module+to.controller, g.action)
		if t != nil && h == nil {
			continue
		}
		rest, one := strings.CutPrefix(g.path, ":")
		at := to.all
		if one {
			at = to.one
		}
		r.add(r.s, o.at, g.method, at+rest, h, span{}, append(slices.Clone(in.notes), r.filters(t, g.action)...))
	}
	r.share(o.options["concerns"], to)
	r.read(o.inner, to)
}

func (r *rails) verb(o *order, in spot) {
	methods := []string{o.word}
	if o.word == "match" {
		methods = o.options["via"]
	}
	switch o.option("on") {
	case "collection":
		in.path = in.all
	case "member":
		in.path = in.one
	}
	target := o.option("to", "action")
	if o.word == "root" {
		methods, target, o.values = []string{"get"}, cmp.Or(target, o.first()), []string{""}
	}
	for _, v := range o.values {
		for optional.MatchString(v) {
			v = optional.ReplaceAllString(v, "")
		}
		t, h := (*typ)(nil), (*fn)(nil)
		notes := slices.Clone(in.notes)
		if !redirects.MatchString(target) {
			controller, action, is := strings.Cut(target, "#")
			if !is {
				parts := strings.Split(strings.Trim(v, "/"), "/")
				action = cmp.Or(target, parts[len(parts)-1])
				controller = cmp.Or(o.option("controller"), in.controller, strings.Join(parts[:len(parts)-1], "/"))
			}
			action = strings.ReplaceAll(action, "-", "_")
			t, h = r.handler(in.module+controller, action)
			notes = append(notes, r.filters(t, action)...)
		}
		for _, m := range methods {
			r.add(r.s, o.at, strings.Replace(strings.ToUpper(m), "ALL", "ANY", 1), join(in.path, v), h, span{}, notes)
		}
	}
}

func (r *rails) handler(controller, action string) (*typ, *fn) {
	t := r.typeLike(strings.ReplaceAll(strings.Trim(controller, "/"), "/", ".") + "Controller")
	if t == nil {
		return nil, nil
	}
	if found := r.method(t.src, t.name, action, map[string]bool{}); len(found) > 0 {
		return t, found[0].fn
	}
	return t, nil
}

func (r *rails) filters(t *typ, action string) (notes []Note) {
	if t == nil {
		return nil
	}
	up := r.lineage(t)
	slices.Reverse(up)
	for _, k := range up {
		each(k.src.orders, func(o *order) {
			m := isFilter.FindStringSubmatch(o.word)
			if m == nil || k.src.typeAt(o.at) != k || !o.covers(k.src, action) {
				return
			}
			for _, name := range o.values {
				n := r.filter(k.src, t.name, name, name, name, o)
				n.Inferred = n.Inferred || o.option("if", "unless") != ""
				notes = slices.DeleteFunc(notes, func(x Note) bool { return x.Text == n.Text })
				if m[1] == "" {
					notes = append(notes, n)
				}
			}
			if body := k.src.cut(o.all.a, o.all.b); len(o.values) == 0 && stopsIt.MatchString(body) && asksWho.MatchString(body) {
				notes = append(notes, Note{"signed in: checked inside", k.src.site(o.at), true})
			}
		})
	}
	return notes
}

func singular(s string) string {
	switch {
	case s == "people":
		return "person"
	case strings.HasSuffix(s, "ies"):
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "sses"), strings.HasSuffix(s, "xes"), strings.HasSuffix(s, "ches"), strings.HasSuffix(s, "shes"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "ss"):
		return s
	}
	return strings.TrimSuffix(s, "s")
}

var (
	itsTableName = regexp.MustCompile(`self\.table_name\s*=\s*["':](\w+)`)
	notRows      = regexp.MustCompile(`^(new|name|class|connection|transaction|table_name|model_name|human_\w+|arel_table|column_names|build|respond_to|is_a|try|const_get|extend|include|instance_\w+|none)$`)
	rowWrites    = regexp.MustCompile(`^(save|create|update|destroy|delete|touch|increment|decrement|toggle|insert|upsert|find_or_create|create_or_find)(_\w+)?$`)
	ownReads     = regexp.MustCompile(`^(where|find_by|find_each|joins|all|order|reload)$`)
	foundRow     = regexp.MustCompile(`((?:[A-Z]\w*::)*[A-Z]\w*)\.(?:find|find_by|find_by_\w+|create|first|last)!?$`)
	aFinder      = regexp.MustCompile(`^((?:[A-Z]\w*\.)*[A-Z]\w*)\.(find\w*|first\w*|last|new|create\w*|build|take|where|includes|joins|preload|order|unscoped|lock)$`)
)

func (p *project) records() {
	for _, s := range p.files {
		for _, t := range s.types {
			if s.ext != ".rb" {
				continue
			}
			up := p.lineage(t)
			top := slices.IndexFunc(up, func(k *typ) bool {
				return slices.ContainsFunc(k.parents, func(n string) bool { return n == "ApplicationRecord" || n == "ActiveRecord.Base" })
			})
			if top < 0 || strings.Contains(s.raw(t.body.a, t.body.b), "abstract_class = true") {
				continue
			}
			base := up[top]
			p.tables[t.name] = plural(snake(short(base.name)))
			if m := itsTableName.FindStringSubmatch(base.src.raw(base.body.a, base.body.b)); m != nil {
				p.tables[t.name] = m[1]
			}
		}
	}
}

func (p *project) rows(s *source, f *fn, x span, put func(at int, table string, writes, guess bool)) {
	for _, c := range s.callsIn(x) {
		name, who := strings.TrimRight(s.cut(c.at, c.end), "!?"), s.who[c.at]
		if s.innermost(c.at) != f || len(p.called(s, f, c, s.cut(c.at, c.end))) > 0 {
			continue
		}
		writes := rowWrites.MatchString(name)
		if who == ")" && writes {
			who = s.root(c.at)
		}
		kind := strings.Trim(p.typeOf(s, f, who), "-")
		switch table := p.tables[p.named(s, cmp.Or(kind, who, "-"), true)]; {
		case itself.MatchString(who):
			if f.of != nil && p.tables[f.of.name] != "" && f.vars[name] == "" && (writes || ownReads.MatchString(name)) {
				put(c.at, p.tables[f.of.name], writes, false)
			}
		case table != "":
			if constant := who[0] >= 'A' && who[0] <= 'Z'; writes || constant && !notRows.MatchString(name) {
				put(c.at, table, writes, false)
			}
		case kind == "" && strings.Contains(who, "."):
			if t := short(who); (writes || ownReads.MatchString(name)) && p.hasTable(t) {
				put(c.at, t, writes, true)
			}
		case kind == "" && writes:
			if t := p.tables[p.named(s, camel(who), false)]; t != "" {
				put(c.at, t, true, true)
			}
		}
	}
}

func (s *source) root(at int) string {
	for i := s.back(at - 1); i > 0; {
		switch {
		case s.bare[i] == '.' || s.bare[i] == '&':
			i = s.back(i - 1)
		case s.bare[i] == ')' || s.bare[i] == ']' || s.bare[i] == '}':
			open, is := s.pair[i]
			if !is {
				return ")"
			}
			i = s.back(open - 1)
		default:
			end := i + 1
			for i >= 0 && (word(s.bare[i]) || strings.IndexByte("@:!?", s.bare[i]) >= 0) {
				i--
			}
			if i = s.back(i); i < 0 || s.bare[i] != '.' || end == i+1 {
				return dotted(strings.TrimSpace(s.cut(i+1, end)))
			}
		}
	}
	return ")"
}

func (p *project) hasTable(name string) bool {
	for _, t := range p.tables {
		if t == name {
			return true
		}
	}
	return false
}
