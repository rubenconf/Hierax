package outline

import (
	"cmp"
	"hash/fnv"
	"maps"
	"path"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"hierax/internal/calls"
	"hierax/internal/schema"
)

type project struct {
	files   []*source
	types   map[string][]*typ
	loose   map[string][]*fn
	inside  map[string]map[string][]*fn
	all     map[string][]*fn
	does    map[string][]string
	homes   map[string]int
	ends    map[string][]*typ
	lent    map[*source][]string
	closest map[string]*typ
	names   map[string]int
	mapped  map[string][]string
	tables  map[string]string
	direct  map[string]string
	fields  map[string]map[string]bool
	data    map[string]*calls.Function
	used    map[*fn][]place
	skipped map[string]bool
	out     *calls.Program
}

type place struct {
	src *source
	at  int
	fn  *fn
}

type target struct {
	fn     *fn
	unsure bool
}

const manyTargets = 3

var (
	rustUse  = regexp.MustCompile(`(?m)^\s*(?:pub(?:\([^)]*\))?\s+)?use\s+([^;]+);`)
	goImport = regexp.MustCompile(`(?m)^\s*(?:import\s+)?(\w+)?\s*"([\w./-]+)"\s*$`)
	decides  = regexp.MustCompile(`\b(if|else|catch|switch|match|case|when|except)\b`)
	common   = regexp.MustCompile(`^(insert|update|remove|delete|select|filter|replace|collect|execute|forEach|contains|equals|toString|append|create|findFirst|findAny|orElse\w*|isEmpty|length|format|unwrap\w*|expect|into_\w+|as_\w+|to_\w+|get\w{0,6}|status|handle|invoke|accept|submit|commit|finish|starts?_?[wW]ith|decode|encode|parse|connect|listen)$`)
	isSQL    = regexp.MustCompile(`(?is)^[\s(]*(select\s.*?\sfrom|insert\s+(?:ignore\s+|or\s+\w+\s+)?into|update\s+\S+\s+(?:as\s+\w+\s+|\w+\s+)?set|delete\s+from|replace\s+into|truncate\s+table|with\s+(?:recursive\s+)?\w+\s+(?:\([^)]*\)\s+)?as)\s`)
	inSQL    = regexp.MustCompile("(?i)\\b(delete\\s+from|from|join|into|update|table)\\s+[`\"\\[]?([A-Za-z_][\\w.]*)")
	noteSQL  = regexp.MustCompile(`--[^\n]*`)
	withSQL  = regexp.MustCompile(`(?i)(?:\bwith\s+(?:recursive\s+)?|\)\s*,\s*)(\w+)\s+(?:\([^)]*\)\s+)?as\s*\(`)
	notTable = regexp.MustCompile(`(?i)^(set|select|lateral|only|unnest|where|values|if|the|a|now)$`)
	changes  = regexp.MustCompile(`(?i)^(save|insert|update|delete|remove|persist|merge|create|add|upsert|destroy|store)`)
	itsTable = regexp.MustCompile(`@Table\b|\[Table\b|@Entity\b|@Document\b|@Entity\(`)
	aMapper  = regexp.MustCompile(`<mapper\s+namespace\s*=\s*"([\w.]+)"`)
	aQuery   = regexp.MustCompile(`(?s)<(select|insert|update|delete)\s[^>]*?\bid\s*=\s*"(\w+)"[^>]*>(.*?)</(?:select|insert|update|delete)>`)
	aPiece   = regexp.MustCompile(`(?s)<sql\s+id\s*=\s*"(\w+)"\s*>(.*?)</sql>`)
	anInsert = regexp.MustCompile(`<include\s+refid\s*=\s*"(?:[\w.]*\.)?(\w+)"\s*/?>`)
	aTag     = regexp.MustCompile(`<[^>]+>`)
	dbSet    = regexp.MustCompile(`\bDbSet\s*<\s*(\w+)\s*>\s+(\w+)`)
)

