package rules

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type who int

const (
	someone who = iota
	signedIn
	anyone
)

type collection struct {
	of, rows, site string
	deep           bool
	lets           [4]who
}

type collections map[string]*collection

var (
	remarks    = regexp.MustCompile(`"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|//[^\n]*|(?s:/\*.*?\*/)`)
	service    = regexp.MustCompile(`^service\s+([\w.]+)\s*\{`)
	match      = regexp.MustCompile(`^match\s+(/\S*)\s*\{`)
	function   = regexp.MustCompile(`(?s)^function\s+(\w+)\s*\(([^)]*)\)\s*\{\s*(?:return\s+)?(.*?);?\s*\}`)
	allow      = regexp.MustCompile(`^allow\s+(\w+(?:\s*,\s*\w+)*)\s*(:\s*if\b)?`)
	endOfAllow = regexp.MustCompile(`;|\n\s*(?:allow\b|match\b|function\b|\})`)
	inName     = regexp.MustCompile(`^\w$`)
	callOf     = regexp.MustCompile(`^(\w+)\(\)$`)
	hasAccount = regexp.MustCompile(`^(?:(?:request\.)?auth(?:\.uid)?!=null|null!=(?:request\.)?auth(?:\.uid)?)$`)
	noAccount  = regexp.MustCompile(`^(?:request\.)?auth(?:\.uid)?==null$`)
	untilDate  = regexp.MustCompile(`^request\.time<timestamp\.date\((\d+),(\d+),(\d+)\)$`)
	untilStamp = regexp.MustCompile(`^now<(\d+)$`)
)

var verbsOf = map[string][]int{"read": {0}, "list": {0}, "write": {1, 2, 3}, "create": {1}, "update": {2}, "delete": {3}}

func (c collections) rules(name, text string) {
	text = remarks.ReplaceAllStringFunc(text, func(s string) string {
		if s[0] != '/' {
			return s
		}
		return strings.Repeat("\n", strings.Count(s, "\n"))
	})
	functions := map[string]string{}
	each(text, function, func(m []string) {
		if old, twice := functions[m[1]]; m[2] == "" && (!twice || old == m[3]) {
			functions[m[1]] = m[3]
		} else {
			functions[m[1]] = ""
		}
	})
	of, rows := "", ""
	var open []string
	for i := 0; i < len(text); i++ {
		s := text[i:]
		if i > 0 && inName.MatchString(text[i-1:i]) {
			continue
		}
		if m := service.FindStringSubmatch(s); m != nil {
			of, rows = "Firestore", "documents"
			if m[1] == "firebase.storage" {
				of, rows = "Storage", "files"
			}
			open = append(open, "")
			i += len(m[0]) - 1
		} else if m := match.FindStringSubmatch(s); m != nil {
			open = append(open, m[1])
			i += len(m[0]) - 1
		} else if m := function.FindString(s); m != "" {
			i += len(m) - 1
		} else if m := allow.FindStringSubmatch(s); m != nil && of != "" {
			condition, rest := "true", s[len(m[0]):]
			if end := endOfAllow.FindStringIndex(rest); m[2] != "" {
				if end == nil {
					return
				}
				condition = rest[:end[0]]
				i += end[0]
			}
			i += len(m[0]) - 1
			x := c.at(strings.Join(open, ""), of, rows)
			x.let(strings.Split(m[1], ","), lets(condition, functions, 5), fmt.Sprintf("%s:%d", name, 1+strings.Count(text[:len(text)-len(s)], "\n")))
		} else if s[0] == '{' {
			open = append(open, "")
		} else if s[0] == '}' && len(open) > 0 {
			open = open[:len(open)-1]
		}
	}
}

func each(text string, what *regexp.Regexp, do func([]string)) {
	for i := range text {
		if i == 0 || !inName.MatchString(text[i-1:i]) {
			if m := what.FindStringSubmatch(text[i:]); m != nil {
				do(m)
			}
		}
	}
}

func (c collections) at(path, of, rows string) *collection {
	path = strings.TrimPrefix(path, "/databases/{database}/documents")
	path = regexp.MustCompile(`^/b/[^/]+/o`).ReplaceAllString(path, "")
	var names []string
	for _, s := range strings.Split(path, "/") {
		if s != "" && s[0] != '{' && s[0] != '$' {
			names = append(names, s)
		}
	}
	name := strings.Join(names, "/")
	if of != "Firestore" || name == "" {
		name = strings.TrimSuffix(of+"/"+name, "/")
	}
	if c[name] == nil {
		c[name] = &collection{of: of, rows: rows}
	}
	c[name].deep = c[name].deep || strings.Contains(path, "=**}") || of == "Realtime Database"
	return c[name]
}

