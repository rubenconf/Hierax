package outline

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

var (
	exposed   = regexp.MustCompile(`\bobject\s+(\w+)\s*:\s*\w*Table\s*\(\s*("(\w+)")?`)
	inExposed = regexp.MustCompile(`\b([A-Z]\w*)\s*\.\s*(select\w*|slice|insert\w*|update|delete\w*|replace|upsert|batch\w+|\w*[jJ]oin)\b`)
	diesel    = regexp.MustCompile(`(\b(?:insert_into|update|delete|replace_into)\s*\(\s*)?\b([a-z]\w*)::table\b`)
	byName    = regexp.MustCompile(`\bdiesel::(?:update|delete)\s*\(\s*(\w+)\s*\)`)
	erases    = regexp.MustCompile(`\.\s*Execute(?:Delete|Update)`)
	inSet     = regexp.MustCompile(`\.\s*([A-Z]\w*)\b(?:\s*\.\s*(\w+))?`)
	setWrites = regexp.MustCompile(`^(Add|Remove|Update|Attach|Execute(Delete|Update))`)
	inGorm    = regexp.MustCompile(`\.\s*(Find|First|Last|Take|Create|Save|Updates?|Delete|Model|Where|FirstOrCreate|FirstOrInit|Count|Scan|Pluck|CreateInBatches|Insert|InsertOne|Get|Exist|Table|Iterate|FindAndCount)\s*\(`)
	inXorm    = regexp.MustCompile(`\.\s*((?:Get|Find|Exist|Count|Delete)\w*)\[\s*(?:\w+\.)?(\w+)`)
	gormWrite = regexp.MustCompile(`^(Insert|Create|Save|Update|Delete|FirstOrCreate)`)
	itsName   = regexp.MustCompile(`TableName\(\)\s*string\s*\{\s*return\s*"(\w+)"`)
	aSend     = regexp.MustCompile(`^(Send|SendAsync|Publish|send|publish|dispatch)$`)
	aNew      = regexp.MustCompile(`^\s*new\s+(?:(\w+)\.)?(\w+)`)
	handles   = regexp.MustCompile(`Handler\s*<\s*(?:(\w+)\.)?(\w+)`)
)

func plural(s string) string {
	switch {
	case strings.HasSuffix(s, "s"):
		return s
	case s == "person":
		return "people"
	case strings.HasSuffix(s, "x"), strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	case strings.HasSuffix(s, "y") && !strings.Contains("aeiou", s[max(0, len(s)-2):len(s)-1]):
		return s[:len(s)-1] + "ies"
	}
	return s + "s"
}

var hump = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func snake(s string) string { return strings.ToLower(hump.ReplaceAllString(s, "${1}_$2")) }

func (p *project) known() {
	for _, s := range p.files {
		for _, t := range s.types {
			for n, k := range t.fields {
				if len(p.types[k]) > 0 {
					if p.fields[n] == nil {
						p.fields[n] = map[string]bool{}
					}
					p.fields[n][k] = true
				}
			}
			if body := s.raw(t.body.a, min(t.body.b, len(s.code))); s.ext == ".go" && (strings.Contains(body, "gorm.Model") || strings.Contains(body, `gorm:"`) || strings.Contains(body, `xorm:"`)) {
				if p.direct[t.name] = plural(snake(t.name)); strings.Contains(body, `xorm:"`) {
					p.direct[t.name] = snake(t.name)
				}
				for _, f := range s.fns {
					if m := itsName.FindStringSubmatch(s.raw(f.at, min(f.body.b, len(s.code)))); m != nil && f.of != nil && f.of.name == t.name {
						p.direct[t.name] = m[1]
					}
				}
			}
		}
		if s.ext == ".kt" {
			for _, m := range exposed.FindAllStringSubmatch(s.code, -1) {
				p.direct[m[1]] = m[1]
				if m[3] != "" {
					p.direct[m[1]] = m[3]
				}
			}
		}
	}
}

