package docs

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/network"
	"hierax/internal/scripts"
)

type Use struct {
	Sheet
	Error string `json:"error"`
	Used  []int  `json:"used"`
	Lost  []int  `json:"lost"`
}

const (
	NotSaid = -1
	NotIn   = -2
)

var (
	isGap     = regexp.MustCompile(`[{$:<*]|%[sdv]`)
	isVersion = regexp.MustCompile(`^v\d+\w*$`)
	notWord   = regexp.MustCompile(`[^a-z0-9]`)
	verbs     = map[string]struct {
		method string
		one    bool
	}{
		"create": {"POST", false}, "list": {"GET", false}, "retrieve": {"GET", true}, "get": {"GET", true},
		"update": {"POST PATCH PUT", true}, "delete": {"DELETE", true}, "del": {"DELETE", true}, "remove": {"DELETE", true}, "cancel": {"DELETE", true},
	}
)

func (s *Sheet) Compare(asks []network.Ask) *Use {
	u := &Use{Sheet: *s, Used: []int{}, Lost: []int{}}
	for i, a := range asks {
		at := s.find(a)
		if at == NotIn {
			u.Lost = append(u.Lost, i)
		}
		u.Used = append(u.Used, at)
	}
	return u
}

func (s *Sheet) find(a network.Ask) int {
	if !strings.HasPrefix(a.Path, "/") {
		return s.byName(a)
	}
	asked := partsOf(a.Path)
	best, gaps, some := NotIn, 0, 0
	for i, e := range s.Endpoints {
		n, same := match(asked, partsOf(s.base+e.Path))
		if !same {
			n, same = match(asked, partsOf(e.Path))
		}
		if !same {
			continue
		}
		some++
		if a.Method != "" && a.Method != e.Method {
			continue
		}
		if best < 0 || n < gaps {
			best, gaps = i, n
		}
	}
	unclear := a.Method == "" && some > 1 || len(asked) == 0 || slices.ContainsFunc(asked[:1], isGap.MatchString)
	if best == NotIn && some > 0 && a.Method == "" || unclear {
		return NotSaid
	}
	return best
}

func partsOf(path string) []string {
	path, _, _ = strings.Cut(path, "?")
	return strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
}

func match(asked, told []string) (gaps int, same bool) {
	if len(asked) != len(told) {
		return 0, false
	}
	for i, x := range asked {
		switch {
		case isGap.MatchString(told[i]):
			if !isGap.MatchString(x) {
				gaps++
			}
		case isGap.MatchString(x):
			gaps += 3
		case !strings.EqualFold(x, told[i]):
			return 0, false
		}
	}
	return gaps, true
}

func (s *Sheet) byName(a network.Ask) int {
	if i := slices.IndexFunc(s.Endpoints, func(e Endpoint) bool { return e.Method == a.Method && e.Path == a.Path }); i >= 0 {
		return i
	}
	if a.Method == scripts.Tool {
		return NotIn
	}
	words := strings.Split(a.Path, ".")
	last := words[len(words)-1]
	if v, known := verbs[last]; known && len(words) > 1 {
		if i := s.named(strings.Join(words[:len(words)-1], ""), v.method, v.one); i >= 0 {
			return i
		}
	}
	if len(words) < 2 {
		return NotSaid
	}
	return max(s.named(strings.Join(words, ""), "POST", false), NotSaid)
}

func (s *Sheet) named(name, method string, one bool) int {
	return slices.IndexFunc(s.Endpoints, func(e Endpoint) bool {
		parts := partsOf(e.Path)
		endsInOne := len(parts) > 0 && isGap.MatchString(parts[len(parts)-1])
		parts = slices.DeleteFunc(parts, func(p string) bool { return isGap.MatchString(p) || isVersion.MatchString(p) })
		return endsInOne == one && strings.Contains(method, e.Method) && plain(strings.Join(parts, "")) == plain(name)
	})
}

func plain(name string) string { return notWord.ReplaceAllString(strings.ToLower(name), "") }

func (u *Use) Rest() []Endpoint {
	var r []Endpoint
	for i, e := range u.Endpoints {
		if !slices.Contains(u.Used, i) {
			r = append(r, e)
		}
	}
	slices.SortStableFunc(r, func(a, b Endpoint) int { return cmp.Compare(a.Path, b.Path) })
	return r
}

func (u *Use) How(i int) *Endpoint {
	if i >= len(u.Used) || u.Used[i] < 0 {
		return nil
	}
	return &u.Endpoints[u.Used[i]]
}