func newProject(files []File) *project {
	p := &project{types: map[string][]*typ{}, loose: map[string][]*fn{}, inside: map[string]map[string][]*fn{}, all: map[string][]*fn{}, does: map[string][]string{}, homes: map[string]int{}, ends: map[string][]*typ{},
		names: map[string]int{}, mapped: map[string][]string{}, tables: map[string]string{}, direct: map[string]string{}, fields: map[string]map[string]bool{}, data: map[string]*calls.Function{}, used: map[*fn][]place{}, skipped: map[string]bool{},
		out: &calls.Program{Sites: map[string]string{}, Comments: map[string]string{}}}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	read, wait, turn := make([]*source, len(files)), sync.WaitGroup{}, make(chan bool, runtime.NumCPU())
	for i, f := range files {
		if path.Ext(f.Path) == ".xml" {
			p.mapper(f.Text)
		}
		if Languages[path.Ext(f.Path)] == "" {
			continue
		}
		wait.Add(1)
		go func() {
			turn <- true
			defer func() { <-turn; wait.Done() }()
			read[i] = readSource(f)
		}()
	}
	wait.Wait()
	for _, s := range read {
		if s == nil {
			continue
		}
		p.files = append(p.files, s)
		p.names[path.Base(s.path)]++
		here := map[string]bool{}
		for _, t := range s.types {
			p.types[t.name] = append(p.types[t.name], t)
			end := t.name[strings.LastIndex(t.name, ".")+1:]
			p.ends[end] = append(p.ends[end], t)
			if !here[t.name] && s.ext != ".rs" {
				p.homes[t.name]++
			}
			here[t.name] = true
		}
	}
	for _, s := range p.files {
		for _, t := range s.types {
			for i, k := range t.parents {
				if s.who != nil {
					k = p.nested(t.name, k)
					t.parents[i] = k
				}
				if !slices.Contains(p.does[k], t.name) {
					p.does[k] = append(p.does[k], t.name)
				}
			}
		}
	}
	p.known()
	for _, s := range p.files {
		for _, m := range dbSet.FindAllStringSubmatch(s.bare, -1) {
			p.tables[m[1]] = m[2]
		}
		for _, t := range s.types {
			if head := s.cut(t.head.a, t.head.b); itsTable.MatchString(head) {
				p.tables[t.name] = strings.ToLower(regexp.MustCompile(`([a-z0-9])([A-Z])`).ReplaceAllString(t.name, "${1}_$2"))
				for _, a := range s.notes(t.head) {
					if x := a.texts(s, "name", "value", "collection", ""); (a.name == "Table" || a.name == "Document") && len(x) > 0 {
						p.tables[t.name] = x[0]
					}
				}
			}
		}
		for _, f := range s.fns {
			p.all[f.name] = append(p.all[f.name], f)
			f.out = &calls.Function{Owner: p.owner(f), Name: f.name, Site: s.site(f.at), Method: true, Loose: s.who != nil, Print: s.print(span{f.params.a, max(f.params.b, f.body.b)})}
			if p.out.Sites[f.out.Owner] == "" {
				p.out.Sites[f.out.Owner] = s.path + ":1"
			}
			p.out.Functions = append(p.out.Functions, f.out)
			if f.of == nil {
				p.loose[f.name] = append(p.loose[f.name], f)
				continue
			}
			p.out.Sites[f.out.Owner] = s.site(f.of.at)
			if p.inside[f.of.name] == nil {
				p.inside[f.of.name] = map[string][]*fn{}
			}
			p.inside[f.of.name][f.name] = append(p.inside[f.of.name][f.name], f)
		}
	}
	return p
}

func (s *source) useOf(text string, above []string) {
	text = strings.TrimSpace(text)
	before, list, is := strings.Cut(text, "{")
	from := slices.Clone(above)
	for _, x := range strings.Split(before, "::") {
		if x = strings.TrimSpace(x); x != "" {
			from = append([]string{x}, from...)
		}
	}
	if !is {
		if len(from) > 1 {
			s.uses[from[0]] = from[1:]
		}
		return
	}
	depth, start := 0, 0
	list = strings.TrimSuffix(strings.TrimSpace(list), "}") + ","
	for i, c := range list {
		switch {
		case c == '{':
			depth++
		case c == '}':
			depth--
		case c == ',' && depth == 0:
			if x := list[start:i]; strings.TrimSpace(x) != "" {
				s.useOf(x, from)
			}
			start = i + 1
		}
	}
}

func readSource(f File) *source {
	s := newSource(f)
	if s.ext == ".rs" {
		s.uses = map[string][]string{}
		for _, m := range rustUse.FindAllStringSubmatch(s.bare, -1) {
			s.useOf(m[1], nil)
		}
	}
	if s.ext == ".go" {
		s.imports = map[string]string{}
		for _, m := range goImport.FindAllStringSubmatch(s.code, -1) {
			name := m[1]
			if name == "" {
				name = path.Base(m[2])
			}
			s.imports[name] = m[2]
		}
	}
	return s
}

