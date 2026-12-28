package outline

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

type Route struct {
	Method, Path, Site string
	Action, ActionSite string
	Access, Others     []Note
	Fn                 *calls.Function
}

type Reading struct {
	Routes  []Route
	Program *calls.Program
	Seen    map[string]bool
	Open    []Note
	Skipped int
	p       *project
}

func Read(files []File) *Reading {
	p := newProject(files)
	if len(p.files) == 0 {
		return nil
	}
	p.records()
	p.schemas()
	p.follow()
	w := &web{project: p, rule: p.rules(), above: map[*fn]*prefix{}, seen: map[string]bool{}, guards: map[*fn][]guard{}, asked: p.signedIn()}
	for _, r := range w.rule {
		w.seen[r.site] = true
	}
	for _, s := range p.files {
		w.groups(s)
	}
	for _, s := range p.files {
		w.annotated(s)
		if s.orders == nil {
			w.called(s)
		}
		w.declared(s)
		if s.ext == ".kt" {
			w.blocks(s)
		}
	}
	slices.SortStableFunc(w.routes, func(a, b Route) int { return strings.Compare(a.Path, b.Path) })
	for _, r := range w.routes {
		r.Fn.Starts = true
		p.out.Triggers = append(p.out.Triggers, calls.Trigger{Kind: "request", Text: r.Fn.Name, F: r.Fn})
	}
	w.tighten()
	p.starts()
	if len(w.routes) > 0 {
		p.tokens()
	}
	return &Reading{Routes: w.routes, Program: p.out, Seen: w.seen, Open: w.open(), Skipped: len(p.skipped), p: p}
}

var (
	repeats  = regexp.MustCompile(`^(Scheduled|Schedules)$`)
	hears    = regexp.MustCompile(`^(KafkaListener|RabbitListener|JmsListener|SqsListener|EventListener|TransactionalEventListener|StreamListener)$`)
	graph    = regexp.MustCompile(`^(DgsQuery|DgsMutation|DgsData|QueryMapping|MutationMapping|SchemaMapping)$`)
	mutation = regexp.MustCompile(`(?i)mutation`)
)

func (p *project) starts() {
	add := func(kind, text string, f *fn) {
		f.out.Starts = true
		p.out.Triggers = append(p.out.Triggers, calls.Trigger{Kind: kind, Text: text, F: f.out})
	}
	for _, s := range p.files {
		for _, f := range s.fns {
			if (f.name == "main" || f.name == "Main" && s.ext == ".cs") && f.body.b > f.body.a && (f.of == nil || s.ext == ".java" || s.ext == ".cs" || s.ext == ".kt" || s.ext == ".swift") {
				add("startup", "", f)
			}
			for _, n := range s.notes(f.head) {
				switch {
				case repeats.MatchString(n.name):
					add("repeats", f.name, f)
				case hears.MatchString(n.name):
					add("system", f.name, f)
				case graph.MatchString(n.name):
					kind := "query"
					if mutation.MatchString(n.String(s)) {
						kind = "mutation"
					}
					add("request", "GraphQL "+kind+" "+f.name, f)
				}
			}
		}
	}
}

type web struct {
	*project
	routes []Route
	rule   []rule
	group  []group
	later  []later
	above  map[*fn]*prefix
	seen   map[string]bool
	guards map[*fn][]guard
	asked  map[string]bool
}

type guard struct {
	at        int
	args, who string
}

type group struct {
	src    *source
	at     int
	covers span
	path   string
	name   string
	from   string
	fn     *fn
	notes  []Note
}

type later struct {
	src    *source
	covers span
	called int
}

type prefix struct {
	path  string
	notes []Note
}

