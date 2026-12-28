package yaml

import (
	"slices"
	"strings"
)

type Entry struct {
	Key, Value string
	Line       int
	Inside     []*Entry
}

func (e *Entry) At(key string) *Entry {
	if e != nil {
		for _, x := range slices.Backward(e.Inside) {
			if x.Key == key {
				return x
			}
		}
	}
	return &Entry{}
}

type opened struct {
	*Entry
	indent int
	item   bool
}

func Read(text string) *Entry {
	root, anchors := &Entry{}, map[string]*Entry{}
	open, skip := []opened{{root, -1, false}}, -1
	put := func(e *Entry, indent int, item bool) {
		for top := open[len(open)-1]; top.indent > indent || top.indent == indent && (!item || top.item); top = open[len(open)-1] {
			open = open[:len(open)-1]
		}
		in := open[len(open)-1].Entry
		if anchor, is := strings.CutPrefix(e.Value, "&"); is {
			name, rest, _ := strings.Cut(anchor, " ")
			anchors[name], e.Value = e, Unquote(rest)
		}
		if a := anchors[strings.TrimPrefix(e.Value, "*")]; a != nil && strings.HasPrefix(e.Value, "*") {
			if e.Key == "<<" {
				in.Inside = append(in.Inside, a.Inside...)
				return
			}
			e.Value, e.Inside = a.Value, a.Inside
		}
		in.Inside = append(in.Inside, e)
		open = append(open, opened{e, indent, item})
	}
	for i, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		l = strings.TrimRight(withoutComment(l), " \t")
		body := strings.TrimLeft(l, " ")
		indent := len(l) - len(body)
		if body == "" || body == "---" || skip >= 0 && indent > skip {
			continue
		}
		skip = -1
		for body == "-" || strings.HasPrefix(body, "- ") {
			rest := strings.TrimLeft(body[1:], " ")
			e := &Entry{Line: i + 1}
			if all, is := Inline(rest, i+1); is {
				e.Inside = all
				put(e, indent, true)
				body = ""
				break
			}
			if key, _ := pair(rest); key == "" {
				e.Value = Unquote(rest)
			}
			put(e, indent, true)
			if e.Value != "" {
				body = ""
				break
			}
			indent, body = indent+len(body)-len(rest), rest
		}
		key, value := pair(body)
		if key == "" {
			continue
		}
		if strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
			skip, value = indent, ""
		}
		e := &Entry{Key: key, Value: Unquote(value), Line: i + 1}
		if all, is := Inline(value, i+1); is {
			e.Value, e.Inside = "", all
		}
		put(e, indent, false)
	}
	return root
}

func Inline(s string, line int) (all []*Entry, is bool) {
	if len(s) < 2 || s[:1]+s[len(s)-1:] != "[]" && s[:1]+s[len(s)-1:] != "{}" {
		return nil, false
	}
	add := func(x string) {
		if x = strings.TrimSpace(x); x == "" {
			return
		}
		e := &Entry{Value: Unquote(x), Line: line}
		if s[0] == '{' {
			if key, value := pair(x); key != "" {
				e.Key, e.Value = key, Unquote(value)
				x = value
			} else {
				e.Key, e.Value = Unquote(x), ""
			}
		}
		if inside, is := Inline(x, line); is {
			e.Value, e.Inside = "", inside
		}
		all = append(all, e)
	}
	from, deep, quote := 1, 0, byte(0)
	for i := 1; i < len(s)-1; i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[' || c == '{':
			deep++
		case c == ']' || c == '}':
			deep--
		case c == ',' && deep == 0:
			add(s[from:i])
			from = i + 1
		}
	}
	add(s[from : len(s)-1])
	return all, true
}

func pair(s string) (key, value string) {
	if i := strings.IndexByte("\"'", (s + " ")[0]); i >= 0 {
		end := strings.IndexByte(s[1:], s[0]) + 2
		if end < 2 || !strings.HasPrefix(s[end:], ":") {
			return "", ""
		}
		return s[1 : end-1], strings.TrimSpace(s[end+1:])
	}
	if key, value, ok := strings.Cut(s, ": "); ok {
		return strings.TrimSpace(key), strings.TrimSpace(value)
	}
	if key, ok := strings.CutSuffix(s, ":"); ok {
		return key, ""
	}
	return "", ""
}

func Unquote(s string) string {
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func withoutComment(l string) string {
	quote := byte(0)
	for i := range len(l) {
		switch c := l[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && (i == 0 || strings.IndexByte(" [,{-", l[i-1]) >= 0):
			quote = c
		case c == '#' && (i == 0 || l[i-1] == ' ' || l[i-1] == '\t'):
			return l[:i]
		}
	}
	return l
}
