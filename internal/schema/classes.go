package schema

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	pyClass   = regexp.MustCompile(`(?m)^class\s+(\w+)\s*(?:\(([^)]*)\))?\s*:`)
	pyField   = regexp.MustCompile(`^(\w+)\s*(?::\s*([^=]+?))?\s*(?:=\s*([\w.]+)\s*(?:\[[^\]]*\])?\((?s:(.*))\)[^)]*)?$`)
	pyTable   = regexp.MustCompile(`(?m)^\s+(?:__tablename__|db_table)\s*(?::[^=]+)?=\s*["'](\w+)["']`)
	pyTo      = regexp.MustCompile(`ForeignKey\(\s*["'](?:\w+\.)*?(\w+)\.\w+["']|foreign_key\s*=\s*["'](?:\w+\.)*?(\w+)\.\w+["']`)
	pyArg     = regexp.MustCompile(`^\s*(?:to\s*=\s*)?["']?([\w.]+)`)
	isDjango  = regexp.MustCompile(`^(models\.)?(Model|AbstractUser|AbstractBaseUser)$`)
	pyAlone   = regexp.MustCompile(`\b\w+\s*=\s*(?:\w+\.)?Table\(\s*["'](\w+)["']`)
	inColumns = regexp.MustCompile(`^(?:\w+\.)?Column\(\s*["'](\w+)["']\s*,\s*([\w.]+)`)
)

type pyModel struct {
	name    string
	bases   []string
	body    string
	f       file
	at      int
	django  bool
	columns []Column
}

func (r *reader) python() {
	models, order := map[string]*pyModel{}, []string{}
	r.each(".py", "Model Column( mapped_column( SQLModel Table(", func(f file) {
		if strings.Contains(f.path, "migrations/") || strings.Contains(f.path, "alembic/") {
			return
		}
		all := pyClass.FindAllStringSubmatchIndex(f.text, -1)
		for _, m := range all {
			end := len(f.text)
			if n := regexp.MustCompile(`\n[^\s)]`).FindStringIndex(f.text[m[1]:]); n != nil {
				end = m[1] + n[0]
			}
			c := &pyModel{name: f.text[m[2]:m[3]], body: f.text[m[1]:end], f: f, at: m[1]}
			if m[4] >= 0 {
				for _, b := range strings.Split(f.text[m[4]:m[5]], ",") {
					c.bases = append(c.bases, strings.TrimSpace(b))
				}
			}
			c.read()
			if models[c.name] == nil || strings.Contains(strings.Join(c.bases, ","), "Model") {
				models[c.name] = c
				order = append(order, c.name)
			}
		}
		for _, m := range pyAlone.FindAllStringSubmatchIndex(f.text, -1) {
			t := r.table(f.text[m[2]:m[3]], "", f, m[2])
			args, _ := inside(f.text, m[0]+strings.Index(f.text[m[0]:], "("))
			for _, a := range cut(args, ",") {
				if c := inColumns.FindStringSubmatch(a.text); c != nil {
					to := pyTo.FindStringSubmatch(a.text)
					t.put(Column{Name: c[1], Type: last(c[2]), To: first(to), Site: f.site(m[0] + strings.Index(f.text[m[0]:], "(") + 1 + a.at)})
				}
			}
		}
	})
	for _, n := range slices.Compact(order) {
		if c := models[n]; c != nil {
			if name := c.table(models); name != "" {
				t := r.table(name, n, c.f, c.at)
				for _, x := range c.all(models, 6) {
					t.put(x)
				}
				if c.django && !slices.ContainsFunc(t.Columns, func(x Column) bool { return x.Key }) {
					t.Columns = slices.Insert(t.Columns, 0, Column{Name: "id", Key: true, Site: t.Site})
				}
			}
		}
	}
	r.djangoUsers()
}

func (r *reader) djangoUsers() {
	const own, theirs = "settings.AUTH_USER_MODEL", "auth_user"
	if r.class["User"] != "" {
		r.class[own] = r.class["User"]
		return
	}
	for _, name := range slices.Sorted(maps.Keys(r.tables)) {
		for _, c := range r.tables[name].Columns {
			if (c.To == own || c.To == "User") && strings.HasSuffix(c.Site[:strings.LastIndexByte(c.Site, ':')], ".py") {
				r.tables[theirs] = &Table{Name: theirs, Site: c.Site, Columns: []Column{}}
				r.class[own], r.class["User"] = theirs, theirs
				return
			}
		}
	}
}

