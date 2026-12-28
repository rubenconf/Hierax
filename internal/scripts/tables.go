package scripts

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	changes = regexp.MustCompile(`^(create|createMany|createManyAndReturn|insert|insertOne|insertMany|update|updateOne|updateMany|upsert|delete|deleteOne|deleteMany|destroy|remove|save|softDelete|softRemove|restore|bulkCreate|bulk_create|bulk_update|bulkWrite|findOneAndUpdate|findOneAndDelete|findOneAndReplace|findByIdAndUpdate|findByIdAndDelete|findOrCreate|get_or_create|update_or_create|add|add_all|merge|truncate|increment|decrement|create_user|create_superuser)$`)
	asks    = regexp.MustCompile(`^(find\w*|get|get_\w+|getOne|getMany|getRawMany|select|count|countDocuments|aggregate|groupBy|all|filter|filter_by|exclude|first|last|exists|exist|values|values_list|query|paginate|distinct|order_by|one|one_or_none|latest|annotate|select_related|prefetch_related|in_bulk|iterator|createQueryBuilder|scan|from|scalar|scalars)$`)
	byAlch  = regexp.MustCompile(`^(select|query|select_from|get|get_or_404|get_object_or_404|get_list_or_404|exists|join|outerjoin|insert|update|delete|one_or_404|first_or_404)$`)
	drawn   = regexp.MustCompile(`^(pgTable|mysqlTable|sqliteTable|pgTableCreator|Table)$`)
	isSQL   = regexp.MustCompile(`(?is)^[\s(]*(select\s.*\sfrom|insert\s+(?:ignore\s+|or\s+\w+\s+)?into|update\s+\S+\s+(?:as\s+\w+\s+|\w+\s+)?set|delete\s+from|replace\s+into|truncate\s+table|with\s+\w+\s+as)\s`)
	inSQL   = regexp.MustCompile("(?i)\\b(from|join|into|update|table)\\s+[`\"\\[]?([A-Za-z_][\\w.]*)")
	aModel  = regexp.MustCompile(`(?m)^\s*model\s+(\w+)\s*\{`)
	itsMap  = regexp.MustCompile(`@@map\(\s*(?:name:\s*)?"([^"]+)"`)
	capital = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

func snake(s string) string { return strings.ToLower(capital.ReplaceAllString(s, "${1}_$2")) }

func (p *project) prisma(a File) {
	all := aModel.FindAllStringSubmatchIndex(a.Text, -1)
	for i, m := range all {
		n, end := a.Text[m[2]:m[3]], len(a.Text)
		if i+1 < len(all) {
			end = all[i+1][0]
		}
		table := n
		if t := itsMap.FindStringSubmatch(a.Text[m[1]:end]); t != nil {
			table = t[1]
		}
		used := strings.ToLower(n[:1]) + n[1:]
		p.models[used] = table
		p.sites[used] = a.Path + ":" + strconv.Itoa(1+strings.Count(a.Text[:m[2]], "\n"))
	}
}

func (p *project) tables() {
	for _, r := range sorted(p.files) {
		f := p.files[r]
		for _, n := range sorted(f.classes) {
			c := f.classes[n]
			if t := p.tableOf(c); t != "" {
				p.is[c] = t
			}
		}
		for _, n := range sorted(f.vars) {
			s := f.vars[n]
			for i := s.a; i < min(s.b, s.a+12); i++ {
				if f.k(i) != 'i' {
					continue
				}
				open := f.generic(i) + 1
				if !f.is(open, "(") || f.k(open+1) != 's' {
					continue
				}
				switch name := f.ts[i].t; {
				case drawn.MatchString(name):
					p.named[f.path+"#"+n] = f.ts[open+1].t
				case name == "model" && (f.is(i-1, ".") || f.imports["model"].from == "mongoose") || name == "define" && f.is(i-1, "."):
					p.named[f.path+"#"+n] = many(f.ts[open+1].t)
				}
				break
			}
		}
	}
}

func many(s string) string {
	if s = strings.ToLower(s); strings.HasSuffix(s, "s") {
		return s
	}
	if strings.HasSuffix(s, "y") {
		return s[:len(s)-1] + "ies"
	}
	return s + "s"
}

func (p *project) tableOf(c *class) string {
	f := c.f
	if c.object {
		return ""
	}
	for _, d := range c.decos {
		if !f.is(d, "Entity") && !f.is(d, "Schema") {
			continue
		}
		for i := d + 1; f.is(d+1, "(") && i < f.par[d+1]; i++ {
			if f.k(i) == 's' && (i == d+2 || f.is(i-2, "name") || f.is(i-2, "collection")) {
				return f.ts[i].t
			}
		}
		if f.is(d, "Schema") {
			return many(c.name)
		}
		return snake(c.name)
	}
	if !f.py {
		if p.parentNamed(c, func(s string) bool { return s == "BaseEntity" }) {
			return snake(c.name)
		}
		return ""
	}
	for _, n := range []string{"__tablename__", "db_table"} {
		if s, is := c.attrs[n]; is {
			if t, ok := f.text(s); ok {
				return t
			}
		}
	}
	if s, is := c.attrs["abstract"]; is && f.is(s.a, "True") {
		return ""
	}
	if c.isTable {
		return strings.ToLower(c.name)
	}
	if strings.Contains(f.path, "models") && p.parentNamed(c, func(s string) bool { return s == "Model" || s == "AbstractUser" || s == "AbstractBaseUser" }) {
		app := path.Dir(f.path)
		if path.Base(app) == "models" {
			app = path.Dir(app)
		}
		if p.parentNamed(c, func(s string) bool { return s == "db" }) {
			return snake(c.name)
		}
		return path.Base(app) + "_" + strings.ToLower(c.name)
	}
	return ""
}
