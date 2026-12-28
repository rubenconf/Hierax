package schema

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

var (
	prismaModel = regexp.MustCompile(`(?m)^\s*model\s+(\w+)\s*\{`)
	itsMap      = regexp.MustCompile(`@map\(\s*(?:name:\s*)?"([^"]+)"`)
	prismaField = regexp.MustCompile(`(?m)^\s*(\w+)\s+(\w+)(\[\])?\??(.*)$`)
	itsFields   = regexp.MustCompile(`fields:\s*\[\s*(\w+)`)
)

func (r *reader) prisma() {
	r.each(".prisma", "model", func(f file) {
		type model struct {
			t    *Table
			body string
			at   int
		}
		models := map[string]model{}
		for _, m := range prismaModel.FindAllStringSubmatchIndex(f.text, -1) {
			name := f.text[m[2]:m[3]]
			body, _ := inside(f.text, m[1]-1)
			table := name
			if i := strings.Index(body, "@@map"); i >= 0 {
				table = cmp.Or(first(itsMap.FindStringSubmatch(body[i:])), name)
			}
			models[name] = model{r.table(table, name, f, m[2]), body, m[1]}
		}
		for name, x := range models {
			real := map[string]string{}
			lines := prismaField.FindAllStringSubmatchIndex(x.body, -1)
			part := func(m []int, n int) string {
				if m[2*n] < 0 {
					return ""
				}
				return x.body[m[2*n]:m[2*n+1]]
			}
			for _, m := range lines {
				if _, isModel := models[part(m, 2)]; !isModel {
					c := cmp.Or(first(itsMap.FindStringSubmatch(part(m, 4))), part(m, 1))
					real[part(m, 1)] = c
					x.t.put(Column{Name: c, Type: part(m, 2) + part(m, 3), Key: strings.Contains(part(m, 4), "@id"), Site: f.site(x.at + m[2])})
				}
			}
			for _, m := range lines {
				other, isModel := models[part(m, 2)]
				if !isModel {
					continue
				}
				if k := first(itsFields.FindStringSubmatch(part(m, 4))); k != "" {
					x.t.put(Column{Name: cmp.Or(real[k], k), To: other.t.Name, Site: f.site(x.at + m[2])})
				} else if part(m, 3) != "" && name <= part(m, 2) && regexp.MustCompile(`(?m)^\s*\w+\s+`+name+`\[\]`).MatchString(other.body) {
					x.t.put(Column{Name: part(m, 1), Type: part(m, 2) + "[]", To: other.t.Name, Many: true, Site: f.site(x.at + m[2])})
				}
			}
		}
	})
}