func (c *pyModel) inherits(models map[string]*pyModel, is func(string) bool, left int) bool {
	return left > 0 && slices.ContainsFunc(c.bases, func(b string) bool {
		up := models[last(b)]
		return is(b) || up != nil && up != c && up.inherits(models, is, left-1)
	})
}

func (c *pyModel) table(models map[string]*pyModel) string {
	if t := first(pyTable.FindStringSubmatch(c.body)); t != "" {
		return t
	}
	if regexp.MustCompile(`(?m)^\s+(abstract|__abstract__)\s*=\s*True`).MatchString(c.body) {
		return ""
	}
	if slices.Contains(c.bases, "table=True") || slices.Contains(c.bases, "table = True") {
		return strings.ToLower(c.name)
	}
	if slices.Contains(c.bases, "db.Model") {
		return snake(c.name)
	}
	if !strings.Contains(c.f.path, "models") || !c.inherits(models, isDjango.MatchString, 6) {
		return ""
	}
	c.django = true
	app := path.Dir(c.f.path)
	if path.Base(app) == "models" {
		app = path.Dir(app)
	}
	return path.Base(app) + "_" + strings.ToLower(c.name)
}

func (c *pyModel) all(models map[string]*pyModel, left int) (r []Column) {
	if left == 0 {
		return nil
	}
	for _, b := range c.bases {
		if up := models[last(b)]; up != nil && up != c {
			r = append(r, up.all(models, left-1)...)
		}
	}
	return append(r, c.columns...)
}

func (c *pyModel) read() {
	indent := regexp.MustCompile(`\n([ \t]+)\S`).FindStringSubmatch(c.body)
	if indent == nil {
		return
	}
	for _, s := range cut(c.body, "\n") {
		at := c.at + s.at
		if !strings.HasSuffix(c.f.text[:at], "\n"+indent[1]) {
			continue
		}
		m := pyField.FindStringSubmatch(s.text)
		if m == nil || m[2] == "" && m[3] == "" || strings.HasPrefix(m[1], "_") {
			continue
		}
		x := Column{Name: m[1], Type: strings.TrimSpace(m[2]), Site: c.f.site(at)}
		x.Key = strings.Contains(m[4], "primary_key=True")
		switch call := last(m[3]); {
		case strings.HasPrefix(m[3], "models.") || strings.HasSuffix(call, "Field"):
			x.Type = call
			if call == "ForeignKey" || call == "OneToOneField" || call == "ManyToManyField" {
				x.To = first(pyArg.FindStringSubmatch(m[4]))
				if x.To != "settings.AUTH_USER_MODEL" {
					x.To = last(x.To)
				}
				if x.To == "self" {
					x.To = c.name
				}
				if x.Many = call == "ManyToManyField"; !x.Many {
					x.Name += "_id"
				}
			}
		case call == "Column" || call == "mapped_column":
			x.Type = cmp.Or(last(first(pyArg.FindStringSubmatch(m[4]))), x.Type)
		case call == "Field" || call == "" && m[2] != "":
		default:
			continue
		}
		if to := pyTo.FindStringSubmatch(m[4]); to != nil {
			x.To = to[1] + to[2]
		}
		c.columns = append(c.columns, x)
	}
}

var (
	tsEntity   = regexp.MustCompile(`@Entity\s*\(`)
	tsClass    = regexp.MustCompile(`\bclass\s+(\w+)[^{]*\{`)
	tsColumn   = regexp.MustCompile(`@(\w*Column|ManyToOne|OneToOne|ManyToMany|Property|PrimaryKey)\s*\(`)
	tsOther    = regexp.MustCompile(`^\s*@\w+\s*\(`)
	tsName     = regexp.MustCompile(`^\s*(?:public\s+|private\s+|readonly\s+)*(\w+)\s*[!?]?\s*(?::\s*([^;=\n]+))?`)
	tsTo       = regexp.MustCompile(`=>\s*(\w+)|["'](\w+)["']`)
	namedAs    = regexp.MustCompile(`\bname\s*[:=]\s*["'](\w+)["']`)
	joinColumn = regexp.MustCompile(`@JoinColumn\s*\(`)
)

func (r *reader) decorated() {
	r.each(".ts .js", "@Entity", func(f file) {
		for _, m := range tsEntity.FindAllStringIndex(f.text, -1) {
			args, end := inside(f.text, m[1]-1)
			k := tsClass.FindStringSubmatchIndex(f.text[end:])
			if k == nil {
				continue
			}
			class := f.text[end+k[2] : end+k[3]]
			name := cmp.Or(first(namedAs.FindStringSubmatch(args)), first(regexp.MustCompile(`^\s*["'](\w+)["']`).FindStringSubmatch(args)), snake(class))
			t := r.table(name, class, f, end+k[2])
			body, _ := inside(f.text, end+k[1]-1)
			t.members(body, func(at int) string { return f.site(end + k[1] + at) })
		}
	})
}

