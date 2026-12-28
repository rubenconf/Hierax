package calls

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"hierax/internal/secret"
)

var (
	mark      = regexp.MustCompile(`^\s*(///?!?<?|/\*\*?|\*/|\*)\s?|\s*\*/\s*$`)
	separator = regexp.MustCompile(`^[\s=\-*/#~]*$`)
)

func comment(ls []string, line int) string {
	r, documents := []string{}, false
	for i := line - 2; i >= 0 && i < len(ls); i-- {
		t := strings.TrimSpace(ls[i])
		if strings.HasPrefix(t, "template") || strings.HasPrefix(t, "[[") {
			continue
		}
		if !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "*") && !strings.HasPrefix(t, "/*") {
			break
		}
		if documents && !strings.HasPrefix(t, "///") {
			break
		}
		documents = strings.HasPrefix(t, "///")
		if t = mark.ReplaceAllString(t, ""); !separator.MatchString(t) {
			r = append([]string{secret.Mask(strings.TrimSpace(t))}, r...)
		}
	}
	return strings.Join(r, " ")
}

func (l *reader) annotate(p *Program, files []File) {
	lines := map[string][]string{}
	for _, a := range files {
		lines[a.Path] = strings.Split(a.Text, "\n")
	}
	above := func(site string) string {
		file, n, _ := strings.Cut(site, ":")
		line, _ := strconv.Atoi(n)
		return comment(lines[file], line)
	}
	p.Comments = map[string]string{}
	for cls, site := range p.Sites {
		if c := above(site); c != "" {
			p.Comments[cls] = c
		}
	}
	inside, loose := map[*Class]map[string]string{}, map[*Class]map[string]string{}
	for _, f := range l.allOf {
		says := inside
		if len(f.code) > 0 && !strings.HasPrefix(f.Site, fileOf(f.cls)+":") {
			says = loose
		}
		if c := above(f.Site); c != "" {
			if says[f.cls] == nil {
				says[f.cls] = map[string]string{}
			}
			says[f.cls][f.Name] = c
		}
	}
	for _, f := range p.Functions {
		f.Says = cmp.Or(l.inherited(inside, f.cls, f.Name, 0), loose[f.cls][f.Name])
	}
}

func fileOf(c *Class) string {
	if c == nil {
		return ""
	}
	file, _, _ := strings.Cut(c.Site, ":")
	return file
}

func (l *reader) inherited(says map[*Class]map[string]string, c *Class, name string, level int) string {
	if d := says[c][name]; d != "" || c == nil || level > 4 {
		return d
	}
	for _, p := range c.parents {
		if k := l.route(p, c).cls; k != nil {
			if d := l.inherited(says, k, name, level+1); d != "" {
				return d
			}
		}
	}
	return ""
}
