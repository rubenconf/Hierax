package outline

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

type typ struct {
	src     *source
	name    string
	at      int
	head    span
	body    span
	parents []string
	kept    string
	open    bool
	fields  map[string]string
}

type fn struct {
	src    *source
	name   string
	of     *typ
	in     *fn
	at     int
	head   span
	params span
	body   span
	vars   map[string]string
	gives  string
	out    *calls.Function
}

type call struct{ at, end, open int }

var general = regexp.MustCompile(`^(mod|main|lib|index|routes?|router|handlers?|service|server|api|controller|models?|types|utils?|config|errors?)$`)

func (s *source) typeAt(i int) (r *typ) {
	for _, t := range s.types {
		if t.body.has(i) && (r == nil || t.body.a > r.body.a) {
			r = t
		}
	}
	return r
}

func (s *source) above(i, from int) int {
	for i--; i >= from; i-- {
		switch s.bare[i] {
		case ')', ']':
			if o, ok := s.pair[i]; ok {
				i = o
			}
		case ';', '{', '}':
			return i + 1
		}
	}
	return from
}

func (s *source) headOf(open int) string { return s.cut(s.above(open, 0), open) }

func short(name string) string { return name[strings.LastIndexAny(name, "./")+1:] }

func (p *project) owner(f *fn) string {
	if f.of != nil && f.src.who != nil {
		end := f.of.name[strings.LastIndex(f.of.name, ".")+1:]
		if slices.ContainsFunc(p.ends[end], func(t *typ) bool { return t.name != f.of.name }) {
			return f.of.name
		}
		return end
	}
	if f.of != nil {
		if p.homes[f.of.name] > 1 {
			name := f.of.name
			for _, t := range f.src.types {
				if t.body.a < f.of.at && t.body.has(f.of.at) {
					name = t.name + "." + name
					break
				}
			}
			return path.Base(path.Dir(f.src.path)) + "/" + name
		}
		return f.of.name
	}
	return p.fileName(f.src)
}

func (p *project) fileName(s *source) string {
	base, folder := path.Base(s.path), path.Base(path.Dir(s.path))
	if general.MatchString(strings.TrimSuffix(base, s.ext)) && folder != "." && folder != "src" || p.names[base] > 1 && folder != "." {
		return folder + "/" + base
	}
	return base
}