func first(m []string) string {
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

var (
	dieselTable = regexp.MustCompile(`\btable!\s*\{`)
	dieselName  = regexp.MustCompile(`(?:\w+\.)?(\w+)\s*\(([^)]*)\)\s*\{`)
	dieselField = regexp.MustCompile(`(?m)^\s*(?:#\[[^\]]*\]\s*)?(\w+)\s*->\s*([^,\n]+)`)
	joinable    = regexp.MustCompile(`\bjoinable!\(\s*(\w+)\s*->\s*(\w+)\s*\(\s*(\w+)\s*\)`)
)

func (r *reader) diesel() {
	r.each(".rs", "table! joinable!", func(f file) {
		for _, m := range dieselTable.FindAllStringIndex(f.text, -1) {
			body, _ := inside(f.text, m[1]-1)
			n := dieselName.FindStringSubmatchIndex(body)
			if n == nil {
				continue
			}
			t := r.table(body[n[2]:n[3]], "", f, m[1]+n[2])
			fields, _ := inside(body, n[1]-1)
			for _, c := range dieselField.FindAllStringSubmatchIndex(fields, -1) {
				name := fields[c[2]:c[3]]
				t.put(Column{Name: name, Type: strings.TrimSpace(fields[c[4]:c[5]]), Key: slices.Contains(strings.Fields(strings.ReplaceAll(body[n[4]:n[5]], ",", " ")), name), Site: f.site(m[1] + n[1] + c[2])})
			}
		}
	})
	r.each(".rs", "joinable!", func(f file) {
		for _, m := range joinable.FindAllStringSubmatchIndex(f.text, -1) {
			if t := r.tables[f.text[m[2]:m[3]]]; t != nil {
				t.put(Column{Name: f.text[m[6]:m[7]], To: f.text[m[4]:m[5]]})
			}
		}
	})
}

var (
	drizzle   = regexp.MustCompile(`\b(\w+)\s*=\s*(?:pg|mysql|sqlite)Table\w*\s*\(\s*["'](\w+)["']\s*,`)
	property  = regexp.MustCompile(`^["']?(\w+)["']?\s*:\s*`)
	drizzleTo = regexp.MustCompile(`\.references\(\s*(?:\([^)]*\)\s*(?::\s*\w+\s*)?=>)?\s*(\w+)\.`)
	mongoose  = regexp.MustCompile(`\b(\w+)\s*(?::\s*[\w<>., ]+)?=\s*new\s+(?:mongoose\.)?Schema\s*(?:<[^()]*>)?\s*\(`)
	mongoName = regexp.MustCompile(`\bmodel\s*(?:<[^()]*>)?\(\s*["'](\w+)["']\s*,\s*(\w+)`)
	mongoTo   = regexp.MustCompile(`\bref\s*:\s*["'](\w+)["']`)
	mongoType = regexp.MustCompile(`(?:\btype\s*:\s*)?\[?\s*(?:\{\s*type\s*:\s*)?([\w.]+)`)
)

func (r *reader) scripts() {
	r.each(".ts .js .mjs", "pgTable mysqlTable sqliteTable", func(f file) {
		for _, m := range drizzle.FindAllStringSubmatchIndex(f.text, -1) {
			open := strings.IndexByte(f.text[m[1]:], '{')
			if open < 0 {
				continue
			}
			t := r.table(f.text[m[4]:m[5]], f.text[m[2]:m[3]], f, m[4])
			body, _ := inside(f.text, m[1]+open)
			for _, c := range cut(body, ",") {
				n := property.FindStringSubmatch(c.text)
				if n == nil {
					continue
				}
				kind, args, _ := strings.Cut(c.text[len(n[0]):], "(")
				name := n[1]
				if args != "" && strings.ContainsRune(`"'`, rune(args[0])) {
					name = cmp.Or(first(literal.FindStringSubmatch(args)), name)
				}
				t.put(Column{Name: name, Type: kind, Key: strings.Contains(args, ".primaryKey("), To: first(drizzleTo.FindStringSubmatch(args)), Site: f.site(m[1] + open + 1 + c.at)})
			}
		}
	})
	r.each(".ts .js .mjs", "Schema(", func(f file) {
		names := map[string]string{}
		for _, m := range mongoName.FindAllStringSubmatch(f.text, -1) {
			names[m[2]] = m[1]
		}
		for _, m := range mongoose.FindAllStringSubmatchIndex(f.text, -1) {
			name := names[f.text[m[2]:m[3]]]
			args, _ := inside(f.text, m[1]-1)
			open := strings.IndexByte(args, '{')
			if name == "" || open < 0 {
				continue
			}
			t := r.table(plural(strings.ToLower(name)), name, f, m[2])
			body, _ := inside(args, open)
			for _, c := range cut(body, ",") {
				if n := property.FindStringSubmatch(c.text); n != nil {
					rest := c.text[len(n[0]):]
					t.put(Column{Name: n[1], Type: last(first(mongoType.FindStringSubmatch(rest))), To: first(mongoTo.FindStringSubmatch(rest)), Many: strings.HasPrefix(rest, "[") && strings.Contains(rest, "ref"), Site: f.site(m[1] + open + 1 + c.at)})
				}
			}
		}
	})
}

var (
	exposedTable = regexp.MustCompile(`\bobject\s+(\w+)\s*:\s*(\w*Table)\s*\(\s*(?:(?:name\s*=\s*)?"(\w+)")?[^)]*\)\s*\{`)
	exposedField = regexp.MustCompile(`(?m)^\s*(?:override\s+)?val\s+\w+(?:\s*:\s*[^=\n]+)?\s*=\s*(\w+)\s*(?:<[^()]*>)?\(\s*"(\w+)"(.*)$`)
	exposedTo    = regexp.MustCompile(`references\(\s*(\w+)\.|^\s*,\s*([A-Z]\w*)`)
)

func (r *reader) exposed() {
	r.each(".kt", "Table(", func(f file) {
		for _, m := range exposedTable.FindAllStringSubmatchIndex(f.text, -1) {
			class := f.text[m[2]:m[3]]
			name := class
			if m[6] >= 0 {
				name = f.text[m[6]:m[7]]
			}
			t := r.table(name, class, f, m[2])
			if strings.HasSuffix(f.text[m[4]:m[5]], "IdTable") {
				t.put(Column{Name: "id", Key: true, Site: t.Site})
			}
			body, _ := inside(f.text, m[1]-1)
			for _, c := range exposedField.FindAllStringSubmatchIndex(body, -1) {
				to := ""
				if x := exposedTo.FindStringSubmatch(body[c[6]:c[7]]); x != nil {
					to = x[1] + x[2]
				}
				t.put(Column{Name: body[c[4]:c[5]], Type: body[c[2]:c[3]], Key: strings.Contains(body[c[6]:c[7]], "primaryKey"), To: to, Site: f.site(m[1] + c[2])})
			}
		}
	})
}

var (
	isMigration = regexp.MustCompile(`(?i)migrations?/`)
	goStruct    = regexp.MustCompile(`(?m)^(?:type\s+|\t)(\w+)\s+struct\s*\{`)
	goField     = regexp.MustCompile("(?m)^[ \\t]*(\\w+)[ \\t]+([*\\[\\]\\w.]+)[ \\t]*(?:`([^`]*)`)?[ \\t]*$")
	goTable     = regexp.MustCompile(`func\s*\(\s*(?:\w+\s+)?\*?(\w+)\)\s*TableName\(\)\s*string\s*\{\s*return\s*"(\w+)"`)
	registered  = regexp.MustCompile(`\bRegisterModel\(\s*(?:new\(\s*(\w+)|&(\w+)\{)`)
	goColumn    = regexp.MustCompile(`column:(\w+)|xorm:"[^"]*'(\w+)'`)
	goThrough   = regexp.MustCompile(`many2many:(\w+)`)
	isBasic     = regexp.MustCompile(`^\*?(\[\]byte|u?int\w*|string|bool|float\d+|\w+\.\w+|\w*Time\w*)$`)
)

func (r *reader) structs() {
	r.each(".go", `gorm xorm RegisterModel`, func(f file) {
		if isMigration.MatchString(f.path) {
			return
		}
		names, known := map[string]string{}, map[string]bool{}
		for _, m := range goTable.FindAllStringSubmatch(f.text, -1) {
			names[m[1]] = m[2]
		}
		for _, m := range registered.FindAllStringSubmatch(f.text, -1) {
			known[m[1]+m[2]] = true
		}
		for _, m := range goStruct.FindAllStringSubmatchIndex(f.text, -1) {
			name := f.text[m[2]:m[3]]
			body, _ := inside(f.text, m[1]-1)
			gorm, xorm := strings.Contains(body, "gorm.Model") || strings.Contains(body, `gorm:"`), strings.Contains(body, `xorm:"`)
			if !gorm && !xorm && !known[name] || len(known) > 0 && !known[name] {
				continue
			}
			table := plural(snake(name))
			if !gorm {
				table = snake(name)
			}
			t := r.table(cmp.Or(names[name], table), name, f, m[2])
			if strings.Contains(body, "gorm.Model") {
				t.put(Column{Name: "id", Type: "uint", Key: true, Site: t.Site})
			}
			t.goFields(body, func(at int) string { return f.site(m[1] + at) })
		}
	})
}

func (t *Table) goFields(body string, site func(int) string) {
	owners := map[string]string{}
	for _, m := range goField.FindAllStringSubmatchIndex(body, -1) {
		name, kind, tags := body[m[2]:m[3]], body[m[4]:m[5]], ""
		if m[6] >= 0 {
			tags = body[m[6]:m[7]]
		}
		if j := goThrough.FindStringSubmatch(tags); j != nil {
			t.put(Column{Name: j[1], Type: kind, To: last(kind), Many: true, Site: site(m[2])})
			continue
		}
		if !strings.HasPrefix(kind, "[]") && name[0] >= 'A' && name[0] <= 'Z' {
			owners[snake(name)+"_id"] = last(strings.TrimLeft(kind, "*"))
		}
		if strings.Contains(tags, `orm:"-`) || name[0] < 'A' || name[0] > 'Z' || strings.HasPrefix(kind, "[]") && kind != "[]byte" && !strings.Contains(tags, `xorm:"`) {
			continue
		}
		if !isBasic.MatchString(kind) && !strings.Contains(tags, `orm:"`) {
			continue
		}
		column := snake(name)
		if c := goColumn.FindStringSubmatch(tags); c != nil {
			column = c[1] + c[2]
		}
		t.put(Column{Name: column, Type: kind, Key: name == "ID" || strings.Contains(tags, "primaryKey") || strings.Contains(tags, `xorm:"pk`), Site: site(m[2])})
	}
	for id := range owners {
		if i := t.find(strings.TrimSuffix(id, "_id")); i >= 0 && t.find(id) >= 0 && strings.Contains(t.Columns[i].Type, ".") {
			t.remove(t.Columns[i].Name)
		}
	}
	for i := range t.Columns {
		if to := owners[t.Columns[i].Name]; to != "" && t.Columns[i].To == "" {
			t.Columns[i].To = to
		}
	}
}