var (
	isVerb     = regexp.MustCompile(`(?i)^(?:Map)?(get|post|put|patch|delete|head|options)$`)
	noteVerb   = regexp.MustCompile(`(?i)^(?:Http)?(get|post|put|patch|delete|head)(?:Mapping)?$`)
	isGroup    = regexp.MustCompile(`^(?i:group|mapgroup|scope|nest|route|mount|resource|authenticate|with|subrouter|pathprefix)$`)
	keptIn     = regexp.MustCompile(`\b(\w+)\s*(?::=|=)\s*(?:await\s+)?$`)
	withVerb   = regexp.MustCompile(`^(?:(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+)?(?:[\w.]+)?(/.*)$`)
	asksOther  = regexp.MustCompile(`(?i)client|template|fetch|retrofit|webtarget|cache|^dio$|^http$|^req|headers|params|config|prefs|request`)
	itsMethods = regexp.MustCompile(`^\s*\.\s*(?:Methods|methods)\s*\(`)
	keptFunc   = regexp.MustCompile(`\b(\w+)\s*:?=\s*func\s*\(\s*\)\s*\{`)
	inChain    = regexp.MustCompile(`^\s*\.\s*(\w+)\s*\(`)
	protects   = regexp.MustCompile(`^(?i:use|with|layer|route_layer|wrap|install|before|filter|requireauthorization|middleware|(before|after)routing)$`)
	extracted  = regexp.MustCompile(`:\s*(?:\w+::)*((?:Auth|Current|Session|Claims|Identity|Logged|Admin|Require|Bearer|Jwt|JWT)\w*)`)
	asksFor    = regexp.MustCompile(`\bauthenticate\s*\{`)
	aBlock     = regexp.MustCompile(`\b(get|post|put|patch|delete)\s*\{`)
	stops      = regexp.MustCompile(`^\)\s*(?:\.\s*await\s*)?\?`)
	isCalled   = regexp.MustCompile(`^[\w.:]+\s*(?:<[^()]*>\s*)?\(`)
	aWhole     = regexp.MustCompile(`^[\w.:]+$`)
	refusal    = regexp.MustCompile(`(?i)unauthori|forbidden|login|not_?logged|invalid_?token|jwt`)
	received   = regexp.MustCompile(`:\s*(?:\w+::)*([A-Z]\w*)`)
	passed     = regexp.MustCompile(`\.\s*configure\s*\(\s*(?:\w+::)*(\w+)\s*\)`)
	aName      = regexp.MustCompile(`[A-Za-z_]\w*`)
)

func join(a, b string) string {
	if a, b = strings.Trim(a, "/"), strings.Trim(b, "/"); a == "" || b == "" {
		return "/" + a + b
	}
	return "/" + a + "/" + b
}

func (s *source) extent(open int, chain bool) int {
	end := s.closes(open)
	if n := s.skip(end + 1); s.at(n, "{") && s.ext != ".go" && s.ext != ".rs" {
		end = s.closes(n)
	}
	for chain {
		m := inChain.FindStringIndex(s.cut(min(end+1, len(s.bare)), len(s.bare)))
		if m == nil {
			break
		}
		end = s.closes(end + m[1])
	}
	return end
}

func (s *source) firstText(open int) (string, span, bool) {
	args := s.parts(open)
	if len(args) == 0 {
		return "", span{}, false
	}
	t := s.textsIn(args[0])
	if len(t) == 0 || s.back(t[0].a-1) < 0 || strings.TrimSpace(strings.Trim(s.cut(args[0].a, t[0].a), "\"@$")) != "" {
		return "", args[0], false
	}
	return s.str(t[0]), args[0], true
}

func (w *web) groups(s *source) {
	for _, m := range passed.FindAllStringSubmatchIndex(s.bare, -1) {
		if f := s.innermost(m[2]); f != nil && s.ext == ".rs" {
			for _, t := range w.resolve(s, f, m[2], s.cut(m[2], m[3])) {
				w.used[t.fn] = append(w.used[t.fn], place{s, m[2], f})
			}
		}
	}
	for _, m := range asksFor.FindAllStringIndex(s.bare, -1) {
		if s.ext == ".kt" {
			w.group = append(w.group, group{src: s, at: m[0], fn: s.innermost(m[0]), covers: span{m[1] - 1, s.closes(m[1] - 1)}, notes: []Note{{"authenticate", s.site(m[0]), false}}})
		}
	}
	for _, m := range keptFunc.FindAllStringSubmatchIndex(s.bare, -1) {
		if s.ext != ".go" {
			break
		}
		body := span{m[1] - 1, s.closes(m[1] - 1)}
		for _, c := range regexp.MustCompile(`\b`+s.cut(m[2], m[3])+`\b`).FindAllStringIndex(s.bare, -1) {
			if c[0] != m[2] && !body.has(c[0]) && s.innermost(c[0]) == s.innermost(m[2]) {
				w.later = append(w.later, later{s, body, c[0]})
				break
			}
		}
	}
	for _, c := range s.calls {
		name, at, open := s.cut(c.at, c.end), c.at, c.open
		if !isGroup.MatchString(name) || s.ext == ".rs" && (name == "route" || name == "resource") {
			continue
		}
		f := s.innermost(at)
		if f == nil && s.ext != ".cs" {
			continue
		}
		g := group{src: s, at: at, fn: f, from: s.receiver(at)}
		text, _, ok := s.firstText(open)
		if strings.EqualFold(name, "authenticate") {
			g.notes = append(g.notes, Note{squash(s.raw(at, s.closes(open)+1)), s.site(at), false})
		} else if strings.EqualFold(name, "with") {
			g.notes = w.middleware(s, f, s.parts(open))
		} else if !ok || text != "" && !strings.HasPrefix(text, "/") && s.ext != ".kt" && s.ext != ".cs" {
			if s.ext != ".go" || !strings.EqualFold(name, "group") {
				continue
			}
		} else {
			g.path = text
			w.seen[s.site(at)] = true
		}
		chain := s.ext == ".rs" && name != "nest" || strings.EqualFold(name, "with") || s.ext == ".go" && strings.EqualFold(name, "group")
		g.covers = span{open, s.extent(open, chain)}
		if i := s.back(at - 1); i > 0 {
			start := i
			for start > 0 && (word(s.bare[start]) || s.bare[start] == '.') {
				start--
			}
			if k := keptIn.FindStringSubmatch(s.cut(max(0, start-80), start+1)); k != nil {
				g.name = k[1]
			}
		}
		if s.ext == ".go" && strings.EqualFold(name, "group") {
			g.notes = append(g.notes, w.middleware(s, f, s.parts(open)[min(1, len(s.parts(open))):])...)
			g.notes = append(g.notes, w.usedAfter(s, f, s.closes(open))...)
		}
		if s.ext == ".cs" {
			g.notes = append(g.notes, s.chained(s.closes(open))...)
		}
		w.group = append(w.group, g)
	}
}

