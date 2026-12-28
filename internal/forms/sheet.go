package forms

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type sheet struct {
	File
	starts []int
	found  map[int][]called
}

type stretch struct{ text, key string }

type called struct {
	from, end int
	receiver  string
	name      string
	mark      string
	args      []stretch
	bare      bool
	isRecord  bool
}

type literal struct{ text, as string }

var (
	isCall    = regexp.MustCompile(`([@\[#]*)((?:[\w$]+(?:\(\))?(?:\.|->|::|\?\.))*)([A-Za-z_$][\w$]*!?)(?:<[\w., ]*>)?(\(|[ \t]*:?[ \t]+(?:["'` + "`" + `:/]|[A-Za-z_/]))`)
	isComment = regexp.MustCompile(`^\s*(//|/\*|\*|#(\s|$)|--|;|<!--)`)
	isNote    = regexp.MustCompile(`^\s*(@|\[|#\[)`)
	aText     = regexp.MustCompile("^(?:[\"']?[\\w-]+[\"']?\\s*(?:=|:|=>)\\s*)?[a-zA-Z@$&]{0,2}(?:\"([^\"\\n]*)\"|'([^'\\n]*)'|`([^`\\n]*)`)(?:\\.\\w+(?:\\(\\))?)?$")
	aKey      = regexp.MustCompile(`^["']?(\w+)["']?\s*(?:=|:|=>)\s*[^=:>\s]`)
	aSymbol   = regexp.MustCompile(`^:(\w+)$`)
	aBare     = regexp.MustCompile(`^([\w./{}$:*-]+)`)
	params    = regexp.MustCompile(`\(\?P?<(\w+)>(?:[^()]|\([^()]*\))*\)|<(?:\w+:)?(\w+)>|\[+(?:\.\.\.)?(\w+)\]+|\$?\{(\w+)[^}]*\}|(^|/):(\w+)(?:\([^)]*\))?\??|(^|/)\*(\w+)`)
	ofMethod  = regexp.MustCompile(`(?i)^(https?|requests?|methods?|verbs?|types?|self)$`)
	apart     = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+`)
)

func Split(site string) (file string, line int) {
	at := strings.LastIndex(site, ":")
	if at < 0 {
		return site, 0
	}
	line, _ = strconv.Atoi(site[at+1:])
	return path.Clean(strings.ReplaceAll(site[:at], `\`, "/")), line
}

func newSheet(f File) *sheet {
	f.Text = strings.ReplaceAll(f.Text, "\r", " ")
	s := &sheet{File: f, starts: []int{0}, found: map[int][]called{}}
	for i := range len(f.Text) {
		if f.Text[i] == '\n' {
			s.starts = append(s.starts, i+1)
		}
	}
	return s
}

func (s *sheet) line(n int) string {
	if n < 1 || n > len(s.starts) {
		return ""
	}
	end := len(s.Text)
	if n < len(s.starts) {
		end = s.starts[n] - 1
	}
	return s.Text[s.starts[n-1]:end]
}

func (s *sheet) lineAt(i int) int {
	return sort.Search(len(s.starts), func(n int) bool { return s.starts[n] > i })
}

func (s *sheet) site(n int) string { return fmt.Sprintf("%s:%d", s.Path, n) }

func (s *sheet) callsIn(n int) []called {
	if r, is := s.found[n]; is {
		return slices.Clip(r)
	}
	var r []called
	if line := s.line(n); !isComment.MatchString(line) {
		r = append(s.calls(s.starts[n-1], s.starts[n-1]+len(line)), s.recordsIn(n)...)
	}
	s.found[n] = r
	return slices.Clip(r)
}

func (s *sheet) calls(from, to int) (r []called) {
	for from < to {
		m := isCall.FindStringSubmatchIndex(s.Text[from:to])
		if m == nil {
			return r
		}
		for i := range m {
			m[i] += from
		}
		c := called{from: m[2], receiver: s.Text[m[4]:m[5]], name: s.Text[m[6]:m[7]], mark: s.Text[m[2]:m[3]]}
		if from = m[7]; m[4] > 0 && isLetter(s.Text[m[4]-1]) || notWords.MatchString(c.name) {
			continue
		}
		if m[4] > 0 && s.Text[m[4]-1] == '.' {
			c.receiver = "." + c.receiver
		}
		if s.Text[m[8]] == '(' {
			c.args, c.end = s.args(m[8]+1, false)
		} else {
			c.bare = strings.TrimSpace(s.Text[m[1]-1:m[1]]) != "" && !strings.ContainsAny(s.Text[m[1]-1:m[1]], "\"'`:")
			c.args, c.end = s.args(m[1]-1, true)
		}
		r = append(r, c)
	}
	return r
}

