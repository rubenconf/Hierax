package forms

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var opensBlock = regexp.MustCompile(`^\s*["']?(\w+)["']?\s*(?:=>|:|=)\s*[\[{]\s*$`)

func (s *sheet) blockGroup(files []File, known []Form, n int, prefix string) ([]Form, bool) {
	m := opensBlock.FindStringSubmatch(s.line(n))
	if m == nil {
		return nil, false
	}
	f := Form{Kind: Group, Ext: path.Ext(s.Path), Word: m[1], As: "block", Example: s.site(n)}
	known = slices.DeleteFunc(slices.Clone(known), func(o Form) bool {
		return o.Kind == Group && o.As == "block" && o.Word == f.Word && o.Ext == f.Ext
	})
	left, ok := without(prefix, s.prefix(expand(files, known), n))
	if !ok {
		return nil, false
	}
	f.Prefix, f.Covers = byFolder(left, s.Path)
	if f.Covers == s.Path {
		f.Covers = ""
	}
	return append(known, f), true
}

func (s *sheet) blockCovers(forms []Form) (r []cover) {
	for _, f := range forms {
		if f.Kind != Group || f.As != "block" || f.Ext != path.Ext(s.Path) || f.Covers != "" && !within(s.Path, f.Covers) {
			continue
		}
		for n := 1; n <= len(s.starts); n++ {
			if m := opensBlock.FindStringSubmatch(s.line(n)); m != nil && m[1] == f.Word {
				from, to := s.block(n)
				r = append(r, cover{from: from, to: to, prefix: s.inFolder(f), line: n})
			}
		}
	}
	return r
}

func (s *sheet) inFolder(f Form) string {
	folder, _, _ := strings.Cut(strings.TrimPrefix(s.Path, f.Covers+"/"), "/")
	return strings.Replace(f.Prefix, "/"+eachFolder, "/"+folder, 1)
}

func (s *sheet) insteadIn(known []Form, c called) (root string, is bool) {
	for _, f := range known {
		if f.Kind == Instead && f.Ext == path.Ext(s.Path) {
			if i := c.at(-1, f.Key); i >= 0 {
				if l := literals(c.args[i].text, false); len(l) == 1 && l[0].as == "text" {
					return strings.TrimSuffix(l[0].text, "/"), true
				}
			}
		}
	}
	return "", false
}

func (s *sheet) replaces(known []Form, f Form, n int, above string) (Form, bool) {
	for _, c := range s.callsTo(n) {
		if _, is := verbIn(c.word(), f.Word); !is {
			continue
		}
		over := s.over(known, s.covers(known), n, f.Word)
		for _, a := range c.args {
			l := literals(a.text, false)
			if a.key == "" || a.key == f.Key || len(l) != 1 || l[0].as != "text" || !strings.HasPrefix(l[0].text, "/") {
				continue
			}
			if base, is := strings.CutSuffix(above, strings.TrimSuffix(l[0].text, "/")); is && (over == base || s.withoutFolder(over) == base) {
				return Form{Kind: Instead, Ext: f.Ext, Key: a.key, Example: s.site(n)}, true
			}
		}
	}
	return Form{}, false
}

func (s *sheet) withoutFolder(prefix string) string {
	pattern, _ := byFolder(prefix, s.Path)
	at := strings.Index(pattern, "/"+eachFolder)
	if at < 0 {
		return prefix
	}
	return prefix[:strings.LastIndex(pattern[:at], "/")]
}