func (t *Table) members(body string, site func(int) string) {
	for _, m := range tsColumn.FindAllStringSubmatchIndex(body, -1) {
		does := body[m[2]:m[3]]
		if does == "JoinColumn" {
			continue
		}
		args, end := inside(body, m[1]-1)
		others := ""
		for {
			o := tsOther.FindStringIndex(body[end:])
			if o == nil {
				break
			}
			_, next := inside(body, end+o[1]-1)
			others += body[end:next]
			end = next
		}
		n := tsName.FindStringSubmatch(body[end:])
		if n == nil {
			continue
		}
		c := Column{Name: n[1], Type: strings.TrimSpace(n[2]), Key: strings.HasPrefix(does, "Primary"), Site: site(m[0])}
		if strings.Contains(does, "To") {
			if does == "OneToOne" && !joinColumn.MatchString(others) || does == "ManyToMany" && !strings.Contains(others, "@JoinTable") {
				continue
			}
			if x := tsTo.FindStringSubmatch(args); x != nil {
				c.To = x[1] + x[2]
			}
			if c.Many = does == "ManyToMany"; !c.Many {
				c.Name = cmp.Or(first(namedAs.FindStringSubmatch(others)), c.Name+"Id")
			}
		} else {
			c.Name = cmp.Or(first(namedAs.FindStringSubmatch(args)), c.Name)
		}
		t.put(c)
	}
}

var (
	jpaClass   = regexp.MustCompile(`(?:^|\s)class\s+(\w+)`)
	annotation = regexp.MustCompile(`@(?:field:|get:)?(\w+)\s*(\()?`)
	javaField  = regexp.MustCompile(`^(?:(?:private|protected|public|final)\s+)*([\w.]+(?:\s*<[^;=]*>)?(?:\[\])?)\s+(\w+)\s*(?:=|$)`)
	kotlinVar  = regexp.MustCompile(`^(?:(?:private|protected|public|override|lateinit|open|final)\s+)*va[lr]\s+(\w+)\s*:\s*([\w.]+(?:<[^=]*>)?)`)
	inBrackets = regexp.MustCompile(`<\s*(?:out\s+)?([\w.]+)`)
)

func (r *reader) jpa() {
	r.each(".java .kt", "@Entity", func(f file) {
		for _, m := range regexp.MustCompile(`@Entity\b`).FindAllStringIndex(f.text, -1) {
			k := jpaClass.FindStringSubmatchIndex(f.text[m[0]:])
			if k == nil {
				continue
			}
			head, at := f.text[m[0]:m[0]+k[0]], m[0]+k[1]
			class := f.text[m[0]+k[2] : m[0]+k[3]]
			name := snake(class)
			if i := strings.Index(head, "@Table"); i >= 0 {
				name = cmp.Or(first(namedAs.FindStringSubmatch(head[i:])), name)
			}
			t := r.table(name, class, f, m[0]+k[2])
			for next := strings.IndexAny(f.text[at:], "({"); next >= 0; next = strings.IndexAny(f.text[at:], "({") {
				open := at + next
				body, end := inside(f.text, open)
				by := map[bool]string{true: ",", false: ";"}[f.text[open] == '(']
				if path.Ext(f.path) == ".kt" && by == ";" {
					by = ";\n"
				}
				before := ""
				for _, s := range cut(body, by) {
					if strings.HasPrefix(s.text, "@") && by == ";\n" && !strings.Contains(s.text, "va") {
						before += s.text + " "
						continue
					}
					t.annotated(before+s.text, f.site(open+1+s.at))
					before = ""
				}
				if f.text[open] == '{' {
					break
				}
				at = end
			}
		}
	})
}