func (s *source) print(x span) uint64 {
	h := fnv.New64a()
	for _, w := range strings.Fields(s.raw(x.a, min(x.b, len(s.code)))) {
		h.Write([]byte(w))
	}
	return h.Sum64()
}

func (p *project) mapper(text string) {
	m := aMapper.FindStringSubmatch(text)
	if m == nil {
		return
	}
	pieces := map[string]string{}
	for _, x := range aPiece.FindAllStringSubmatch(text, -1) {
		pieces[x[1]] = x[2]
	}
	owner := m[1][strings.LastIndex(m[1], ".")+1:]
	for _, q := range aQuery.FindAllStringSubmatch(text, -1) {
		sql := q[3]
		for range 3 {
			sql = anInsert.ReplaceAllStringFunc(sql, func(s string) string { return pieces[anInsert.FindStringSubmatch(s)[1]] })
		}
		sql = aTag.ReplaceAllString(regexp.MustCompile(`<set>`).ReplaceAllString(sql, " set "), " ")
		p.mapped[owner+"."+q[2]] = append(p.mapped[owner+"."+q[2]], sql)
	}
}

func (p *project) follow() {
	for _, s := range p.files {
		for _, f := range s.fns {
			p.run(f.out, s, f, f.body)
			if f.of == nil {
				continue
			}
			for _, sql := range p.mapped[f.of.name+"."+f.name] {
				p.sql(f.out, sql, s.site(f.at), false)
			}
			for _, a := range s.notes(f.head) {
				for _, t := range s.joined(a.args) {
					p.sql(f.out, t.text, s.site(t.at), false)
				}
			}
		}
	}
}

func (p *project) run(to *calls.Function, s *source, f *fn, x span) {
	x.b = min(x.b, len(s.bare))
	for _, c := range s.callsIn(x) {
		at, name := c.at, s.cut(c.at, c.end)
		if s.innermost(at) != f {
			continue
		}
		if s.who != nil {
			for _, t := range p.called(s, f, c, name) {
				p.used[t.fn] = append(p.used[t.fn], place{s, at, f})
				link(to, t.fn.out, s.site(at), t.unsure, s.sometimes(at, x))
			}
			continue
		}
		if p.saves(to, s, f, at, name) {
			continue
		}
		if h := p.sent(s, f, at, name, c.open); h != nil {
			link(to, h.out, s.site(at), false, s.sometimes(at, x))
			continue
		}
		for _, t := range p.resolve(s, f, at, name) {
			t.fn = p.overload(t.fn, len(s.parts(c.open)))
			p.used[t.fn] = append(p.used[t.fn], place{s, at, f})
			link(to, t.fn.out, s.site(at), t.unsure, s.sometimes(at, x))
		}
	}
	p.touched(to, s, f, x)
	for _, t := range s.joined(x) {
		if s.innermost(t.at) == f {
			p.sql(to, t.text, s.site(t.at), s.sometimes(t.at, x))
		}
	}
}

type written struct {
	text string
	at   int
}

func (s *source) joined(x span) (r []written) {
	end := -1
	for _, t := range s.textsIn(x) {
		if end >= 0 && strings.Trim(s.cut(end, t.a), " \t\r\n\"'`") == "+" {
			r[len(r)-1].text += s.str(t)
		} else {
			r = append(r, written{s.str(t), t.a})
		}
		end = t.b
	}
	return r
}

func (s *source) innermost(i int) (r *fn) {
	n := sort.Search(len(s.fns), func(n int) bool { return s.fns[n].at > i })
	for n--; n >= 0; n-- {
		if s.fns[n].body.has(i) || s.fns[n].params.has(i) {
			return s.fns[n]
		}
	}
	return nil
}

func (s *source) sometimes(i int, in span) bool {
	for _, b := range s.perhaps {
		if b.a > in.a && b.has(i) {
			return true
		}
	}
	for _, b := range s.around(i) {
		if b.a <= in.a {
			return false
		}
		if decides.MatchString(s.headOf(b.a)) {
			return true
		}
	}
	return false
}

func link(from, to *calls.Function, site string, unsure, sometimes bool) {
	if from == to {
		return
	}
	for i := range from.CallsTo {
		if c := &from.CallsTo[i]; c.To == to {
			c.Unsure, c.Sometimes = c.Unsure && unsure, c.Sometimes && sometimes
			return
		}
	}
	from.CallsTo = append(from.CallsTo, calls.Call{To: to, Site: site, Unsure: unsure, Sometimes: sometimes})
}