func (x *collection) let(words []string, w who, site string) {
	if x.site == "" || w > slices.Max(x.lets[:]) {
		x.site = site
	}
	for _, word := range words {
		for _, v := range verbsOf[strings.TrimSpace(word)] {
			x.lets[v] = max(x.lets[v], w)
		}
	}
}

func lets(condition string, functions map[string]string, deep int) who {
	s := strings.Join(strings.Fields(condition), "")
	for len(s) > 1 && s[0] == '(' && closes(s) == len(s)-1 {
		s = s[1 : len(s)-1]
	}
	if parts := split(s, "||"); len(parts) > 1 {
		w := someone
		for _, p := range parts {
			w = max(w, lets(p, functions, deep))
		}
		return w
	}
	if parts := split(s, "&&"); len(parts) > 1 {
		w := anyone
		for _, p := range parts {
			w = min(w, lets(p, functions, deep))
		}
		return w
	}
	if m := callOf.FindStringSubmatch(s); m != nil && deep > 0 {
		return lets(functions[m[1]], functions, deep-1)
	}
	if m := untilDate.FindStringSubmatch(s); m != nil {
		var n [3]int
		for i := range n {
			n[i], _ = strconv.Atoi(m[i+1])
		}
		return before(time.Date(n[0], time.Month(n[1]), n[2], 0, 0, 0, 0, time.UTC))
	}
	if m := untilStamp.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return before(time.UnixMilli(n))
	}
	switch {
	case s == "true", noAccount.MatchString(s):
		return anyone
	case hasAccount.MatchString(s):
		return signedIn
	}
	return someone
}

func before(t time.Time) who {
	if time.Now().Before(t) {
		return anyone
	}
	return someone
}

func closes(s string) int {
	n := 0
	for i := range s {
		if s[i] == '(' {
			n++
		} else if s[i] == ')' {
			if n--; n == 0 {
				return i
			}
		}
	}
	return -1
}

func split(s, sign string) (r []string) {
	n, from := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '(' || s[i] == '[':
			n++
		case s[i] == ')' || s[i] == ']':
			n--
		case n == 0 && strings.HasPrefix(s[i:], sign):
			r = append(r, s[from:i])
			from = i + len(sign)
			i = from - 1
		}
	}
	return append(r, s[from:])
}

func (c collections) realtime(name, text string) {
	text = remarks.ReplaceAllStringFunc(text, func(s string) string {
		if s[0] != '/' {
			return s
		}
		return strings.Repeat("\n", strings.Count(s, "\n"))
	})
	d := json.NewDecoder(strings.NewReader(text))
	var walk func(path string) bool
	walk = func(path string) bool {
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return false
			}
			line := 1 + strings.Count(text[:d.InputOffset()], "\n")
			value, err := d.Token()
			if err != nil {
				return false
			}
			k, _ := key.(string)
			if value == json.Delim('{') {
				if !walk(path + "/" + k) {
					return false
				}
			} else if value == json.Delim('[') {
				for d.More() {
					d.Token()
				}
				d.Token()
			} else if k == ".read" || k == ".write" {
				c.at(strings.TrimPrefix(path, "/rules"), "Realtime Database", "rows").let([]string{k[1:]}, lets(fmt.Sprint(value), nil, 0), fmt.Sprintf("%s:%d", name, line))
			}
		}
		_, err := d.Token()
		return err == nil
	}
	if t, err := d.Token(); err == nil && t == json.Delim('{') {
		walk("")
	}
}

func (c collections) result() (r []Table) {
	for name, x := range c {
		site := x.site
		for other, y := range c {
			if y.deep && y.of == x.of && other != name && (other == y.of || strings.HasPrefix(name, other+"/")) {
				for v := range x.lets {
					if y.lets[v] > x.lets[v] {
						x.lets[v], site = y.lets[v], y.site
					}
				}
			}
		}
		t := Table{Name: name, Of: x.of, Rows: x.rows, Site: site, Secured: true, Anyone: []string{}, SignedIn: []string{}}
		for v, w := range x.lets {
			switch w {
			case anyone:
				t.Anyone = append(t.Anyone, verbs[v].says)
			case signedIn:
				t.SignedIn = append(t.SignedIn, verbs[v].says)
			}
		}
		r = append(r, t)
	}
	slices.SortFunc(r, func(a, b Table) int { return strings.Compare(a.Name, b.Name) })
	return r
}