func (t *Table) annotated(s, site string) {
	has, rest := map[string]string{}, s
	for {
		rest = strings.TrimSpace(rest)
		m := annotation.FindStringSubmatchIndex(rest)
		if m == nil || m[0] != 0 {
			break
		}
		args, end := "", m[1]
		if m[4] >= 0 {
			args, end = inside(rest, m[1]-1)
		}
		has[rest[m[2]:m[3]]] = args + " "
		rest = rest[end:]
	}
	c := Column{Site: site, Key: has["Id"] != "" || has["EmbeddedId"] != ""}
	if m := kotlinVar.FindStringSubmatch(rest); m != nil {
		c.Name, c.Type = m[1], m[2]
	} else if m := javaField.FindStringSubmatch(rest); m != nil && m[1] != "return" && !strings.Contains(rest, "static ") {
		c.Name, c.Type = m[2], m[1]
	} else {
		return
	}
	if has["Transient"] != "" || has["OneToMany"] != "" || strings.Contains(has["OneToOne"]+has["ManyToMany"], "mappedBy") {
		return
	}
	switch {
	case has["ManyToOne"] != "" || has["OneToOne"] != "":
		c.To = last(c.Type)
		c.Name = cmp.Or(first(namedAs.FindStringSubmatch(has["JoinColumn"])), snake(c.Name)+"_id")
	case has["ManyToMany"] != "":
		c.To, c.Many = last(first(inBrackets.FindStringSubmatch(c.Type))), true
	default:
		c.Name = cmp.Or(first(namedAs.FindStringSubmatch(has["Column"])), snake(c.Name))
	}
	t.put(c)
}

var (
	dbSet      = regexp.MustCompile(`\bDbSet<\s*([\w.]+)\s*>\s+(\w+)`)
	csClass    = regexp.MustCompile(`\bclass\s+(\w+)(?:<[^>{]*>)?(?:\s*\([^)]*\))?\s*(?::\s*([\w.]+))?[^{;]*\{`)
	csProperty = regexp.MustCompile(`((?:\[[^\]]*\]\s*)*)public\s+(?:virtual\s+|required\s+|override\s+)*([\w.]+(?:<[^>]*>)?\??(?:\[\])?)\s+(\w+)\s*\{\s*(?:get|set|init)`)
	csBasic    = regexp.MustCompile(`^(I?(Collection|List|Enumerable|Set|ReadOnly\w+|HashSet)<)`)
)

type csModel struct {
	base, body string
	f          file
	at         int
}

func (r *reader) entityFramework() {
	sets, classes := map[string]string{}, map[string]csModel{}
	r.each(".cs", "DbSet<", func(f file) {
		for _, m := range dbSet.FindAllStringSubmatch(f.text, -1) {
			sets[last(m[1])] = m[2]
		}
	})
	if len(sets) == 0 {
		return
	}
	r.each(".cs", "class", func(f file) {
		for _, m := range csClass.FindAllStringSubmatchIndex(f.text, -1) {
			name, base := f.text[m[2]:m[3]], ""
			if m[4] >= 0 {
				base = last(f.text[m[4]:m[5]])
			}
			body, _ := inside(f.text, m[1]-1)
			if old, is := classes[name]; !is || !strings.Contains(old.f.path, "Entit") && strings.Contains(f.path, "Entit") {
				classes[name] = csModel{base, body, f, m[1]}
			}
		}
	})
	for _, class := range slices.Sorted(maps.Keys(sets)) {
		set := sets[class]
		if c, is := classes[class]; is {
			r.table(set, class, c.f, c.at)
		}
	}
	for _, class := range slices.Sorted(maps.Keys(sets)) {
		set := sets[class]
		owners := map[string]string{}
		for name, left := class, 5; left > 0; left-- {
			c, is := classes[name]
			if !is {
				break
			}
			for _, m := range csProperty.FindAllStringSubmatchIndex(c.body, -1) {
				kind, field := strings.TrimSuffix(c.body[m[4]:m[5]], "?"), c.body[m[6]:m[7]]
				if strings.Contains(c.body[m[2]:m[3]], "NotMapped") || csBasic.MatchString(kind) && sets[last(first(inBrackets.FindStringSubmatch(kind)))] != "" {
					continue
				}
				if sets[last(kind)] != "" {
					owners[field] = last(kind)
					continue
				}
				r.tables[set].put(Column{Name: field, Type: kind, Key: field == "Id" || field == class+"Id" || strings.Contains(c.body[m[2]:m[3]], "[Key"), Site: c.f.site(c.at + m[4])})
			}
			name = c.base
		}
		if t := r.tables[set]; t != nil {
			for _, field := range slices.Sorted(maps.Keys(owners)) {
				t.put(Column{Name: field + "Id", To: owners[field], Site: t.Site})
			}
			slices.SortStableFunc(t.Columns, func(a, b Column) int { return cmp.Compare(b2i(b.Key), b2i(a.Key)) })
		}
	}
}

func b2i(b bool) int { return map[bool]int{true: 1}[b] }