func (w *web) usedAfter(s *source, f *fn, end int) (r []Note) {
	for {
		m := inChain.FindStringSubmatchIndex(s.cut(min(end+1, len(s.bare)), len(s.bare)))
		if m == nil {
			return r
		}
		open := end + m[1]
		if s.cut(end+1+m[2], end+1+m[3]) == "Use" {
			r = append(r, w.middleware(s, f, s.parts(open))...)
		}
		end = s.closes(open)
	}
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func (s *source) chained(end int) (r []Note) {
	for {
		m := inChain.FindStringSubmatchIndex(s.cut(min(end+1, len(s.bare)), len(s.bare)))
		if m == nil {
			return r
		}
		at, open := end+1+m[2], end+m[1]
		if n := s.cut(at, end+1+m[3]); n == "RequireAuthorization" || n == "AllowAnonymous" {
			r = append(r, Note{squash(s.raw(at, s.closes(open)+1)), s.site(at), false})
		}
		end = s.closes(open)
	}
}

func (s *source) short(x span) string {
	t := squash(s.raw(x.a, x.b))
	if name, _, call := strings.Cut(t, "("); len(t) > 90 || strings.Contains(t, "\"") || strings.Contains(t, "func(") {
		if !call || name == "func" || !aWhole.MatchString(name) {
			return ""
		}
		return name + "(…)"
	}
	return t
}

func (w *web) middleware(s *source, f *fn, args []span) (r []Note) {
	for _, a := range args {
		if t := s.short(a); t != "" {
			r = append(r, Note{t, s.site(s.skip(a.a)), false})
		}
	}
	return r
}

func (w *web) prefixAt(s *source, f *fn, at int, on string, depth int) prefix {
	r, own := prefix{}, []group{}
	for _, g := range w.group {
		if g.src == s && g.covers.has(at) && g.at != at {
			own = append(own, g)
		}
	}
	slices.SortFunc(own, func(a, b group) int { return a.covers.a - b.covers.a })
	for _, g := range own {
		if g.from != "" && g.from != on && g.from != ")" && len(r.path) == 0 {
			r = w.kept(s, g.fn, g.from, g.at, depth)
		}
		r.path = join(r.path, g.path)
		r.notes = append(r.notes, g.notes...)
	}
	if len(own) == 0 && on == ")" {
		r = w.chain(s, f, at, depth)
	} else if len(own) == 0 && on != "" {
		r = w.kept(s, f, on, at, depth)
	}
	if i := slices.IndexFunc(w.later, func(l later) bool { return l.src == s && l.covers.has(at) }); i >= 0 && depth < 6 {
		up := w.prefixAt(s, f, w.later[i].called, on, depth+1)
		return prefix{join(up.path, r.path), append(slices.Clone(up.notes), r.notes...)}
	}
	if f != nil && depth < 6 {
		up := w.fnPrefix(f, depth+1)
		r.path, r.notes = join(up.path, r.path), append(slices.Clone(up.notes), r.notes...)
	}
	return r
}

func (w *web) kept(s *source, f *fn, name string, at, depth int) prefix {
	i := -1
	for n, g := range w.group {
		if g.src == s && g.fn == f && g.name == name && g.at < at && same(s, g.at, at) && (i < 0 || g.at > w.group[i].at) {
			i = n
		}
	}
	if i < 0 {
		i = slices.IndexFunc(w.group, func(g group) bool { return g.src == s && g.fn == f && g.name == name && g.from != name })
	}
	if i < 0 || depth > 5 {
		return prefix{}
	}
	r := w.under(s, f, w.group[i], depth)
	if s.ext == ".cs" {
		for end := s.closes(w.group[i].covers.a); ; {
			m := inChain.FindStringIndex(s.cut(end+1, len(s.bare)))
			if m == nil {
				break
			}
			if g := w.groupAt(s, end+m[1]); g != nil {
				r = prefix{join(r.path, g.path), append(r.notes, g.notes...)}
			}
			end = s.closes(end + m[1])
		}
	}
	return r
}

func (w *web) under(s *source, f *fn, g group, depth int) prefix {
	r := prefix{}
	if g.from == ")" {
		r = w.chain(s, f, g.at, depth+1)
	} else {
		r = w.kept(s, f, g.from, g.at, depth+1)
	}
	return prefix{join(r.path, g.path), append(slices.Clone(r.notes), g.notes...)}
}

func (w *web) chain(s *source, f *fn, at, depth int) prefix {
	for i := s.back(s.back(at-1) - 1); i > 0 && s.bare[i] == ')'; {
		open := s.pair[i]
		if g := w.groupAt(s, open); g != nil {
			return w.under(s, f, *g, depth)
		}
		n := slices.IndexFunc(s.calls, func(c call) bool { return c.open == open })
		if n < 0 || s.receiver(s.calls[n].at) != ")" {
			break
		}
		i = s.back(s.back(s.calls[n].at-1) - 1)
	}
	return prefix{}
}

func (w *web) groupAt(s *source, open int) *group {
	if i := slices.IndexFunc(w.group, func(g group) bool { return g.src == s && g.covers.a == open }); i >= 0 {
		return &w.group[i]
	}
	return nil
}

func (w *web) fnPrefix(f *fn, depth int) prefix {
	if r := w.above[f]; r != nil {
		return *r
	}
	w.above[f] = &prefix{}
	best := prefix{}
	for _, u := range w.used[f] {
		on := ""
		if m := isCalled.FindStringIndex(u.src.cut(u.at, len(u.src.bare))); m != nil {
			open := u.at + m[1] - 1
			if i := slices.IndexFunc(w.group, func(g group) bool { return g.src == u.src && g.name == "" && g.at > open && g.at < u.src.closes(open) }); i >= 0 {
				g := w.group[i]
				r := w.prefixAt(u.src, u.fn, g.at, g.from, depth)
				best = prefix{join(r.path, g.path), append(append(slices.Clone(r.notes), g.notes...), w.protected(u.src, u.fn, g.at, g.from)...)}
				break
			}
			for _, a := range u.src.parts(open) {
				if n := strings.TrimSpace(u.src.cut(a.a, a.b)); on == "" || w.kept(u.src, u.fn, n, u.at, depth).path != "" {
					on = n
				}
			}
		}
		r := w.prefixAt(u.src, u.fn, u.at, on, depth)
		if r.notes = append(r.notes, w.protected(u.src, u.fn, u.at, on)...); len(r.path) > 1 || len(r.notes) > 0 {
			best = r
			break
		}
	}
	w.above[f] = &best
	return best
}

func (w *web) add(s *source, at int, method, address string, h *fn, x span, notes []Note) {
	name := method + " " + address
	if slices.ContainsFunc(w.routes, func(r Route) bool { return r.Fn.Name == name }) {
		return
	}
	r := Route{Method: method, Path: address, Site: s.site(at)}
	r.Fn = &calls.Function{Method: true, Kind: "start", Owner: w.fileName(s), Name: name, Site: r.Site}
	if h != nil {
		if h.src == s {
			r.Fn.Owner, r.Fn.Kind = h.out.Owner, ""
		}
		r.Action, r.ActionSite = h.name, h.out.Site
		if h.of != nil {
			r.Action = h.of.name + "." + h.name
		}
		link(r.Fn, h.out, r.Site, false, false)
		notes = append(notes, w.inHandler(h)...)
	} else if x.b > x.a {
		for _, n := range s.notes(x) {
			if enforces.MatchString(n.name) || lets.MatchString(n.name) {
				notes = append(notes, Note{n.String(s), s.site(n.at), false})
			}
		}
		r.Fn.Kind = ""
		w.run(r.Fn, s, s.innermost(at), x)
		to := slices.DeleteFunc(slices.Clone(r.Fn.CallsTo), func(c calls.Call) bool { return c.To.Name == short(c.To.Owner) })
		if len(to) == 1 && to[0].To.Table == "" {
			if i := slices.IndexFunc(w.all[to[0].To.Name], func(f *fn) bool { return f.out == to[0].To }); i >= 0 {
				h := w.all[to[0].To.Name][i]
				r.Action, r.ActionSite = h.out.Owner+"."+h.name, h.out.Site
				notes = append(notes, w.inHandler(h)...)
			}
		}
	}
	if w.out.Sites[r.Fn.Owner] == "" {
		w.out.Sites[r.Fn.Owner] = s.path + ":1"
	}
	ruled := s.ext == ".cs" && slices.ContainsFunc(notes, func(n Note) bool { return n.Text == "AllowAnonymous" })
	for _, k := range w.rule {
		if (!k.controllers || h != nil && h.of != nil) && (k.method == "" || k.method == method) && (k.path == nil || k.path.MatchString(address)) && !ruled {
			notes, ruled = append(notes, Note{k.says, k.site, false}), true
		}
	}
	notes = slices.CompactFunc(notes, func(a, b Note) bool { return a.Text == b.Text })
	r.Access, r.Others = checked(notes)
	w.routes = append(w.routes, r)
	w.out.Functions = append(w.out.Functions, r.Fn)
}

func (w *web) inHandler(h *fn) (r []Note) {
	s := h.src
	if s.ext == ".rs" {
		for _, m := range received.FindAllStringSubmatchIndex(s.cut(h.params.a, h.params.b), -1) {
			if t := s.cut(h.params.a+m[2], h.params.a+m[3]); w.asked[t] && !extracted.MatchString(":"+t) {
				r = append(r, Note{"signed in: " + t, s.site(h.params.a + m[2]), true})
			}
		}
		for _, m := range extracted.FindAllStringSubmatchIndex(s.cut(h.params.a, h.params.b), -1) {
			r = append(r, Note{s.cut(h.params.a+m[2], h.params.a+m[3]), s.site(h.params.a + m[2]), true})
		}
	}
	if m := asksInside.FindStringIndex(s.cut(h.body.a, h.body.b)); m != nil && s.ext == ".rb" {
		r = append(r, Note{asked(s.cut(h.body.a+m[0], h.body.a+m[1])), s.site(h.body.a + m[0]), true})
	} else if s.ext == ".rb" && w.refuses(h) {
		r = append(r, Note{"signed in: checked inside", s.site(h.body.a), true})
	}
	if m := asksPolicy.FindStringIndex(s.cut(h.body.a, h.body.b)); m != nil && s.orders != nil {
		name, _, _ := strings.Cut(s.cut(h.body.a+m[0], h.body.a+m[1]), "(")
		r = append(r, Note{"permission: " + name, s.site(h.body.a + m[0]), true})
	}
	for _, c := range s.callsIn(h.body) {
		at, n, who := c.at, s.cut(c.at, c.end), s.receiver(c.at)
		if s.ext == ".rs" && !stops.MatchString(s.cut(s.closes(c.open), len(s.bare))) {
			continue
		}
		if refuses.MatchString(n) && (isCheck.MatchString(who+n) || len(w.resolve(s, h, at, n)) > 0) || s.ext == ".rb" && strings.TrimSuffix(n, "!") == "authorize" {
			if who != "" && who != ")" && who != "self" && who != "this" {
				n = who + "." + n
			}
			r = append(r, Note{"permission: " + n, s.site(at), true})
		}
	}
	return r
}

func (w *web) annotated(s *source) {
	for _, f := range s.fns {
		if f.of != nil && slices.ContainsFunc(s.notes(f.of.head), func(n note) bool { return strings.Contains(n.name, "FeignClient") }) {
			continue
		}
		base, notes := []string{""}, []Note{}
		look := func(s *source, n note, own bool) (method string, address []string, is bool) {
			if enforces.MatchString(n.name) || lets.MatchString(n.name) {
				notes = append(notes, Note{n.String(s), s.site(n.at), false})
			}
			if m := noteVerb.FindStringSubmatch(n.name); m != nil && own {
				w.seen[s.site(n.at)] = true
				return strings.ToUpper(m[1]), n.texts(s, "", "value", "path"), true
			}
			switch n.name {
			case "RequestMapping", "Path", "Route", "Controller", "RoutePrefix":
				w.seen[s.site(n.at)] = true
				if m := regexp.MustCompile(`RequestMethod\s*\.\s*(\w+)|\bmethod\s*=\s*\[?\s*(GET|POST|PUT|PATCH|DELETE)\b`).FindStringSubmatch(s.cut(n.args.a, n.args.b)); m != nil {
					method = m[1] + m[2]
				}
				return method, n.texts(s, "", "value", "path"), true
			}
			return "", nil, false
		}
		if f.of != nil {
			for _, t := range w.lineage(f.of) {
				found := false
				for _, n := range t.src.notes(t.head) {
					if _, a, is := look(t.src, n, false); is && len(a) > 0 {
						base, found = a, true
					}
				}
				if found {
					break
				}
			}
		}
		own, homes := len(notes), []home{}
		if f.of != nil {
			homes = w.heirs(f)
		}
		type asked struct {
			method  string
			address []string
		}
		all, address, is := []asked{}, []string{}, false
		for _, n := range s.notes(f.head) {
			m, a, ok := look(s, n, true)
			if m == "" && n.name == "RequestMapping" {
				m = "ANY"
			}
			if is = is || ok && m != ""; ok && m != "" {
				all = append(all, asked{m, a})
			} else {
				address = append(address, a...)
			}
		}
		if !is {
			continue
		}
		if len(address) == 0 {
			address = []string{""}
		}
		up := prefix{}
		if s.ext == ".rs" {
			up = w.fnPrefix(f, 0)
		}
		if len(homes) == 0 || strings.Join(base, "") != "" {
			homes = append(homes, home{f.of, base, notes[:own]})
		}
		for _, in := range homes {
			for _, x := range all {
				if len(x.address) == 0 {
					x.address = address
				}
				for _, a := range pairs(in.base, x.address) {
					b, a := a[0], a[1]
					full := join(join(up.path, b), a)
					if strings.HasPrefix(a, "~/") || s.ext == ".cs" && strings.HasPrefix(a, "/") {
						full = join("", strings.TrimPrefix(a, "~"))
					}
					if f.of != nil && s.ext == ".cs" {
						full = strings.NewReplacer("[controller]", strings.TrimSuffix(in.of.name, "Controller"), "[action]", f.name).Replace(full)
					}
					w.add(s, f.at, x.method, full, f, span{}, append(slices.Clone(in.notes), notes[own:]...))
				}
			}
		}
	}
}

func pairs(a, b []string) (r [][2]string) {
	for _, x := range a {
		for _, y := range b {
			r = append(r, [2]string{x, y})
		}
	}
	return r
}

type home struct {
	of    *typ
	base  []string
	notes []Note
}

func (w *web) heirs(f *fn) (r []home) {
	seen := map[string]bool{f.of.name: true}
	for todo := slices.Clone(w.does[f.of.name]); len(todo) > 0 && len(r) < 200; todo = todo[1:] {
		if seen[todo[0]] || len(w.types[todo[0]]) != 1 {
			continue
		}
		seen[todo[0]] = true
		t := w.types[todo[0]][0]
		if slices.ContainsFunc(t.src.fns, func(o *fn) bool {
			return o.of == t && o.name == f.name && len(o.src.parts(o.params.a)) == len(f.src.parts(f.params.a))
		}) {
			continue
		}
		todo = append(todo, w.does[t.name]...)
		h := home{of: t}
		for _, n := range t.src.notes(t.head) {
			switch {
			case enforces.MatchString(n.name) || lets.MatchString(n.name):
				h.notes = append(h.notes, Note{n.String(t.src), t.src.site(n.at), false})
			case isPlace.MatchString(n.name):
				w.seen[t.src.site(n.at)] = true
				h.base = append(h.base, n.texts(t.src, "", "value", "path")...)
			}
		}
		if len(h.base) > 0 {
			r = append(r, h)
		}
	}
	return r
}

var isPlace = regexp.MustCompile(`^(RequestMapping|Path|Route|Controller|RoutePrefix)$`)

func (w *web) called(s *source) {
	for _, c := range s.calls {
		name, at, open := s.cut(c.at, c.end), c.at, c.open
		verb, many := isVerb.FindStringSubmatch(name), name == "HandleFunc" || name == "Handle" || strings.EqualFold(name, "route") || name == "resource" || name == "service"
		if verb == nil && !many {
			if s.ext == ".go" && (name == "Combo" || name == "Methods" || name == "Match") {
				w.combined(s, at, open, name)
			}
			continue
		}
		f, who := s.innermost(at), s.receiver(at)
		text, first, ok := s.firstText(open)
		if f == nil && s.ext != ".cs" || asksOther.MatchString(who) && !w.isGroup(s, f, who) && name != "HandleFunc" && name != "Handle" {
			continue
		}
		method := ""
		if s.ext == ".go" && ok && name == strings.ToUpper(name) && len(s.parts(open)) > 1 && aPlainPath.MatchString(text) {
			text = "/" + text
		} else if x := withVerb.FindStringSubmatch(text); ok && x != nil {
			method, text = x[1], x[2]
		} else if s.ext != ".kt" && (!ok || text != "") || s.ext == ".kt" && !(w.grouped(s, f, at) && s.at(s.skip(s.closes(open)+1), "{")) {
			continue
		}
		if verb != nil || name != "Handle" {
			w.seen[s.site(at)], w.seen[s.site(s.skip(first.a))] = true, true
		}
		end := s.closes(open)
		block := s.skip(end + 1)
		hasBlock := s.at(block, "{") && (s.ext == ".kt" || s.ext == ".swift")
		up := w.prefixAt(s, f, at, who, 0)
		for _, u := range w.protected(s, f, at, who) {
			up.notes = append(up.notes, u)
		}
		up.notes = append(up.notes, s.chained(end)...)
		full := join(up.path, text)
		if verb != nil {
			switch {
			case hasBlock:
				if s.ext == ".kt" && f != nil && strings.Contains(s.cut(f.params.a, f.at+(f.params.b-f.at)), "Client") {
					continue
				}
				w.add(s, at, strings.ToUpper(verb[1]), full, nil, span{block, s.closes(block)}, up.notes)
			case len(s.parts(open)) > 1 && s.ext != ".kt" && (s.ext != ".java" || strings.Contains(s.cut(first.b, end), "->") || strings.Contains(s.cut(first.b, end), "::")):
				w.answer(s, f, at, strings.ToUpper(verb[1]), full, span{first.b, end}, up.notes)
			}
			continue
		}
		in, some := span{first.b, end}, false
		if name == "resource" {
			in.b = s.extent(open, true)
			full = join(up.path, text)
		}
		for _, v := range s.callsIn(in) {
			x, o := isVerb.FindStringSubmatch(s.cut(v.at, v.end)), v.open
			if x == nil || s.ext != ".rs" || x[0] != strings.ToLower(x[0]) {
				continue
			}
			args := span{o + 1, s.closes(o)}
			if c := inChain.FindStringSubmatchIndex(s.cut(min(args.b+1, len(s.bare)), len(s.bare))); strings.TrimSpace(s.cut(args.a, args.b)) == "" && c != nil {
				args = span{args.b + c[1], s.closes(args.b + c[1])}
			}
			if strings.TrimSpace(s.cut(args.a, args.b)) == "" {
				continue
			}
			some = true
			w.answer(s, f, v.at, strings.ToUpper(x[1]), full, args, up.notes)
		}
		if !some && (name == "HandleFunc" || name == "Handle") && ok {
			if c := itsMethods.FindStringIndex(s.cut(min(end+1, len(s.bare)), len(s.bare))); c != nil {
				o := end + c[1]
				for _, t := range s.textsIn(span{o, s.closes(o)}) {
					w.answer(s, f, at, strings.ToUpper(s.str(t)), full, in, up.notes)
				}
				for _, t := range regexp.MustCompile(`Method(\w+)`).FindAllStringSubmatch(s.cut(o, s.closes(o)), -1) {
					w.answer(s, f, at, strings.ToUpper(t[1]), full, in, up.notes)
				}
				continue
			}
			if method == "" {
				method = "ANY"
			}
			w.answer(s, f, at, method, full, in, up.notes)
		}
	}
}

var aPlainPath = regexp.MustCompile(`^[\w:][\w/:*.-]*$`)

func (w *web) isGroup(s *source, f *fn, name string) bool {
	return slices.ContainsFunc(w.group, func(g group) bool { return g.src == s && g.fn == f && g.name == name })
}

func (w *web) matched(s *source, f *fn, at, open int, who string) {
	args := s.parts(open)
	if f == nil || len(args) < 3 || !strings.Contains(s.cut(args[0].a, args[0].b), "{") || len(s.textsIn(args[1])) == 0 {
		return
	}
	up := w.prefixAt(s, f, at, who, 0)
	notes := append(slices.Clone(up.notes), w.protected(s, f, at, who)...)
	w.seen[s.site(at)] = true
	for _, m := range verbs.FindAllString(strings.ToUpper(s.raw(args[0].a, args[0].b)), -1) {
		w.answer(s, f, at, m, join(up.path, s.str(s.textsIn(args[1])[0])), span{args[1].b, s.closes(open)}, slices.Clone(notes))
	}
}

var verbs = regexp.MustCompile(`GET|POST|PUT|PATCH|DELETE`)

func (w *web) combined(s *source, at, open int, name string) {
	f, who := s.innermost(at), s.receiver(at)
	if name == "Match" {
		w.matched(s, f, at, open, who)
		return
	}
	text, first, ok := s.firstText(open)
	if f == nil || !ok || who == "" || who == ")" {
		return
	}
	up := w.prefixAt(s, f, at, who, 0)
	notes := append(slices.Clone(up.notes), w.protected(s, f, at, who)...)
	w.seen[s.site(at)] = true
	if args := s.parts(open); name == "Methods" {
		if len(args) < 3 || len(s.textsIn(args[1])) == 0 {
			return
		}
		for _, m := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' }) {
			w.answer(s, f, at, strings.ToUpper(m), join(up.path, s.str(s.textsIn(args[1])[0])), span{args[1].b, s.closes(open)}, slices.Clone(notes))
		}
		return
	}
	notes = append(notes, w.middleware(s, f, s.parts(open)[1:])...)
	for end := s.closes(open); ; {
		m := inChain.FindStringSubmatchIndex(s.cut(end+1, len(s.bare)))
		if m == nil {
			return
		}
		o := end + m[1]
		if v := isVerb.FindStringSubmatch(s.cut(end+1+m[2], end+1+m[3])); v != nil {
			w.answer(s, f, end+1+m[2], strings.ToUpper(v[1]), join(up.path, text), span{first.a, s.closes(o)}.after(o), slices.Clone(notes))
		}
		end = s.closes(o)
	}
}