func (s *source) receiver(at int) string {
	i := s.back(at - 1)
	switch {
	case i > 0 && (s.at(i-1, "::") || s.at(i-1, "->") || s.at(i-1, "?.") || s.at(i-1, "!.")):
		i -= 2
	case s.at(i, "."):
		i--
	default:
		return ""
	}
	if w := s.wordBefore(s.back(i)); w != "" {
		return w
	}
	return ")"
}

func (p *project) typeOf(s *source, f *fn, name string) string {
	for in := f; in != nil; in = in.in {
		if t := in.vars[name]; strings.HasSuffix(t, "()") {
			return p.given(t[:len(t)-2])
		} else if t != "" {
			return t
		}
	}
	if f != nil && f.of != nil {
		for _, t := range p.types[f.of.name] {
			if t.fields[name] != "" {
				return t.fields[name]
			}
		}
	}
	return ""
}

func (p *project) given(call string) (t string) {
	for _, f := range p.all[call] {
		if t != "" && t != f.gives {
			return ""
		}
		t = f.gives
	}
	if t = cmp.Or(t, strings.TrimPrefix(call, "New")); len(p.types[t]) == 0 {
		return ""
	}
	return t
}

func (p *project) method(s *source, class, name string, seen map[string]bool) (r []target) {
	if seen[class] {
		return nil
	}
	seen[class] = true
	promised := false
	for _, f := range p.inside[class][name] {
		if f.body.b > f.body.a || len(p.mapped[class+"."+name]) > 0 || strings.Contains(f.src.raw(f.head.a, f.head.b), "@Query") {
			r = append(r, target{f, false})
		} else {
			promised = true
		}
	}
	if len(r) > 0 {
		slices.SortStableFunc(r, func(a, b target) int { return far(s, a.fn) - far(s, b.fn) })
		return r[:1]
	}
	if len(seen) == 1 {
		for _, c := range p.does[class] {
			for _, t := range p.inside[c][name] {
				if t.body.b > t.body.a {
					r = append(r, target{t, false})
				}
			}
		}
	}
	if len(r) == 0 && !promised {
		for _, t := range p.types[class] {
			for _, k := range t.parents {
				if r = p.method(s, k, name, seen); len(r) > 0 {
					return r
				}
			}
		}
	}
	if len(r) > manyTargets {
		p.skipped[class+"."+name] = true
		return nil
	}
	for i := range r {
		r[i].unsure = len(r) > 1
	}
	return r
}

func (p *project) resolve(s *source, f *fn, at int, name string) []target {
	who := s.receiver(at)
	if s.imports[who] != "" {
		return p.nearest(s, p.loose[name], []string{who})
	}
	if from := s.uses[name]; who == "" && len(from) > 0 && len(p.loose[name]) > 0 {
		if r := p.nearest(s, p.loose[name], from); len(r) > 0 {
			return r
		} else if len(p.loose[name]) == 1 {
			return []target{{p.loose[name][0], false}}
		}
	}
	switch {
	case who == "" || who == "this" || who == "self" || who == "Self" || who == "super" || who == "base":
		if f != nil && f.of != nil {
			if r := p.method(s, f.of.name, name, map[string]bool{}); len(r) > 0 {
				return r
			}
		}
		if who != "" {
			return nil
		}
		if len(p.inside[name][name]) > 0 {
			return p.method(s, name, name, map[string]bool{})
		}
		return p.nearest(s, p.loose[name], nil)
	case len(p.types[who]) > 0:
		return p.method(s, who, name, map[string]bool{})
	}
	if t := p.typeOf(s, f, who); len(p.types[t]) > 0 {
		return p.method(s, t, name, map[string]bool{})
	} else if t != "" && who != ")" {
		return nil
	}
	if r := p.nearest(s, p.loose[name], s.qualifiers(at)); who != ")" && len(r) > 0 {
		return r
	}
	if ts := p.fields[who]; len(ts) == 1 {
		for t := range ts {
			r := p.method(s, t, name, map[string]bool{})
			for i := range r {
				r[i].unsure = true
			}
			return r
		}
	}
	if all := slices.DeleteFunc(slices.Clone(p.all[name]), func(x *fn) bool { return x.body.b == x.body.a || x.of == nil }); len(all) == 1 && len(name) > 5 && !common.MatchString(name) {
		return []target{{all[0], true}}
	}
	return nil
}

