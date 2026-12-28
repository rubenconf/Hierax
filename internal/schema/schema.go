package schema

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/folders"
	"hierax/internal/rules"
)

type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Key      bool   `json:"key"`
	To       string `json:"to"`
	Many     bool   `json:"many"`
	Inferred bool   `json:"inferred"`
	Site     string `json:"site"`
}

type Table struct {
	Name    string   `json:"name"`
	Site    string   `json:"site"`
	Columns []Column `json:"columns"`

	Rules *rules.Table `json:"rules,omitempty"`
}

type file struct{ path, text string }

type reader struct {
	tables map[string]*Table
	class  map[string]string
	files  []file
}

const maxFile = 2 << 20

var (
	noInterest = regexp.MustCompile(`(?i)^(\..+|tests?|__tests__|specs?|testdata|fixtures?|examples?|e2e)$`)
	noFile     = regexp.MustCompile(`(?i)(_test|\.test|\.spec|Tests?|\.min|\.d|Designer|Snapshot)\.\w+$`)
	extensions = map[string]bool{".php": true, ".sql": true, ".prisma": true, ".py": true, ".ts": true, ".js": true, ".mjs": true, ".java": true, ".kt": true, ".cs": true, ".go": true, ".rs": true}
)

func IsFile(name string) bool { return path.Ext(name) == ".sql" || path.Ext(name) == ".prisma" }

func Read(root fs.FS) (tables []Table) {
	defer func() {
		if recover() != nil {
			tables = nil
		}
	}()
	r := &reader{tables: map[string]*Table{}, class: map[string]string{}}
	fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != "." && (folders.Skip(p) || noInterest.MatchString(d.Name())) {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if !d.Type().IsRegular() || !extensions[path.Ext(p)] || noFile.MatchString(p) || err != nil || info.Size() > maxFile {
			return nil
		}
		if b, err := fs.ReadFile(root, p); err == nil {
			r.files = append(r.files, file{p, strings.ReplaceAll(string(b), "\r\n", "\n")})
		}
		return nil
	})
	return withRules(r.read(), rules.Read(root))
}

func withRules(tables []Table, found []rules.Table) []Table {
	for _, x := range found {
		i := slices.IndexFunc(tables, func(t Table) bool { return t.Name == x.Name })
		if i < 0 {
			i = len(tables)
			tables = append(tables, Table{Name: x.Name, Site: x.Site, Columns: []Column{}})
		}
		tables[i].Rules = &x
	}
	return tables
}

func (r *reader) read() []Table {
	r.migrations()
	r.prisma()
	r.python()
	r.decorated()
	r.scripts()
	r.jpa()
	r.exposed()
	r.entityFramework()
	r.structs()
	r.diesel()
	if len(r.tables) == 0 {
		r.sql()
	}
	return r.finish()
}

func (r *reader) each(extensions, words string, do func(f file)) {
	for _, f := range r.files {
		if !slices.Contains(strings.Fields(extensions), path.Ext(f.path)) || !slices.ContainsFunc(strings.Fields(words), func(w string) bool { return strings.Contains(f.text, w) }) {
			continue
		}
		do(file{f.path, uncommented(f)})
	}
}

func (r *reader) table(name, class string, f file, at int) *Table {
	if class != "" {
		r.class[class] = name
	}
	if r.tables[name] == nil {
		r.tables[name] = &Table{Name: name, Site: f.site(at), Columns: []Column{}}
	}
	return r.tables[name]
}

func (t *Table) put(c Column) {
	i := t.find(c.Name)
	if i < 0 {
		t.Columns = append(t.Columns, c)
		return
	}
	o := &t.Columns[i]
	o.Type, o.To, o.Key = cmp.Or(c.Type, o.Type), cmp.Or(c.To, o.To), c.Key || o.Key
}

func (t *Table) find(name string) int {
	return slices.IndexFunc(t.Columns, func(c Column) bool { return c.Name == name })
}

func (t *Table) remove(name string) {
	t.Columns = slices.DeleteFunc(t.Columns, func(c Column) bool { return c.Name == name })
}

func (r *reader) finish() []Table {
	tables := []Table{}
	for _, t := range r.tables {
		for i := range t.Columns {
			c := &t.Columns[i]
			if c.To == "" {
				if to := cmp.Or(r.byName(t, c.Name), r.byKey(t, c)); to != t.Name {
					c.To, c.Inferred = to, to != ""
				}
				continue
			}
			if to := cmp.Or(r.class[c.To], c.To); r.tables[to] != nil {
				c.To = to
			} else {
				c.To = ""
			}
		}
		tables = append(tables, *t)
	}
	slices.SortFunc(tables, func(a, b Table) int { return cmp.Compare(a.Name, b.Name) })
	return tables
}

