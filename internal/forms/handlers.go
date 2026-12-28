package forms

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var defines = regexp.MustCompile(`(?m)^[ \t]*(?:(?:export|default|public|private|protected|static|async|final|override|abstract|pub|suspend)\s+)*(?:(?:func(?:\s*\([^)\n]*\))?|function\*?|def|defp|fn|fun|sub)\s+([A-Za-z_]\w*)|(?:const\s+|let\s+|var\s+)?(?:[\w$]+\.)*([A-Za-z_]\w*)\s*=\s*(?:async\s*)?(?:function\b|\([^()\n]*\)\s*=>))`)

func handled(files []File, routes []Route) {
	exts, wanted := map[string]bool{}, map[string][]string{}
	for _, r := range routes {
		file, _ := Split(r.Site)
		exts[path.Ext(file)] = true
		for _, n := range r.Names {
			wanted[n] = nil
		}
	}
	for _, f := range files {
		if !exts[path.Ext(f.Path)] {
			continue
		}
		s := newSheet(f)
		for _, m := range defines.FindAllStringSubmatchIndex(s.Text, -1) {
			at := max(m[2], m[4])
			name := s.Text[at:max(m[3], m[5])]
			if sites, is := wanted[name]; is && len(sites) < 2 {
				wanted[name] = append(sites, s.site(s.lineAt(at)))
			}
		}
	}
	for i := range routes {
		r := &routes[i]
		if at := slices.IndexFunc(r.Names, func(n string) bool { return len(wanted[n]) == 1 }); at >= 0 {
			r.Handler, r.HandlerSite = r.Names[at], wanted[r.Names[at]][0]
		}
	}
}

type Suspect struct {
	Word, Site, Line string
	Times            int
}

const oftenEnough = 3

func Suspects(files []File, known func(file string, line int) bool) (r []Suspect) {
	words := map[string]*Suspect{}
	for _, f := range files {
		if !strings.Contains(f.Text, `"/`) && !strings.Contains(f.Text, `'/`) {
			continue
		}
		s := newSheet(f)
		for n := 1; n <= len(s.starts); n++ {
			if line := s.line(n); !strings.Contains(line, `"/`) && !strings.Contains(line, `'/`) {
				continue
			}
			for _, c := range s.callsIn(n) {
				if !takesAddress(c) || c.isRecord && !c.saysVerb() || known(f.Path, n) {
					continue
				}
				k := path.Ext(f.Path) + " " + c.word()
				if words[k] == nil {
					words[k] = &Suspect{Word: c.word(), Site: s.site(n), Line: strings.TrimSpace(s.line(n))}
				}
				words[k].Times++
			}
		}
	}
	for _, x := range words {
		if x.Times >= oftenEnough {
			r = append(r, *x)
		}
	}
	slices.SortFunc(r, func(a, b Suspect) int {
		if a.Times != b.Times {
			return b.Times - a.Times
		}
		return strings.Compare(a.Site, b.Site)
	})
	return r
}

func takesAddress(c called) bool {
	return slices.ContainsFunc(c.args, func(a stretch) bool {
		return slices.ContainsFunc(literals(a.text, false), func(l literal) bool { return l.as == "text" && len(l.text) > 1 && isAddress.MatchString(l.text) })
	})
}

var isAddress = regexp.MustCompile(`^/[\w:{<\[(*-][^\s.]*$`)