func (p *project) touched(to *calls.Function, s *source, f *fn, x span) {
	each := func(e *regexp.Regexp, do func(m []int, group func(int) string)) {
		for _, m := range e.FindAllStringSubmatchIndex(s.cut(x.a, x.b), -1) {
			if s.innermost(x.a+m[0]) == f {
				do(m, func(g int) string {
					if m[2*g] < 0 {
						return ""
					}
					return s.cut(x.a+m[2*g], x.a+m[2*g+1])
				})
			}
		}
	}
	put := func(at int, table string, writes, guess bool) {
		p.table(to, table, writes, s.site(x.a+at), guess, s.sometimes(x.a+at, x))
	}
	switch s.ext {
	case ".rb":
		p.rows(s, f, x, func(at int, table string, writes, guess bool) { put(at-x.a, table, writes, guess) })
	case ".ex", ".exs":
		p.stored(s, f, x, put)
	case ".kt":
		each(inExposed, func(m []int, g func(int) string) {
			if t := p.direct[g(1)]; t != "" {
				put(m[2], t, changes.MatchString(g(2)) || strings.HasPrefix(g(2), "batch"), false)
			}
		})
	case ".rs":
		each(diesel, func(m []int, g func(int) string) { put(m[4], g(2), g(1) != "", false) })
		each(byName, func(m []int, g func(int) string) {
			if t := regexp.MustCompile(`\blet\s+(?:mut\s+)?` + g(1) + `\s*=\s*(\w+)::table\b`).FindStringSubmatch(s.cut(x.a, x.a+m[0])); t != nil {
				put(m[2], t[1], true, false)
			}
		})
	case ".cs":
		sets := map[string]bool{}
		for _, t := range p.tables {
			sets[t] = true
		}
		each(inSet, func(m []int, g func(int) string) {
			if sets[g(1)] && !s.isImport(x.a+m[2]) {
				put(m[2], g(1), setWrites.MatchString(g(2)) || erases.MatchString(s.cut(x.a+m[1], x.a+m[1]+strings.IndexByte(s.cut(x.a+m[1], x.b)+";", ';'))), false)
			}
		})
	case ".go":
		each(inXorm, func(m []int, g func(int) string) {
			if t := p.direct[g(2)]; t != "" {
				put(m[2], t, strings.HasPrefix(g(1), "Delete"), true)
			}
		})
		each(inGorm, func(m []int, g func(int) string) {
			for _, a := range s.parts(x.a + m[1] - 1) {
				for _, n := range aName.FindAllString(s.cut(a.a, a.b), -1) {
					t := p.direct[n]
					if t == "" {
						t = p.direct[p.typeOf(s, f, n)]
					}
					if t != "" {
						put(m[2], t, gormWrite.MatchString(g(1)), true)
						break
					}
				}
			}
		})
	}
}

func (s *source) isImport(i int) bool {
	l := strings.TrimSpace(s.cut(s.lines[s.line(i)-1], i))
	return strings.HasPrefix(l, "using ") || strings.HasPrefix(l, "namespace ")
}

func (p *project) sent(s *source, f *fn, at int, name string, open int) *fn {
	if !aSend.MatchString(name) || s.receiver(at) == "" || len(s.parts(open)) == 0 {
		return nil
	}
	first := s.parts(open)[0]
	arg := strings.TrimSpace(s.cut(first.a, first.b))
	m := aNew.FindStringSubmatch(arg)
	if m == nil && f != nil && regexp.MustCompile(`^\w+$`).MatchString(arg) {
		m = regexp.MustCompile(`(?:(\w+)\.)?(\w+)\s+` + arg + `\b`).FindStringSubmatch(s.cut(f.params.a, f.params.b))
	}
	if m == nil {
		return nil
	}
	all := []*fn{}
	for _, n := range []string{"Handle", "handle", "HandleAsync", "Consume"} {
		for _, h := range p.all[n] {
			if h.of == nil || h.of.body.a <= h.of.at {
				continue
			}
			k := handles.FindStringSubmatch(h.src.cut(h.of.at, h.of.body.a))
			outer := ""
			for _, t := range h.src.types {
				if t.body.has(h.of.at) {
					outer = t.name
					break
				}
			}
			if k != nil && k[2] == m[2] && (m[1] == "" || m[1] == k[1] || m[1] == outer) {
				all = append(all, h)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b *fn) int { return far(s, a) - far(s, b) })
	if len(all) == 0 || len(all) > 1 && far(s, all[0]) == far(s, all[1]) {
		return nil
	}
	return all[0]
}
