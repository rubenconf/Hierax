package outline

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"hierax/internal/tree"
)

var Languages = map[string]string{".java": "Java", ".kt": "Kotlin", ".rs": "Rust", ".go": "Go", ".cs": "C#", ".swift": "Swift", ".dart": "Dart",
	".rb": "Ruby", ".scala": "Scala", ".ex": "Elixir", ".exs": "Elixir", ".groovy": "Groovy", ".clj": "Clojure", ".cljs": "Clojure", ".cljc": "Clojure", ".fs": "F#", ".pl": "Perl", ".pm": "Perl", ".lua": "Lua", ".erl": "Erlang"}

type File struct{ Path, Text string }

type span struct{ a, b int }

func (s span) has(i int) bool { return i >= s.a && i < s.b }

type source struct {
	path, ext  string
	code, bare string
	texts      []span
	pair       map[int]int
	blocks     []span
	lines      []int
	types      []*typ
	fns        []*fn
	calls      []call
	imports    map[string]string
	uses       map[string][]string
	also       map[string]string
	flat       string
	asks       []string
	who        map[int]string
	perhaps    []span
	orders     []*order
	forks      []fork
}

func newSource(f File) *source {
	s := &source{path: f.Path, ext: path.Ext(f.Path), pair: map[int]int{}, lines: []int{0}}
	r := &reader{source: s, text: f.Text, clean: []byte(f.Text), hollow: []byte(f.Text)}
	g, is := grammarOf(s.ext)
	if is {
		s.who = map[int]string{}
	}
	r.clear(tree.Read(s.ext, f.Text))
	s.code, s.bare = string(r.clean), string(r.hollow)
	s.match()
	if is {
		r.plain(g)
	} else {
		r.pieces()
	}
	return s
}

func (s *source) match() {
	open := []int{}
	for i := 0; i < len(s.bare); i++ {
		switch c := s.bare[i]; c {
		case '\n':
			s.lines = append(s.lines, i+1)
		case '(', '[', '{':
			open = append(open, i)
		case ')', ']', '}':
			for n := len(open) - 1; n >= 0; n-- {
				if strings.IndexByte("([{", s.bare[open[n]]) == strings.IndexByte(")]}", c) {
					s.pair[open[n]], s.pair[i] = i, open[n]
					if c == '}' {
						s.blocks = append(s.blocks, span{open[n], i})
					}
					open = open[:n]
					break
				}
			}
		}
	}
	sort.Slice(s.blocks, func(i, j int) bool { return s.blocks[i].a < s.blocks[j].a })
}

func word(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (s *source) line(i int) int { return sort.SearchInts(s.lines, i+1) }

func (s *source) site(i int) string { return s.path + ":" + strconv.Itoa(s.line(i)) }

func (s *source) skip(i int) int {
	for i < len(s.bare) && strings.IndexByte(" \t\r\n", s.bare[i]) >= 0 {
		i++
	}
	return i
}

func (s *source) back(i int) int {
	for i >= 0 && strings.IndexByte(" \t\r\n", s.bare[i]) >= 0 {
		i--
	}
	return i
}

func (s *source) at(i int, mark string) bool {
	return i >= 0 && i < len(s.bare) && strings.HasPrefix(s.cut(i, len(s.bare)), mark)
}

func (s *source) closes(i int) int {
	if e, ok := s.pair[i]; ok {
		return e
	}
	if n := strings.IndexByte(s.cut(i, len(s.bare)), '\n'); n >= 0 && s.bare[i] != '{' {
		return i + n
	}
	return len(s.bare)
}

func (s *source) wordBefore(i int) string {
	a := i + 1
	for a > 0 && word(s.bare[a-1]) {
		a--
	}
	return s.cut(a, i+1)
}

func (s *source) textsIn(x span) (r []span) {
	from := sort.Search(len(s.texts), func(i int) bool { return s.texts[i].a >= x.a })
	for _, t := range s.texts[from:] {
		if t.a >= x.b {
			break
		}
		r = append(r, t)
	}
	return r
}

func (s *source) str(x span) string { return s.raw(x.a, x.b) }

func (s *source) inside(i int) int {
	for i--; i >= 0; i-- {
		switch s.bare[i] {
		case ')', ']', '}':
			if o, ok := s.pair[i]; ok {
				i = o
			}
		case '(', '[', '{':
			return i
		}
	}
	return -1
}

func (s *source) around(i int) (r []span) {
	for n := sort.Search(len(s.blocks), func(n int) bool { return s.blocks[n].a >= i }) - 1; n >= 0; n-- {
		if s.blocks[n].has(i) {
			r = append(r, s.blocks[n])
		}
	}
	return r
}

func (s *source) parts(open int) (r []span) {
	end, from := s.closes(open), open+1
	for i := from; i < end; i++ {
		switch s.bare[i] {
		case '(', '[', '{':
			i = min(s.closes(i), end)
		case ',':
			r, from = append(r, span{from, i}), i+1
		}
	}
	if strings.TrimSpace(s.cut(min(from, end), end)) != "" {
		r = append(r, span{from, end})
	}
	return r
}

func (s *source) cut(a, b int) string { return within(s.bare, a, b) }
func (s *source) raw(a, b int) string { return within(s.code, a, b) }

func within(t string, a, b int) string {
	a, b = max(a, 0), min(b, len(t))
	if a >= b {
		return ""
	}
	return t[a:b]
}
