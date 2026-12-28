package schema

import (
	"regexp"
	"strings"
)

var (
	step      = regexp.MustCompile(`Schema::(?:connection\([^)]*\)\s*->\s*)?(create|table|rename|drop|dropIfExists)\s*\(\s*['"](\w+)['"]\s*(?:,\s*['"](\w+)['"])?`)
	goesBack  = regexp.MustCompile(`function\s+down\s*\(`)
	blueprint = regexp.MustCompile(`^\$\w+\s*->\s*(\w+)\s*\(`)
	literal   = regexp.MustCompile(`['"]([\w.]+)['"]`)
	aClass    = regexp.MustCompile(`(\w+)::class`)
	onTable   = regexp.MustCompile(`->\s*(?:on|constrained)\(\s*(?:table:\s*)?['"](\w+)['"]`)
	noColumn  = regexp.MustCompile(`^(index|unique|fullText|spatialIndex|rawIndex|drop\w*|rename\w*|engine|charset|collation|comment|after)$`)
)

func (r *reader) migrations() {
	r.each(".php", "Schema::", func(f file) {
		up := f.text
		if at := goesBack.FindStringIndex(up); at != nil {
			up = up[:at[0]]
		}
		for _, m := range step.FindAllStringSubmatchIndex(up, -1) {
			name := up[m[4]:m[5]]
			switch what := up[m[2]:m[3]]; {
			case what == "rename":
				if t := r.tables[name]; t != nil && m[6] >= 0 {
					delete(r.tables, name)
					t.Name = up[m[6]:m[7]]
					r.tables[t.Name] = t
				}
				continue
			case strings.HasPrefix(what, "drop"):
				delete(r.tables, name)
				continue
			}
			call, _ := inside(up, m[0]+strings.LastIndex(up[m[0]:m[4]], "("))
			open := strings.Index(call, "{")
			if open < 0 {
				continue
			}
			body, _ := inside(call, open)
			start := m[0] + strings.LastIndex(up[m[0]:m[4]], "(") + 1 + open + 1
			t := r.table(name, "", f, m[4])
			for _, s := range cut(body, ";") {
				t.laravel(s.text, f.site(start+s.at))
			}
		}
	})
}

func (t *Table) laravel(s, site string) {
	m := blueprint.FindStringSubmatchIndex(s)
	if m == nil {
		return
	}
	does := s[m[2]:m[3]]
	args, end := inside(s, m[1]-1)
	names := []string{}
	for _, n := range literal.FindAllStringSubmatch(args, -1) {
		names = append(names, n[1])
	}
	put := func(name, kind string) { t.put(Column{Name: name, Type: kind, Site: site}) }
	switch {
	case does == "dropColumn":
		for _, n := range names {
			t.remove(n)
		}
	case does == "renameColumn" && len(names) > 1:
		i := t.find(names[0])
		if i < 0 {
			put(names[1], "")
			return
		}
		t.Columns[i].Name = names[1]
	case does == "primary":
		for _, n := range names {
			if i := t.find(n); i >= 0 {
				t.Columns[i].Key = true
			}
		}
	case does == "foreign" && len(names) > 0:
		if on := onTable.FindStringSubmatch(s[end:]); on != nil && t.find(names[0]) >= 0 {
			t.put(Column{Name: names[0], To: on[1], Site: site})
		}
	case noColumn.MatchString(does):
	case does == "id" || strings.HasSuffix(does, "ncrements"):
		name := "id"
		if len(names) > 0 {
			name = names[0]
		}
		t.put(Column{Name: name, Type: does, Key: true, Site: site})
	case strings.HasPrefix(does, "timestamps") || does == "nullableTimestamps":
		put("created_at", "timestamp")
		put("updated_at", "timestamp")
	case strings.HasPrefix(does, "softDeletes"):
		put("deleted_at", "timestamp")
	case does == "rememberToken":
		put("remember_token", "string")
	case strings.Contains(strings.ToLower(does), "morphs") && len(names) > 0:
		put(names[0]+"_type", "string")
		put(names[0]+"_id", does)
	case strings.HasPrefix(does, "foreignIdFor"):
		if c := aClass.FindStringSubmatch(args); c != nil {
			x := Column{Name: snake(c[1]) + "_id", Type: does, Site: site}
			if len(names) > 0 {
				x.Name = names[0]
			}
			if strings.Contains(s[end:], "->constrained(") {
				x.To = plural(snake(c[1]))
			}
			t.put(x)
		}
	case len(names) > 0:
		c := Column{Name: names[0], Type: does, Key: strings.Contains(s[end:], "->primary("), Site: site}
		if on := onTable.FindStringSubmatch(s[end:]); on != nil {
			c.To = on[1]
		} else if strings.Contains(s[end:], "->constrained(") {
			c.To = plural(strings.TrimSuffix(c.Name, "_id"))
		}
		t.put(c)
	}
}

