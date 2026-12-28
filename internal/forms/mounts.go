package forms

import (
	"path"
	"slices"
	"strings"
)

type Reach struct {
	Before   string `json:"before,omitempty"`
	Relative bool   `json:"relative,omitempty"`
}

const mountsInside = 5

func (s *sheet) mount(known []Form, n int, prefix, covers string) (Form, bool) {
	inside := clean(prefix)
	left, ok := without(inside, s.prefix(known, n))
	if !ok {
		return Form{}, false
	}
	for _, c := range s.callsIn(n) {
		f := Form{Kind: Mount, Ext: path.Ext(s.Path), Word: c.word(), Arg: -1, Example: s.site(n)}
		for i, a := range c.args {
			for _, l := range literals(a.text, c.bare) {
				if strings.Trim(l.text, "/") != "" && strings.Trim(clean(l.text), "/") == strings.Trim(left, "/") {
					f.Arg, f.As = i, l.as
				}
			}
		}
		if left != "" && f.Arg < 0 {
			continue
		}
		for i, a := range c.args {
			if i == f.Arg {
				continue
			}
			for _, l := range written(a.text) {
				if to, ok := s.reach(l, covers); ok {
					f.To = to
					return f, true
				}
			}
		}
	}
	return Form{}, false
}

func written(text string) (r []string) {
	for i := 0; i < len(text); i++ {
		if strings.IndexByte("\"'`", text[i]) >= 0 {
			if end := strings.IndexByte(text[i+1:], text[i]); end > 0 {
				r = append(r, text[i+1:i+1+end])
				i += end + 1
			}
		}
	}
	for _, l := range literals(text, false) {
		if l.as == "symbol" {
			r = append(r, l.text)
		}
	}
	return r
}

func asPath(l string) string {
	if !strings.Contains(l, "/") {
		l = strings.ReplaceAll(l, ".", "/")
	}
	return l
}

func (s *sheet) reach(l, covers string) (Reach, bool) {
	if strings.HasPrefix(l, ".") && isTarget(path.Join(path.Dir(s.Path), l), covers) {
		return Reach{Relative: true}, true
	}
	name := asPath(l)
	for d := path.Dir(covers); name != "" && !strings.HasPrefix(l, "."); d = path.Dir(d) {
		if isTarget(path.Join(d, name), covers) {
			return Reach{Before: strings.TrimPrefix(d, ".")}, true
		}
		if d == "." || d == "/" {
			break
		}
	}
	return Reach{}, false
}

func isTarget(named, file string) bool {
	return named == file || noExt(named) == noExt(file) || path.Dir(file) == named && slices.Contains([]string{"index", "mod", "__init__", "urls", "routes"}, stem(file))
}

func noExt(p string) string { return strings.TrimSuffix(p, path.Ext(p)) }

func expand(files []File, known []Form) []Form {
	plain := slices.DeleteFunc(slices.Clone(known), func(f Form) bool { return f.Kind == Mount })
	if len(plain) == len(known) {
		return known
	}
	mounts := slices.DeleteFunc(slices.Clone(known), func(f Form) bool { return f.Kind != Mount })
	var sheets []*sheet
	for _, f := range files {
		if slices.ContainsFunc(mounts, func(m Form) bool { return m.Ext == path.Ext(f.Path) && hasParts(f.Text, m.Word) }) {
			sheets = append(sheets, newSheet(f))
		}
	}
	all := plain
	for range mountsInside {
		next := slices.Clone(plain)
		for _, s := range sheets {
			next = append(next, s.mounted(files, all, mounts, next)...)
		}
		if len(next) == len(all) && slices.EqualFunc(next, all, func(a, b Form) bool { return a.Covers == b.Covers && a.Prefix == b.Prefix }) {
			break
		}
		all = next
	}
	return all
}

func (s *sheet) mounted(files []File, all, mounts, already []Form) (r []Form) {
	covers := s.covers(all)
	for n := 1; n <= len(s.starts); n++ {
		for _, c := range s.callsIn(n) {
			for _, m := range mounts {
				if _, is := verbIn(c.word(), m.Word); !is || m.Ext != path.Ext(s.Path) || len(c.args) <= m.Arg {
					continue
				}
				prefix := s.over(all, covers, n, "")
				if m.Arg >= 0 {
					l := literals(c.args[m.Arg].text, c.bare)
					if len(l) == 0 {
						continue
					}
					prefix = joined(prefix, clean(l[0].text))
				}
				target := s.target(files, c, m)
				same := func(f Form) bool { return f.Kind == Under && f.Covers == target && f.made }
				if target != "" && !slices.ContainsFunc(already, same) && !slices.ContainsFunc(r, same) {
					r = append(r, Form{Kind: Under, Prefix: prefix, Covers: target, Example: s.site(n), made: true})
				}
			}
		}
	}
	return r
}

func (s *sheet) target(files []File, c called, m Form) string {
	for i, a := range c.args {
		if i == m.Arg {
			continue
		}
		for _, l := range written(a.text) {
			named := path.Join(m.To.Before, asPath(l))
			if m.To.Relative {
				named = path.Join(path.Dir(s.Path), l)
			}
			begins := noExt(named)
			if at := slices.IndexFunc(files, func(f File) bool {
				return strings.HasPrefix(f.Path, begins) && f.Path != s.Path && path.Ext(f.Path) == m.Ext && isTarget(named, f.Path)
			}); at >= 0 {
				return files[at].Path
			}
		}
	}
	return ""
}

func hasParts(text, word string) bool {
	for _, part := range strings.FieldsFunc(word, func(c rune) bool { return strings.ContainsRune("*.{=", c) }) {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}
