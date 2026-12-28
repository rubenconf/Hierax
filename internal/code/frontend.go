package code

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	byName   = regexp.MustCompile(`(^|[^>\w:])route\(\s*['"]([\w.\-]+)['"]`)
	byURL    = []*regexp.Regexp{regexp.MustCompile("\\b(?:url\\(\\s*)[\"'`]([^\"'`]*)"), regexp.MustCompile("\\b(?:href|action)\\s*=\\s*[\"'`]([^\"'`]*)")}
	byJS     = regexp.MustCompile("(?i)(?:\\.(get|post|put|patch|delete)|\\b(fetch))\\(\\s*[\"'`](/[^\"'`\\s]*)[\"'`]([^;\\n]{0,200})")
	byFetch  = regexp.MustCompile("\\bfetch\\(\\s*[\"'`]((?:\\./)?[\\w-][^\"'`\\s:]*)[\"'`]")
	methodJS = regexp.MustCompile(`(?i)\bmethod\s*:\s*['"]([a-z]+)`)
	methodF  = regexp.MustCompile(`(?i)(?:@method\(|method_field\()\s*['"]([a-z]+)`)
	byPost   = regexp.MustCompile(`(?i)\bmethod\s*=\s*['"]?post`)
	variable = regexp.MustCompile(`\{\{.*?\}\}|\{!!.*?!!\}|\$\{[^}]*\}|\{\$[^}]*\}|<\?=?.*?\?>`)
)

type frontFile struct {
	route string
	text  string
}

func (p *project) linkUp(fs []frontFile) {
	names := map[string][]int{}
	for i, r := range p.r.Routes {
		if r.Name != "" {
			names[r.Name] = append(names[r.Name], i)
		}
	}
	put := func(i int, f frontFile, l int) {
		r := &p.r.Routes[i]
		if !slices.ContainsFunc(r.UsedFrom, func(c Quote) bool { return c.Text == f.route }) {
			r.UsedFrom = append(r.UsedFrom, Quote{f.route, f.route + ":" + strconv.Itoa(l+1), false})
		}
	}
	for _, f := range fs {
		ls := strings.Split(f.text, "\n")
		for n, l := range ls {
			for _, m := range allIn(byName, l, "route(") {
				for _, i := range names[m[2]] {
					put(i, f, n)
				}
			}
			for _, m := range append(allIn(byURL[0], l, "url("), allIn(byURL[1], l, "href", "action")...) {
				u := m[1]
				if strings.HasPrefix(m[0], "url(") && !strings.HasPrefix(u, "/") && !strings.Contains(u, ":") {
					u = "/" + u
				}
				if strings.HasPrefix(m[0], "url(") && strings.HasSuffix(u, "/") && len(u) > 1 {
					u += "{{x}}"
				}
				if p.ofLaravel(f.route) && !strings.HasPrefix(u, "/") {
					continue
				}
				method := "GET"
				if strings.Contains(l, "<form") {
					if byPost.MatchString(l) || n+1 < len(ls) && byPost.MatchString(ls[n+1]) {
						method = "POST"
						if x := methodF.FindStringSubmatch(strings.Join(ls[n:min(n+6, len(ls))], "\n")); x != nil {
							method = strings.ToUpper(x[1])
						}
					}
				}
				p.fits(f, u, method, func(i int) { put(i, f, n) })
			}
			for _, m := range allIn(byJS, l, `"/`, `'/`, "`/") {
				method := strings.ToUpper(m[1])
				if m[2] != "" {
					method = "GET"
					method = methodAfter(ls, n, m[0])
				}
				p.fits(f, m[3], method, func(i int) { put(i, f, n) })
			}
			for _, m := range allIn(byFetch, l, "fetch(") {
				p.fits(f, "/"+strings.TrimPrefix(m[1], "./"), methodAfter(ls, n, m[0]), func(i int) { put(i, f, n) })
			}
		}
	}
}

func allIn(r *regexp.Regexp, text string, words ...string) [][]string {
	if !slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) }) {
		return nil
	}
	return r.FindAllStringSubmatch(text, -1)
}

func methodAfter(lines []string, n int, call string) string {
	const options = 4
	_, rest, _ := strings.Cut(strings.Join(lines[n:min(n+options, len(lines))], "\n"), call[:strings.Index(call, "(")+1])
	rest, _, _ = strings.Cut(rest, ";")
	rest, _, _ = strings.Cut(rest, "fetch(")
	if x := methodJS.FindStringSubmatch(rest); x != nil {
		return strings.ToUpper(x[1])
	}
	return "GET"
}

func (p *project) fits(f frontFile, u, method string, put func(int)) {
	u = variable.ReplaceAllString(u, "\x00")
	u, _, _ = strings.Cut(u, "?")
	u, _, _ = strings.Cut(u, "#")
	if u == "" || strings.HasPrefix(u, "//") || strings.Contains(u, ":") || strings.HasPrefix(u, "\x00") {
		return
	}
	if !strings.HasPrefix(u, "/") {
		d := path.Dir(f.route)
		for _, r := range p.r.Routes {
			if r.Action == f.route {
				d = path.Dir(r.Path)
			}
		}
		u = path.Join(d, u)
	}
	us := strings.Split(strings.Trim(u, "/"), "/")
	best, wins := -1, []int{}
	for i, r := range p.r.Routes {
		if strings.HasSuffix(r.Path, "{anything else}") || r.Method != "ANY" && !slices.Contains(strings.Split(r.Method, "|"), method) {
			continue
		}
		rs := strings.Split(strings.Trim(r.Path, "/"), "/")
		if len(rs) > 0 && len(us) == len(rs)-1 && strings.HasSuffix(rs[len(rs)-1], "?}") {
			rs = rs[:len(rs)-1]
		}
		if len(rs) != len(us) {
			continue
		}
		fixed := 0
		for j, x := range rs {
			switch {
			case x == us[j]:
				fixed += 2
			case strings.HasPrefix(x, "{") && strings.Contains(us[j], "\x00"):
				fixed++
			case strings.HasPrefix(x, "{") && us[j] != "":
			default:
				fixed = -1000
			}
		}
		if fixed > best {
			best, wins = fixed, []int{i}
		}
	}
	for _, i := range wins {
		put(i)
	}
}