func (r *reader) byName(t *Table, column string) string {
	stem, is := strings.CutSuffix(snake(column), "_id")
	if !is || stem == "" || slices.ContainsFunc(t.Columns, func(c Column) bool { return snake(c.Name) == stem+"_type" }) {
		return ""
	}
	found := ""
	for name := range r.tables {
		if n := snake(name); n == stem || n == plural(stem) {
			if found != "" {
				return ""
			}
			found = name
		}
	}
	if to := r.class[camel(stem)]; found == "" && r.tables[to] != nil {
		found = to
	}
	return found
}

func (r *reader) byKey(t *Table, column *Column) (found string) {
	if n := snake(column.Name); !strings.HasPrefix(n, "id") || n == "id" || column.Key {
		return ""
	}
	for name, o := range r.tables {
		keys := slices.DeleteFunc(slices.Clone(o.Columns), func(c Column) bool { return !c.Key })
		if len(keys) != 1 || !strings.EqualFold(keys[0].Name, column.Name) || o == t {
			continue
		}
		if found != "" {
			return ""
		}
		found = name
	}
	return found
}

func (f file) site(at int) string {
	return fmt.Sprint(f.path, ":", 1+strings.Count(f.text[:at], "\n"))
}

func uncommented(f file) string {
	line, block := "//", true
	switch path.Ext(f.path) {
	case ".py":
		line, block = "#", false
	case ".sql":
		line = "--"
	}
	b, quote := []byte(f.text), byte(0)
	erase := func(from, to int) {
		for i := from; i < to; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\n' && quote != '`':
			quote = 0
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case strings.HasPrefix(f.text[i:], line):
			end := i + strings.IndexByte(f.text[i:]+"\n", '\n')
			erase(i, end)
			i = end - 1
		case block && strings.HasPrefix(f.text[i:], "/*"):
			end := len(b)
			if n := strings.Index(f.text[i:], "*/"); n >= 0 {
				end = i + n + 2
			}
			erase(i, end)
			i = end - 1
		}
	}
	return string(b)
}

func inside(s string, open int) (string, int) {
	deep, quote := 0, byte(0)
	for i := open; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote || c == '\n' && quote == '\'' {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '(' || c == '[' || c == '{':
			deep++
		case c == ')' || c == ']' || c == '}':
			if deep--; deep == 0 {
				return s[open+1 : i], i + 1
			}
		}
	}
	return s[min(open+1, len(s)):], len(s)
}

type part struct {
	text string
	at   int
}

func cut(s, by string) (r []part) {
	deep, quote, from := 0, byte(0), 0
	put := func(to int) {
		if t := strings.TrimSpace(s[from:to]); t != "" {
			r = append(r, part{t, from + strings.Index(s[from:to], t[:1])})
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case strings.IndexByte(by, c) >= 0 && deep == 0:
			put(i)
			from = i + 1
		case c == '(' || c == '[' || c == '{':
			deep++
		case c == ')' || c == ']' || c == '}':
			deep--
		}
	}
	put(len(s))
	return r
}

var hump = regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z])([A-Z][a-z])`)

func snake(s string) string { return strings.ToLower(hump.ReplaceAllString(s, "$1${3}_$2$4")) }

func camel(s string) string {
	var b strings.Builder
	for _, p := range strings.Split(s, "_") {
		if p != "" {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	return b.String()
}

func plural(s string) string {
	switch {
	case strings.HasSuffix(s, "person"):
		return strings.TrimSuffix(s, "person") + "people"
	case strings.HasSuffix(s, "child"):
		return s + "ren"
	case len(s) > 1 && s[len(s)-1] == 'y' && !strings.ContainsRune("aeiou", rune(s[len(s)-2])):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "x"), strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"), strings.HasSuffix(s, "ss"), strings.HasSuffix(s, "us"):
		return s + "es"
	case strings.HasSuffix(s, "s"):
		return s
	}
	return s + "s"
}

func last(s string) string {
	s = strings.Trim(strings.TrimSpace(s), "\"'`[]")
	return strings.Trim(s[strings.LastIndexAny(s, ".:\\")+1:], "\"'`[]")
}
