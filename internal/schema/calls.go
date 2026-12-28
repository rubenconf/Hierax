package schema

import (
	"path"
	"regexp"
	"strings"
)

var returns = map[string]*regexp.Regexp{
	".java": regexp.MustCompile(`(?m)^\s*(?:@\w+\s+)*(?:(?:public|protected|private|static|final|default)\s+)*(?P<type>[A-Z][\w.]*(?:<[^;(){}=]*>)?(?:\[\])?)\s+(?P<name>\w+)\s*\(`),
	".cs":   regexp.MustCompile(`(?m)^\s*(?:(?:public|protected|private|internal|static|async|override|virtual)\s+)*(?P<type>[A-Z][\w.]*(?:<[^;(){}=]*>)?(?:\[\])?\??)\s+(?P<name>\w+)\s*\(`),
	".kt":   regexp.MustCompile(`\bfun\s+(?P<name>\w+)\s*\([^{=]*?\)\s*:\s*(?P<type>[\w.]+(?:<[^{=]*>)?\??)`),
	".ts":   regexp.MustCompile(`\b(?P<name>\w+)\s*(?:=\s*async\s*)?\([^{}()]*\)\s*:\s*(?P<type>[\w.]+(?:<[^{}()=]*>)?(?:\[\])?)\s*(?:=>\s*)?\{`),
	".go":   regexp.MustCompile(`(?m)^func\s+(?:\(\s*\w*\s*\*?(?P<of>\w+)(?:\[[^\]]*\])?\s*\)\s*)?(?P<name>\w+)\([^)]*\)\s*\(?\s*(?P<type>[\w.*\[\]]+)`),
	".rs":   regexp.MustCompile(`\bfn\s+(?P<name>\w+)[^{;]*?\)\s*->\s*(?P<type>[^{;]+?)\s*(?:where\b[^{]*)?\{`),
	".py":   regexp.MustCompile(`\bdef\s+(?P<name>\w+)\([^:]*?(?:\n[^)]*)?\)\s*->\s*(?P<type>[\w.\[\], |]+)\s*:`),
}

type answer struct{ owner, typ, file string }

func (s *shapes) functions(f file) {
	ext := path.Ext(f.path)
	if ext == ".tsx" {
		ext = ".ts"
	}
	find := returns[ext]
	if find == nil {
		return
	}
	for _, m := range find.FindAllStringSubmatchIndex(f.text, -1) {
		part := func(name string) string {
			if i := find.SubexpIndex(name); i >= 0 && m[2*i] >= 0 {
				return f.text[m[2*i]:m[2*i+1]]
			}
			return ""
		}
		a := answer{owner: part("of"), typ: part("type"), file: f.path}
		if a.typ == "return" || a.typ == "error" || a.typ == "new" {
			continue
		}
		if a.owner == "" {
			a.owner = strings.NewReplacer(".", "", "-", "", "_", "").Replace(strings.TrimSuffix(path.Base(f.path), path.Ext(f.path)))
		}
		s.answers[part("name")] = append(s.answers[part("name")], a)
	}
}

var aCall = regexp.MustCompile(`(?:(\w+)\s*(?:\(\s*\))?\s*(?:\??\.|::|->)\s*)?(\w+)\s*(?:::<[^>]*>)?\(`)

func (s *shapes) called(v string, f *function, deep int) Shape {
	var who, what string
	for at := 0; at < len(v); {
		m := aCall.FindStringSubmatchIndex(v[at:])
		if m == nil || strings.ContainsAny(v[at:at+m[0]], ",;{}") {
			break
		}
		if name := v[at+m[4] : at+m[5]]; s.answers[name] != nil {
			who, what = "", name
			if m[2] >= 0 {
				who = v[at+m[2] : at+m[3]]
			}
		}
		_, end := inside(v, at+m[1]-1)
		at = max(end, at+m[1])
	}
	all := s.answers[what]
	if len(all) == 0 {
		return Shape{}
	}
	same := true
	for _, a := range all {
		same = same && a.typ == all[0].typ
	}
	if same {
		return s.of(all[0].typ, all[0].file, true, deep, nil)
	}
	if t := f.typeOf(who); t != "" {
		who = last(t)
	} else if m := regexp.MustCompile(`\b` + regexp.QuoteMeta(who) + `\s*:?=\s*&?(?:New)?(\w+)\s*[({]`).FindStringSubmatch(f.body); who != "" && m != nil {
		who = m[1]
	}
	for _, a := range all {
		if strings.EqualFold(a.owner, who) || strings.EqualFold(a.owner, who+"Impl") {
			return s.of(a.typ, a.file, true, deep, nil)
		}
	}
	return Shape{}
}