func (x span) after(i int) span { return span{i + 1, x.b} }

func (w *web) grouped(s *source, f *fn, at int) bool {
	return f != nil && strings.Contains(s.cut(f.at, f.params.b), "Rout") || slices.ContainsFunc(w.group, func(g group) bool { return g.src == s && g.covers.has(at) })
}

func (w *web) blocks(s *source) {
	for _, m := range aBlock.FindAllStringSubmatchIndex(s.bare, -1) {
		if f, at := s.innermost(m[2]), m[2]; f != nil && s.receiver(at) == "" && w.grouped(s, f, at) {
			up := w.prefixAt(s, f, at, "", 0)
			w.add(s, at, strings.ToUpper(s.cut(m[2], m[3])), join(up.path, ""), nil, span{m[1] - 1, s.closes(m[1] - 1)}, up.notes)
		}
	}
}

func (w *web) answer(s *source, f *fn, at int, method, address string, x span, notes []Note) {
	args := s.parts(s.openOf(x))
	var h *fn
	last := span{}
	for _, a := range args {
		if a.b <= x.a || a.a >= x.b {
			continue
		}
		if t := w.named(s, f, a); t != nil {
			if h != nil {
				notes = append(notes, w.middleware(s, f, []span{last})...)
			}
			h, last = t, a
		} else if text := s.cut(a.a, a.b); strings.Contains(text, "=>") || strings.Contains(text, "{") && (s.ext != ".go" || strings.Contains(text, "func")) {
			if a != args[len(args)-1] {
				notes = append(notes, Note{"a function written there", s.site(s.skip(a.a)), false})
				continue
			}
			w.add(s, at, method, address, nil, a, notes)
			return
		} else {
			notes = append(notes, w.middleware(s, f, []span{a})...)
		}
	}
	if h == nil && len(args) > 0 {
		last = args[len(args)-1]
		if n := len(notes); n > 0 && notes[n-1].Site == s.site(s.skip(last.a)) {
			notes = notes[:n-1]
		}
	}
	w.add(s, at, method, address, h, last, notes)
}