const aName = "((?:[\\w]+|\"[^\"]+\"|`[^`]+`|\\[[^\\]]+\\])(?:\\.(?:[\\w]+|\"[^\"]+\"|`[^`]+`|\\[[^\\]]+\\]))*)"

var (
	undoes     = regexp.MustCompile(`(?i)(^|/)(down|rollback|undo)(/|\.sql$)|[._-](down|rollback)\.sql$`)
	creates    = regexp.MustCompile(`(?is)^create\s+(?:temp\w*\s+|unlogged\s+)?table\s+(?:if\s+not\s+exists\s+)?` + aName + `\s*\(`)
	alters     = regexp.MustCompile(`(?is)^alter\s+table\s+(?:if\s+exists\s+)?(?:only\s+)?` + aName + `\s+(.*)$`)
	drops      = regexp.MustCompile(`(?is)^drop\s+table\s+(?:if\s+exists\s+)?` + aName)
	references = regexp.MustCompile(`(?is)\breferences\s+` + aName)
	foreign    = regexp.MustCompile(`(?is)\bforeign\s+key\s*(?:\w+\s*)?\(\s*` + aName)
	noField    = regexp.MustCompile(`(?i)^(constraint|primary|foreign|unique|key|index|check|exclude|fulltext|spatial|like|period)\b`)
	aField     = regexp.MustCompile(`(?s)^` + aName + `\s+([\w]+(?:\s*\([^)]*\))?(?:\[\])?)?`)
	keyOf      = regexp.MustCompile(`(?is)\bprimary\s+key\s*(?:\w+\s*)?\(([^)]*)\)`)
	isKey      = regexp.MustCompile(`(?i)\bprimary\s+key\b`)
	adds       = regexp.MustCompile(`(?is)^add\s+(?:column\s+)?(?:if\s+not\s+exists\s+)?(.*)$`)
	takes      = regexp.MustCompile(`(?is)^drop\s+(?:column\s+)?(?:if\s+exists\s+)?` + aName)
	renames    = regexp.MustCompile(`(?is)^rename\s+(?:(column)\s+)?(?:` + aName + `\s+)?to\s+` + aName)
)

func (r *reader) sql() {
	r.each(".sql", "table TABLE Table", func(f file) {
		if undoes.MatchString(f.path) {
			return
		}
		for _, s := range cut(f.text, ";") {
			if m := creates.FindStringSubmatchIndex(s.text); m != nil {
				t := r.table(last(s.text[m[2]:m[3]]), "", f, s.at)
				body, _ := inside(s.text, m[1]-1)
				for _, c := range cut(body, ",") {
					t.field(c.text, f.site(s.at+m[1]+c.at))
				}
			} else if m := alters.FindStringSubmatch(s.text); m != nil && r.tables[last(m[1])] != nil {
				for _, c := range cut(m[2], ",") {
					r.alter(r.tables[last(m[1])], c.text, f.site(s.at))
				}
			} else if m := drops.FindStringSubmatch(s.text); m != nil {
				delete(r.tables, last(m[1]))
			}
		}
	})
}

func (r *reader) alter(t *Table, s, site string) {
	if m := renames.FindStringSubmatch(s); m != nil {
		if m[2] == "" {
			delete(r.tables, t.Name)
			t.Name = last(m[3])
			r.tables[t.Name] = t
		}
		for i := range t.Columns {
			if m[2] != "" && t.Columns[i].Name == last(m[2]) {
				t.Columns[i].Name = last(m[3])
			}
		}
	} else if m := adds.FindStringSubmatch(s); m != nil {
		t.field(m[1], site)
	} else if m := takes.FindStringSubmatch(s); m != nil {
		t.remove(last(m[1]))
	}
}

func (t *Table) field(s, site string) {
	to := ""
	if m := references.FindStringSubmatch(s); m != nil {
		to = last(m[1])
	}
	if noField.MatchString(s) {
		if m := foreign.FindStringSubmatch(s); m != nil && to != "" {
			t.put(Column{Name: last(m[1]), To: to, Site: site})
		} else if m := keyOf.FindStringSubmatch(s); m != nil {
			for _, k := range strings.Split(m[1], ",") {
				if i := t.find(last(k)); i >= 0 {
					t.Columns[i].Key = true
				}
			}
		}
		return
	}
	if m := aField.FindStringSubmatch(s); m != nil {
		t.put(Column{Name: last(m[1]), Type: m[2], Key: isKey.MatchString(s), To: to, Site: site})
	}
}