func (s *sheet) args(i int, isLine bool) (r []stretch, end int) {
	depth, start := 0, i
	add := func(to int) {
		if t := strings.TrimSpace(s.Text[start:to]); t != "" {
			r = append(r, stretch{t, keyOf(t)})
		}
		start = to + 1
	}
	for ; i < len(s.Text) && i-start < 4000; i++ {
		switch c := s.Text[i]; {
		case c == '"' || c == '\'' || c == '`':
			i = s.closes(i)
		case c == '(' || c == '[' || c == '{':
			depth++
		case (c == ')' || c == ']' || c == '}') && depth > 0:
			depth--
		case c == ')' || c == ']' || c == '}' || depth == 0 && isLine && c == '\n' && !strings.HasSuffix(strings.TrimRight(s.Text[:i], " \t"), ","):
			add(i)
			return r, i
		case c == ',' && depth == 0:
			add(i)
		case isLine && depth == 0 && strings.HasPrefix(s.Text[i:], " do"):
			add(i)
			return r, i
		}
	}
	add(min(i, len(s.Text)))
	return r, min(i, len(s.Text))
}

func (s *sheet) closes(i int) int {
	q := s.Text[i]
	for j := i + 1; j < len(s.Text) && j-i < 2000; j++ {
		switch {
		case s.Text[j] == '\\':
			j++
		case s.Text[j] == q:
			return j
		case s.Text[j] == '\n' && q != '`':
			return i
		}
	}
	return i
}

func keyOf(arg string) string {
	if m := aKey.FindStringSubmatch(arg); m != nil {
		return m[1]
	}
	return ""
}

func (c called) at(i int, key string) int {
	if key == "" {
		return i
	}
	return slices.IndexFunc(c.args, func(a stretch) bool { return a.key == key })
}

func (c called) word() string {
	name := c.name
	if whole, is := starred(name, strings.ToUpper(name)); is && whole == "*" && c.receiver != "" {
		of := strings.TrimRight(c.receiver, ".->:?()")
		return of[strings.LastIndexAny(of, ".>:")+1:] + "." + name
	}
	return c.mark + name
}

func starred(word, method string) (string, bool) {
	for _, m := range apart.FindAllStringIndex(word, -1) {
		if strings.EqualFold(word[m[0]:m[1]], method) && oneVerb.FindString(word[m[0]:m[1]]) == word[m[0]:m[1]] {
			return word[:m[0]] + "*" + word[m[1]:], true
		}
	}
	return word, false
}

func verbIn(word, form string) (string, bool) {
	before, after, has := strings.Cut(form, "*")
	if !has {
		return "", word == form
	}
	if len(word) < len(before)+len(after) || !strings.HasPrefix(word, before) || !strings.HasSuffix(word, after) {
		return "", false
	}
	verb := word[len(before) : len(word)-len(after)]
	switch {
	case oneVerb.FindString(verb) == verb && verb != "":
		return strings.ToUpper(verb), true
	case strings.EqualFold(verb, "any") || strings.EqualFold(verb, "all"):
		return "ANY", true
	}
	return "", false
}

func verbsIn(text string) (r []string) {
	for _, w := range apart.FindAllString(text, -1) {
		if v := strings.ToUpper(w); oneVerb.FindString(v) == v && !slices.Contains(r, v) {
			r = append(r, v)
		}
	}
	return r
}

func (a stretch) isMethod(method string) bool {
	text := a.text[strings.Index(a.text, a.key)+len(a.key):]
	return slices.Contains(verbsIn(a.text), method) && !slices.ContainsFunc(apart.FindAllString(text, -1), func(w string) bool {
		return !ofMethod.MatchString(w) && len(verbsIn(w)) == 0
	})
}

func literals(text string, bare bool) (r []literal) {
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		inside, _ := (&sheet{File: File{Text: text[1:len(text)-1] + ")"}}).args(0, false)
		for _, x := range inside {
			r = append(r, literals(x.text, false)...)
		}
		return r
	}
	if m := aText.FindStringSubmatch(text); m != nil {
		if text = m[1] + m[2] + m[3]; !plausible.MatchString(clean(text)) {
			return nil
		}
		return []literal{{text, "text"}}
	}
	if m := aSymbol.FindStringSubmatch(text); m != nil {
		return []literal{{m[1], "symbol"}}
	}
	if m := aBare.FindString(text); bare && m != "" {
		return []literal{{strings.TrimSuffix(m, ":"), "bare"}}
	}
	return nil
}

var plausible = regexp.MustCompile(`^(/|[^\s"'=,;]*\w[^\s"'=,;]*)?$`)

func clean(address string) string {
	address = strings.TrimSuffix(strings.TrimPrefix(address, "^"), "$")
	return params.ReplaceAllStringFunc(address, func(x string) string {
		m := params.FindStringSubmatch(x)
		return m[5] + m[7] + "{" + m[1] + m[2] + m[3] + m[4] + m[6] + m[8] + "}"
	})
}

func isLetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

func hasWord(text, word string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(word)
		if !(i > 0 && isLetter(text[i-1]) && isLetter(word[0])) && !(end < len(text) && isLetter(text[end]) && isLetter(word[len(word)-1])) {
			return true
		}
		from = i + 1
	}
}