func (s *source) openOf(x span) int {
	for i := x.b - 1; i >= 0; i-- {
		if e, ok := s.pair[i]; ok && strings.IndexByte("([{", s.bare[i]) >= 0 && e >= x.b {
			return i
		}
	}
	return max(0, x.a-1)
}

func (w *web) named(s *source, f *fn, x span) *fn {
	if strings.Contains(s.cut(x.a, x.b), "{") {
		return nil
	}
	all := aName.FindAllStringIndex(s.cut(x.a, x.b), -1)
	for i := len(all) - 1; i >= 0; i-- {
		at, end := x.a+all[i][0], x.a+all[i][1]
		if n := s.skip(end); s.at(n, ".") || s.at(n, "::") {
			continue
		}
		if r := w.resolve(s, f, at, s.cut(at, end)); len(r) > 0 && !(s.at(s.skip(end), "(") && s.ext != ".go") {
			return r[0].fn
		}
	}
	return nil
}

func (w *web) protected(s *source, f *fn, at int, who string) (r []Note) {
	if f == nil {
		return nil
	}
	if _, done := w.guards[f]; !done {
		w.guards[f] = w.guardsOf(s, f)
	}
	for _, g := range w.guards[f] {
		counts := g.who == who && g.at < at && same(s, g.at, at)
		if s.ext == ".rs" {
			in := s.inside(g.at)
			counts = g.who == ")" && !strings.Contains(s.cut(min(at, g.at), max(at, g.at)), ";") && (g.at > at || strings.HasPrefix(s.bare[g.at:], "wrap")) && in >= 0 && (span{in, s.closes(in)}).has(at)
		}
		if counts {
			r = append(r, Note{g.args, s.site(g.at), s.ext == ".rs"})
		}
	}
	return r
}

