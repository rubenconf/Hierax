package forms

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

type File struct{ Path, Text string }

const eachFolder = "*"

type Form struct {
	Kind    string  `json:"kind"`
	Ext     string  `json:"ext,omitempty"`
	Word    string  `json:"word,omitempty"`
	Arg     int     `json:"arg,omitempty"`
	Key     string  `json:"key,omitempty"`
	As      string  `json:"as,omitempty"`
	Method  Method  `json:"method,omitzero"`
	Gives   []Given `json:"gives,omitempty"`
	Prefix  string  `json:"prefix,omitempty"`
	Covers  string  `json:"covers,omitempty"`
	To      Reach   `json:"to,omitzero"`
	Example string  `json:"example"`

	made bool
}

type Method struct {
	From string `json:"from,omitempty"`
	Arg  int    `json:"arg,omitempty"`
	Key  string `json:"key,omitempty"`
	Word string `json:"word,omitempty"`
}

type Values map[string]string

type Given struct {
	Method string `json:"method,omitempty"`
	If     string `json:"if,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

const (
	Request = "request"
	Group   = "group"
	Under   = "under"
	Mount   = "mount"
	Value   = "value"
	Leave   = "leave"
	Access  = "access"
	Instead = "instead"
)

var (
	verbs      = `get|post|put|patch|delete|head|options`
	aValue     = regexp.MustCompile(`[$#]\{(\w+)\}`)
	oneVerb    = regexp.MustCompile(`(?i)(?:` + verbs + `)`)
	aRequest   = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|ANY) (/\S*)(?: if (\w+))?$`)
	notWords   = regexp.MustCompile(`^(if|for|while|switch|return|catch|function|func|def|fn|class|new|await|const|let|var|import|from|require|include)$`)
	errExample = errors.New("the address is not written there: the example has to be the line where the project declares it, with a part of the address written as text")
)

func Learn(files []File, known []Form, kind, site string, says []string, covers string) ([]Form, error) {
	name, n := Split(site)
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == name })
	if i < 0 {
		return nil, fmt.Errorf("%s is not a file of the code that can be read", name)
	}
	return newSheet(files[i]).learn(files, known, kind, n, says, covers)
}

func (s *sheet) learn(files []File, known []Form, kind string, n int, says []string, covers string) ([]Form, error) {
	if n < 1 || n > len(s.starts) || len(says) == 0 {
		return nil, fmt.Errorf("%s has no line %d, or nothing is said of it", s.Path, n)
	}
	if kind == Group || kind == Under {
		if strings.Contains(says[0], ":/") {
			return nil, fmt.Errorf("%q is not an address: the terminal has changed it. Write it without the first /", says[0])
		}
		says = []string{"/" + strings.Trim(says[0], "/")}
	}
	switch kind {
	case Request:
		return s.request(files, known, n, says)
	case Group:
		return s.group(files, known, n, says[0])
	case Under:
		return s.under(files, known, n, says[0], covers)
	case Access:
		return s.access(known, n, says[0], covers)
	}
	return nil, errors.New("what is learnt has to be request, group, under or access")
}

func (s *sheet) request(files []File, known []Form, n int, says []string) ([]Form, error) {
	var learnt Form
	var above []string
	for _, text := range says {
		m := aRequest.FindStringSubmatch(text)
		if m == nil {
			return nil, fmt.Errorf("%q is not a request: write it whole, as \"GET /orders/{id}\"", text)
		}
		f, before, values, ok := s.example(n, clean(m[2]))
		if !ok || learnt.Word != "" && learnt.Arg != f.Arg {
			return nil, errExample
		}
		f.Method = s.methodIn(n, &f, m[1])
		if f.Method.From != "" {
			m[1] = ""
		}
		f.Gives[0].Method, f.Gives[0].If = m[1], m[3]
		known, above = s.withValues(known, values, n), append(above, before)
		if learnt.Word == "" {
			learnt = f
		} else {
			learnt.Gives = append(learnt.Gives, f.Gives[0])
		}
	}
	shared := inCommon(above)
	for i := range learnt.Gives {
		left, _ := without(above[i], shared)
		learnt.Gives[i].Before = strings.TrimPrefix(left+"/", "/") + learnt.Gives[i].Before
	}
	learnt.Kind = Request
	for _, c := range s.callsTo(n) {
		if root, is := s.insteadIn(known, c); is && root != "" && c.word() == learnt.Word {
			shared = strings.TrimSuffix(shared, root)
		}
	}
	if i, is := s.replaces(known, learnt, n, shared); is {
		return append(slices.Clone(known), i), nil
	}
	return s.placed(files, known, learnt, n, shared)
}

func inCommon(above []string) string {
	shared := above[0]
	for _, a := range above[1:] {
		for shared != "" {
			if _, ok := without(a, shared); ok {
				break
			}
			shared = shared[:strings.LastIndex(shared, "/")]
		}
	}
	return shared
}

func (s *sheet) withValues(known []Form, values Values, n int) []Form {
	for name, v := range values {
		known = slices.DeleteFunc(slices.Clone(known), func(f Form) bool {
			return f.Kind == Value && f.Covers == s.Path && f.Word == name && s.top(f) == s.topOf(n)
		})
		known = append(known, Form{Kind: Value, Word: name, Prefix: v, Covers: s.Path, Example: s.site(n)})
	}
	return known
}

func (s *sheet) values(known []Form, n int) Values {
	v, times := Values{}, map[string]int{}
	for _, f := range known {
		if f.Kind == Value && f.Covers == s.Path {
			times[f.Word]++
		}
	}
	for _, f := range known {
		if f.Kind == Value && f.Covers == s.Path && (times[f.Word] == 1 || s.top(f) == s.topOf(n)) {
			v[f.Word] = f.Prefix
		}
	}
	return v
}

func (s *sheet) top(f Form) int {
	_, n := Split(f.Example)
	return s.topOf(n)
}

func (s *sheet) topOf(n int) int {
	for ; n > 1; n-- {
		if l := s.line(n); l != "" && isLetter(l[0]) {
			return n
		}
	}
	return n
}

func (s *sheet) group(files []File, known []Form, n int, prefix string) ([]Form, error) {
	f, above, _, ok := s.example(n, clean(prefix))
	if !ok {
		if learnt, is := s.blockGroup(files, known, n, prefix); is {
			return learnt, nil
		}
		return nil, errExample
	}
	f.Kind = Group
	return s.placed(files, known, f, n, above)
}

func (s *sheet) placed(files []File, known []Form, f Form, n int, above string) ([]Form, error) {
	known = slices.DeleteFunc(slices.Clone(known), func(o Form) bool {
		return o.Kind == Under && o.Word == f.Word && (o.Covers == s.Path || o.Word != "" && within(s.Path, o.Covers)) || o.Kind == f.Kind && o.Word == f.Word && o.Ext == f.Ext && o.Arg == f.Arg && o.As == f.As
	})
	over := s.prefix(expand(files, known), n)
	left, ok := without(above, over)
	if !ok {
		return nil, fmt.Errorf("what was learnt before says that line is under %q, and this says %q", over, above)
	}
	if left != "" {
		u := Form{Kind: Under, Prefix: left, Covers: s.Path, Example: f.Example}
		if f.Kind == Request {
			u.Word = f.Word
			u.Prefix, u.Covers = byFolder(left, s.Path)
			if u.Covers == s.Path {
				u.Covers = s.ownPlace(known, f)
			}
		}
		known = append(known, u)
	}
	return append(known, f), nil
}

func (s *sheet) ownPlace(known []Form, f Form) string {
	var others []string
	for _, o := range known {
		if o.Kind == Under && o.Word == f.Word {
			others = append(others, o.Covers)
		}
	}
	parts := strings.Split(s.Path, "/")
	for i := 1; i < len(parts) && len(others) > 0; i++ {
		place := strings.Join(parts[:i], "/")
		if !slices.ContainsFunc(others, func(o string) bool { return within(o, place) }) {
			return place
		}
	}
	return s.Path
}

func byFolder(prefix, file string) (string, string) {
	parts := strings.Split(path.Dir(file), "/")
	for i := len(parts) - 1; i > 0; i-- {
		pair := "/" + parts[i-1] + "/" + parts[i]
		if before, after, is := strings.Cut(prefix+"/", pair+"/"); is {
			return strings.TrimSuffix(before+"/"+parts[i-1]+"/"+eachFolder+"/"+after, "/"), strings.Join(parts[:i], "/")
		}
	}
	return prefix, file
}

func (s *sheet) under(files []File, known []Form, n int, prefix, covers string) ([]Form, error) {
	covers = strings.Trim(path.Clean(strings.ReplaceAll(cmp.Or(covers, s.Path), `\`, "/")), "/")
	last := path.Base(clean(prefix))
	line := s.line(n)
	if !strings.Contains(line, last) && !strings.Contains(line, stem(covers)) {
		return nil, fmt.Errorf("neither %q nor %q is written in that line", last, stem(covers))
	}
	known = slices.DeleteFunc(slices.Clone(known), func(o Form) bool { return o.Kind == Under && o.Covers == covers })
	if m, ok := s.mount(expand(files, known), n, prefix, covers); ok {
		known = slices.DeleteFunc(known, func(o Form) bool { return o.Kind == Mount && o.Word == m.Word && o.Ext == m.Ext })
		return append(known, m), nil
	}
	return append(known, Form{Kind: Under, Prefix: clean(prefix), Covers: covers, Example: s.site(n)}), nil
}

func (s *sheet) access(known []Form, n int, word, covers string) ([]Form, error) {
	if len(word) < 3 || !hasWord(s.line(n), word) {
		return nil, fmt.Errorf("%q is not written in that line", word)
	}
	f := Form{Kind: Access, Ext: path.Ext(s.Path), Word: word, Covers: strings.Trim(covers, "/"), Example: s.site(n)}
	known = slices.DeleteFunc(slices.Clone(known), func(o Form) bool { return o.Kind == Access && o.Word == word && o.Covers == f.Covers })
	return append(known, f), nil
}

const wordBefore = 3

func (s *sheet) callsTo(n int) []called {
	r := s.callsIn(n)
	for before := n - 1; before > 0 && before >= n-wordBefore; before-- {
		for _, c := range s.callsIn(before) {
			if c.end >= s.starts[n-1] {
				r = append(r, c)
			}
		}
	}
	return r
}

func Leaving(known []Form, place string) []Form {
	return append(slices.Clone(known), Form{Kind: Leave, Covers: place})
}

func (s *sheet) example(n int, address string) (best Form, above string, known Values, ok bool) {
	length := -1
	for _, c := range s.callsTo(n) {
		for i, a := range c.args {
			for _, l := range literals(a.text, c.bare) {
				if c.from < s.starts[n-1] && !strings.Contains(s.line(n), l.text) {
					continue
				}
				values := valuesIn(l.text, address)
				before, after, fits := around(address, values.in(l.text))
				fit := len(l.text)
				if after == "" {
					fit += longestRecord
				}
				if !fits || fit <= length {
					continue
				}
				at := strings.LastIndex(before, "/")
				best = Form{Ext: path.Ext(s.Path), Word: c.word(), Arg: i, Key: a.key, As: l.as, Gives: []Given{{Before: before[at+1:], After: after}}, Example: s.site(n)}
				above, length, known, ok = strings.TrimSuffix(before[:at+1], "/"), fit, values, true
			}
		}
	}
	return best, above, known, ok
}

func valuesIn(literal, address string) Values {
	names := aValue.FindAllStringSubmatch(literal, -1)
	if len(names) == 0 {
		return nil
	}
	pattern := regexp.QuoteMeta(clean(aValue.ReplaceAllString(literal, "\x00")))
	m := regexp.MustCompile(strings.ReplaceAll(pattern, "\x00", `([\w.-]+)`) + `$`).FindStringSubmatch(address)
	if m == nil {
		return nil
	}
	v := Values{}
	for i, n := range names {
		v[n[1]] = m[i+1]
	}
	return v
}

func (v Values) in(literal string) string {
	return aValue.ReplaceAllStringFunc(literal, func(x string) string {
		if known := v[aValue.FindStringSubmatch(x)[1]]; known != "" {
			return known
		}
		return x
	})
}

func around(address, literal string) (before, after string, ok bool) {
	literal = strings.Trim(clean(literal), "/")
	if literal == "" {
		return strings.TrimSuffix(address, "/") + "/", "", true
	}
	at := strings.LastIndex(address, literal)
	if at < 1 || strings.ContainsAny(address[at-1:at], "{_") || isLetter(address[at-1]) {
		return "", "", false
	}
	after = address[at+len(literal):]
	if after != "" && (isLetter(after[0]) || after[0] == '_') {
		return "", "", false
	}
	return address[:at], after, true
}

func (s *sheet) methodIn(n int, f *Form, method string) Method {
	if method == "ANY" {
		return Method{}
	}
	if star, is := starred(f.Word, method); is {
		f.Word = star
		return Method{From: "word"}
	}
	for _, c := range s.callsTo(n) {
		if c.word() != f.Word {
			continue
		}
		for i, a := range c.args {
			if i != f.Arg && a.isMethod(method) {
				return Method{From: "argument", Arg: i, Key: a.key}
			}
		}
	}
	for _, c := range s.near(n) {
		if c.word() != f.Word && len(c.args) > 0 && slices.Contains(verbsIn(c.args[0].text), method) {
			return Method{From: "call", Word: c.word()}
		}
	}
	return Method{}
}

func stem(p string) string { return strings.TrimSuffix(path.Base(p), path.Ext(p)) }