func far(s *source, f *fn) int {
	switch {
	case f.src == s:
		return 0
	case path.Dir(f.src.path) == path.Dir(s.path):
		return 1
	}
	return 2
}

func (s *source) qualifiers(at int) (r []string) {
	for {
		w := s.receiver(at)
		if w == "" || w == ")" {
			return r
		}
		r = append(r, w)
		at = strings.LastIndex(s.cut(0, at), w)
	}
}

func (p *project) nearest(s *source, fs []*fn, module []string) []target {
	best, points, tie := (*fn)(nil), 0, false
	for _, f := range fs {
		n := 3 - far(s, f)
		if len(module) > 0 && s.ext == ".go" {
			if n = 0; strings.HasSuffix("/"+s.imports[module[0]], "/"+path.Dir(f.src.path)) {
				n = 4
			}
		} else if len(module) > 0 {
			n = 0
			folders := strings.Split(strings.TrimSuffix(f.src.path, f.src.ext), "/")
			for i, m := range module {
				if !slices.ContainsFunc(folders, func(d string) bool {
					d = strings.ReplaceAll(d, "-", "_")
					return d == m || strings.HasSuffix(m, "_"+d)
				}) {
					if i == 0 && m != "crate" && m != "super" {
						break
					}
					continue
				}
				n += 4
			}
		}
		if n > points {
			best, points, tie = f, n, false
		} else if n == points && best != nil && f.src != best.src {
			tie = true
		}
	}
	if best == nil || tie || s.ext == ".go" && len(module) == 0 && points < 2 {
		return nil
	}
	return []target{{best, false}}
}

func (p *project) tells(f *fn) bool {
	return f.body.b > f.body.a || len(p.mapped[f.of.name+"."+f.name]) > 0 || slices.ContainsFunc(f.src.notes(f.head), func(a note) bool { return len(f.src.textsIn(a.args)) > 0 })
}

func (p *project) saves(to *calls.Function, s *source, f *fn, at int, name string) bool {
	who := s.receiver(at)
	for _, t := range p.types[p.typeOf(s, f, who)] {
		if t.kept != "" && !slices.ContainsFunc(p.inside[t.name][name], p.tells) {
			table := p.tables[t.kept]
			if table == "" {
				return false
			}
			p.table(to, table, changes.MatchString(name), s.site(at), true, s.sometimes(at, f.body))
			return true
		}
	}
	if s.ext == ".cs" {
		for _, t := range slices.Sorted(maps.Values(p.tables)) {
			if t == who {
				p.table(to, t, changes.MatchString(name), s.site(at), false, false)
				return true
			}
		}
	}
	return false
}

func (p *project) sql(to *calls.Function, text, site string, sometimes bool) {
	text = noteSQL.ReplaceAllString(text, "")
	if !isSQL.MatchString(text + " ") {
		return
	}
	own := map[string]bool{}
	for _, m := range withSQL.FindAllStringSubmatch(text, -1) {
		own[strings.ToLower(m[1])] = true
	}
	columns := schema.Selected(text)
	for _, m := range inSQL.FindAllStringSubmatch(text, -1) {
		how := strings.ToLower(m[1])
		if !own[strings.ToLower(m[2])] && !notTable.MatchString(m[2]) {
			p.table(to, cmp.Or(p.tables[m[2]], m[2]), how != "from" && how != "join", site, false, sometimes)
			for i := range to.CallsTo {
				if c := &to.CallsTo[i]; c.Site == site && c.To.Table == cmp.Or(p.tables[m[2]], m[2]) {
					c.Columns = schema.WithColumns(c.Columns, columns[m[2]]...)
				}
			}
		}
	}
}

func (p *project) table(to *calls.Function, table string, writes bool, site string, guess, sometimes bool) {
	name := "read"
	if writes {
		name = "write"
	}
	k := table + "." + name
	if p.data[k] == nil {
		p.data[k] = &calls.Function{Method: true, Kind: "data", Owner: table, Name: name, Site: site, Table: table, Writes: writes, Guess: guess}
		p.out.Functions = append(p.out.Functions, p.data[k])
		if p.out.Sites[table] == "" {
			p.out.Sites[table] = site
		}
	}
	link(to, p.data[k], site, false, sometimes)
}