func (w *web) guardsOf(s *source, f *fn) (r []guard) {
	for _, c := range s.callsIn(f.body) {
		n, i, open := s.cut(c.at, c.end), c.at, c.open
		if !protects.MatchString(n) || strings.EqualFold(n, "with") {
			continue
		}
		if args := squash(s.raw(open+1, s.closes(open))); len(args) <= 80 && isCheck.MatchString(args) && !noCheck.MatchString(args) {
			r = append(r, guard{i, args, s.receiver(i)})
		}
	}
	return r
}

func (p *project) lineage(t *typ) (r []*typ) {
	seen := map[string]bool{}
	for todo := []*typ{t}; len(todo) > 0 && len(r) < 8; todo = todo[1:] {
		if t := todo[0]; !seen[t.name] {
			seen[t.name] = true
			r = append(r, t)
			for _, k := range t.parents {
				if len(p.types[k]) == 1 {
					todo = append(todo, p.types[k][0])
				}
			}
		}
	}
	return r
}

func (p *project) signedIn() map[string]bool {
	r := map[string]bool{}
	for _, s := range p.files {
		if s.ext != ".rs" {
			continue
		}
		for _, t := range s.types {
			if body := s.raw(t.body.a, t.body.b); slices.ContainsFunc(t.parents, func(k string) bool { return strings.HasPrefix(k, "FromRequest") }) && strings.Contains(body, "Err") && refusal.MatchString(body) {
				r[t.name] = true
			}
		}
	}
	return r
}

func same(s *source, a, b int) bool {
	in := s.around(a)
	return len(in) == 0 || in[0].has(b)
}
