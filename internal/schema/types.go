package schema

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var readers map[string]func(*shapes, file)

func init() {
	readers = map[string]func(*shapes, file){
		".java": (*shapes).braced, ".kt": (*shapes).braced, ".cs": (*shapes).braced, ".ts": (*shapes).braced, ".tsx": (*shapes).braced, ".js": (*shapes).braced, ".mjs": (*shapes).braced, ".go": (*shapes).braced, ".rs": (*shapes).braced,
		".py": (*shapes).pythonTypes, ".php": (*shapes).phpTypes,
	}
}

var (
	declaresType = map[string]*regexp.Regexp{
		".java": regexp.MustCompile(`\b(?:class|record|interface)\s+(\w+)\s*(<[^>{(]*>)?`),
		".kt":   regexp.MustCompile(`\b(?:class|interface)\s+(\w+)\s*(<[^>{(]*>)?`),
		".cs":   regexp.MustCompile(`\b(?:class|record(?:\s+(?:class|struct))?|struct|interface)\s+(\w+)\s*(<[^>{(]*>)?`),
		".ts":   regexp.MustCompile(`\b(?:class|interface|type)\s+(\w+)\s*(<[^>{(]*>)?(?:\s*=)?`),
		".go":   regexp.MustCompile(`\b(\w+)(\[[^\]]*\])?\s+struct\b`),
		".rs":   regexp.MustCompile(`\bstruct\s+(\w+)\s*(<[^>{(]*>)?`),
	}
	upTo      = regexp.MustCompile(`(?:\bextends\s+|\)\s*:\s*|^\s*:\s*)([\w.]+)`)
	zodObject = regexp.MustCompile(`\b(?:const|let)\s+(\w+)\s*(?::[^=]+)?=\s*z\s*\.\s*object\(\s*\{`)
	aParam    = regexp.MustCompile(`\b([A-Za-z]\w*)`)
	renameAll = regexp.MustCompile(`rename_all\s*=\s*"(\w+)"`)
)

func (s *shapes) braced(f file) {
	ext := path.Ext(f.path)
	if ext == ".tsx" || ext == ".js" || ext == ".mjs" {
		ext = ".ts"
	}
	type span struct {
		k        *kind
		from, to int
	}
	var open []span
	for _, m := range declaresType[ext].FindAllStringSubmatchIndex(f.text, -1) {
		k := &kind{name: f.text[m[2]:m[3]], file: f.path}
		if m[4] >= 0 {
			for _, p := range cutTypes(strings.Trim(f.text[m[4]:m[5]], "<>[]")) {
				_, usual, _ := strings.Cut(p.text, "=")
				k.params = append(k.params, strings.TrimSuffix(aParam.FindString(p.text)+"="+strings.TrimSpace(usual), "="))
			}
		}
		at, rest := m[1], f.text[m[1]:]
		if t := strings.TrimLeft(rest, " \n"); strings.HasPrefix(t, "(") && ext != ".rs" && ext != ".go" {
			made, end := inside(rest, strings.IndexByte(rest, '('))
			for _, p := range cutTypes(made) {
				k.fields = append(k.fields, membersOf(ext, p.text)...)
			}
			at += end
			rest = f.text[at:]
		}
		brace, stop := strings.IndexByte(rest, '{'), strings.IndexAny(rest, ";")
		if ext == ".kt" {
			if n := strings.IndexByte(rest, '\n'); n >= 0 && (brace < 0 || n < brace) {
				stop = n
			}
		}
		end := at
		if brace >= 0 && (stop < 0 || brace < stop) {
			if up := upTo.FindStringSubmatch(rest[:brace]); up != nil {
				k.bases = append(k.bases, last(up[1]))
			}
			body, n := inside(rest, brace)
			k.body, end = body, at+n
			k.fields = append(k.fields, membersOf(ext, unnested(ext, body))...)
		}
		if before := f.text[max(0, m[0]-200):m[0]]; ext == ".rs" {
			if all := renameAll.FindStringSubmatch(before[strings.LastIndexAny(before, ";}")+1:]); all != nil && strings.HasPrefix(all[1], "camel") {
				for i := range k.fields {
					k.fields[i].name = lowerFirst(camel(k.fields[i].name))
				}
			}
		}
		s.add(k)
		for _, o := range open {
			if m[0] > o.from && m[0] < o.to {
				named := *k
				named.name = o.k.name + "." + k.name
				s.add(&named)
			}
		}
		open = append(open, span{k, at, end})
	}
	if ext == ".ts" {
		for _, m := range zodObject.FindAllStringSubmatchIndex(f.text, -1) {
			body, _ := inside(f.text, m[1]-1)
			s.add(&kind{name: f.text[m[2]:m[3]], file: f.path, literal: zod(body)})
		}
	}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func unnested(ext, body string) string {
	if ext != ".java" && ext != ".cs" && ext != ".kt" {
		return body
	}
	for {
		m := declaresType[ext].FindStringIndex(body)
		if m == nil {
			return body
		}
		brace := strings.IndexByte(body[m[1]:], '{')
		if stop := strings.IndexByte(body[m[1]:], ';'); brace < 0 || stop >= 0 && stop < brace {
			body = body[:m[0]] + strings.Repeat(" ", m[1]-m[0]) + body[m[1]:]
			continue
		}
		_, end := inside(body[m[1]:], brace)
		body = body[:m[0]] + ";" + body[m[1]+end:]
	}
}

var (
	tsMember = regexp.MustCompile(`^(?:@\w+(?:\([^)]*\))?\s+)*(?:(?:public|readonly|declare|protected)\s+)*["']?([\w-]+)["']?\s*([?!])?\s*:\s*(?s:(.+))$`)
	csMember = regexp.MustCompile(`((?:\[[^\]]*\]\s*)*)public\s+(?:virtual\s+|required\s+|override\s+|new\s+)*([\w.]+(?:<[^{}()]*>)?\??(?:\[\])?\??)\s+(\w+)\s*\{\s*(?:get|set|init)`)
	csMade   = regexp.MustCompile(`^((?:\[[^\]]*\]\s*)*)([\w.]+(?:<.*>)?\??(?:\[\])?\??)\s+(\w+)`)
	goMember = regexp.MustCompile("^(\\w+)(?:\\s*,\\s*\\w+)*\\s+([^`]+?)\\s*(?:`([^`]*)`)?$")
	goInside = regexp.MustCompile("^\\*?([\\w.]+)\\s*(?:`[^`]*`)?$")
	goJSON   = regexp.MustCompile(`(?:json|form):"([^",]*)(,omitempty)?`)
	rsMember = regexp.MustCompile(`(?s)^((?:#\[[^\n]*\]\s*)*)(?:pub(?:\([^)]*\))?\s+)?(?:r#)?(\w+)\s*:\s*(.+)$`)
	rsRename = regexp.MustCompile(`rename\s*=\s*"([^"]+)"`)
	jsonName = regexp.MustCompile(`@(?:field:)?JsonProperty\(\s*(?:value\s*=\s*)?"(\w+)"|\[JsonPropertyName\("(\w+)"\)`)
	ignored  = regexp.MustCompile(`JsonIgnore\b|JsonBackReference|@Exclude\b|@Transient\b`)
	onlyIn   = regexp.MustCompile(`WRITE_ONLY`)
	onlyOut  = regexp.MustCompile(`READ_ONLY`)
)

func membersOf(ext, body string) (r []member) {
	put := func(head, name, typ string, may bool) {
		m := member{name: name, typ: typ, may: may, hidden: ignored.MatchString(head), noOut: onlyIn.MatchString(head), noIn: onlyOut.MatchString(head)}
		if n := jsonName.FindStringSubmatch(head); n != nil {
			m.name = n[1] + n[2]
		}
		r = append(r, m)
	}
	switch ext {
	case ".java":
		for _, p := range cut(body, ";,") {
			head, rest := annotations(afterBlocks(p.text))
			if m := javaField.FindStringSubmatch(rest); m != nil && m[1] != "return" && m[1] != "package" && !strings.Contains(rest, "static ") {
				put(head, m[2], m[1], strings.HasPrefix(m[1], "Optional"))
			}
		}
	case ".kt":
		for _, p := range cut(body, ";\n") {
			head, rest := annotations(p.text)
			if m := kotlinVar.FindStringSubmatch(rest); m != nil {
				put(head, m[1], m[2], strings.Contains(rest, "?"))
			}
		}
	case ".cs":
		for _, m := range csMember.FindAllStringSubmatch(body, -1) {
			put(m[1], lowerFirst(m[3]), m[2], strings.HasSuffix(m[2], "?"))
		}
		if m := csMade.FindStringSubmatch(strings.TrimSpace(body)); m != nil && !strings.ContainsAny(body, "{;") {
			put(m[1], lowerFirst(m[3]), m[2], strings.HasSuffix(m[2], "?"))
		}
	case ".ts", ".tsx", ".js", ".mjs":
		hide := false
		for _, p := range cut(body, ";,\n") {
			if m := tsMember.FindStringSubmatch(p.text); m != nil {
				put(map[bool]string{true: "@Exclude"}[hide]+p.text[:strings.Index(p.text, m[1])], m[1], strings.TrimSpace(strings.SplitN(m[3], " = ", 2)[0]), m[2] == "?")
			}
			hide = strings.HasPrefix(p.text, "@Exclude")
		}
	case ".go":
		for _, p := range cut(body, "\n;") {
			if m := goMember.FindStringSubmatch(p.text); m != nil {
				j := goJSON.FindStringSubmatch(m[3])
				if j == nil {
					j = []string{"", "", ""}
				}
				if c := m[1][0]; j[1] == "-" || c >= 'a' && c <= 'z' || c == '_' {
					continue
				}
				put("", first([]string{"", j[1]}), m[2], j[2] != "")
				if j[1] == "" {
					r[len(r)-1].name = m[1]
				}
			} else if m := goInside.FindStringSubmatch(p.text); m != nil {
				r = append(r, member{typ: m[1], inside: true})
			}
		}
	case ".rs":
		for _, p := range cutTypes(body) {
			if m := rsMember.FindStringSubmatch(p.text); m != nil {
				put("", m[2], m[3], strings.HasPrefix(m[3], "Option"))
				if n := rsRename.FindStringSubmatch(m[1]); n != nil {
					r[len(r)-1].name = n[1]
				}
				r[len(r)-1].hidden = regexp.MustCompile(`serde\([^)]*\bskip\b`).MatchString(m[1])
				r[len(r)-1].inside = strings.Contains(m[1], "flatten")
			}
		}
	}
	return r
}

func afterBlocks(s string) string {
	deep, from := 0, 0
	for i := range len(s) {
		switch s[i] {
		case '{':
			deep++
		case '}':
			if deep--; deep == 0 {
				from = i + 1
			}
		}
	}
	return strings.TrimSpace(s[from:])
}

func annotations(s string) (head, rest string) {
	rest = strings.TrimSpace(s)
	for {
		m := annotation.FindStringSubmatchIndex(rest)
		if m == nil || m[0] != 0 {
			return head, rest
		}
		end := m[1]
		if m[4] >= 0 {
			_, end = inside(rest, m[1]-1)
		}
		head += rest[:end] + " "
		rest = strings.TrimSpace(rest[end:])
	}
}

var zodKind = regexp.MustCompile(`z\s*\.\s*(?:coerce\s*\.\s*)?(\w+)\(`)

func zod(body string) *Shape {
	r := &Shape{Kind: "object"}
	for _, p := range cut(body, ",") {
		k := aKey.FindStringSubmatch(p.text)
		if k == nil {
			continue
		}
		f := Shape{Name: k[1] + k[2], May: strings.Contains(k[3], ".optional()") || strings.Contains(k[3], ".nullish()")}
		if m := zodKind.FindStringSubmatchIndex(k[3]); m != nil {
			args, _ := inside(k[3], m[1]-1)
			switch what := k[3][m[2]:m[3]]; what {
			case "object":
				if in := strings.IndexByte(args, '{'); in >= 0 {
					x, _ := inside(args, in)
					f.Kind, f.Fields = "object", zod(x).Fields
				}
			case "array":
				f = Shape{Name: f.Name, May: f.May, Many: true}
				if in := zodKind.FindStringSubmatch(args); in != nil {
					f.Kind = basics[in[1]]
				}
			case "enum", "literal", "nativeEnum":
				f.Kind = "text"
			case "record":
				f.Kind = "object"
			default:
				f.Kind = basics[strings.ToLower(what)]
			}
		}
		r.Fields = append(r.Fields, f)
	}
	return r
}

var (
	pyAnnotated  = regexp.MustCompile(`^(\w+)\s*:\s*(?s:([^=]+?))\s*(?:=\s*(?s:(.*)))?$`)
	pySerializer = regexp.MustCompile(`^(\w+)\s*=\s*(?:\w+\.)?(\w*(?:Field|Serializer))\((?s:(.*))\)$`)
	pyMetaFields = regexp.MustCompile(`(?s)class Meta\b.*?\bfields\s*=\s*[(\[](.*?)[)\]]`)
	pyReadOnly   = regexp.MustCompile(`(?s)\bread_only_fields\s*=\s*[(\[](.*?)[)\]]`)
	pyWord       = regexp.MustCompile(`["'](\w+)["']`)
)

func (s *shapes) pythonTypes(f file) {
	for _, m := range pyClass.FindAllStringSubmatchIndex(f.text, -1) {
		end := len(f.text)
		if n := regexp.MustCompile(`\n[^\s)]`).FindStringIndex(f.text[m[1]:]); n != nil {
			end = m[1] + n[0]
		}
		k := s.add(&kind{name: f.text[m[2]:m[3]], file: f.path, body: f.text[m[1]:end]})
		if m[4] >= 0 {
			for _, b := range strings.Split(f.text[m[4]:m[5]], ",") {
				if b = last(b); !strings.Contains(b, "=") && b != "" {
					k.bases = append(k.bases, b)
				}
			}
		}
		indent := regexp.MustCompile(`\n([ \t]+)\S`).FindStringSubmatch(k.body)
		if indent == nil {
			continue
		}
		for _, p := range cut(k.body, "\n") {
			if !strings.HasSuffix(k.body[:p.at], "\n"+indent[1]) || strings.HasPrefix(p.text, "_") {
				continue
			}
			if x := pySerializer.FindStringSubmatch(p.text); x != nil {
				k.fields = append(k.fields, member{name: x[1], typ: x[2], may: strings.Contains(x[3], "required=False"), noOut: strings.Contains(x[3], "write_only=True"),
					noIn: strings.Contains(x[3], "read_only=True") || x[2] == "SerializerMethodField"})
			} else if x := pyAnnotated.FindStringSubmatch(p.text); x != nil && !strings.Contains(p.text, "ClassVar") {
				k.fields = append(k.fields, member{name: x[1], typ: x[2], may: x[3] != "" && !strings.HasPrefix(x[3], "Field(") || strings.Contains(x[3], "default"), hidden: strings.HasPrefix(x[3], "Relationship") || x[1] == "model_config"})
			}
		}
		if x := pyMetaFields.FindStringSubmatch(k.body); x != nil {
			readOnly := first(pyReadOnly.FindStringSubmatch(k.body))
			for _, w := range pyWord.FindAllStringSubmatch(x[1], -1) {
				only := strings.Contains(readOnly, `'`+w[1]+`'`) || strings.Contains(readOnly, `"`+w[1]+`"`) || w[1] == "id"
				if i := slices.IndexFunc(k.fields, func(m member) bool { return m.name == w[1] }); i >= 0 {
					k.fields[i].noIn = k.fields[i].noIn || only
				} else {
					k.fields = append(k.fields, member{name: w[1], shape: &Shape{}, noIn: only})
				}
			}
		}
	}
}

var (
	phpClass  = regexp.MustCompile(`(?m)^\s*(?:(?:final|abstract|readonly)\s+)*class\s+(\w+)(?:\s+extends\s+([\w\\]+))?[^{]*\{`)
	phpRules  = regexp.MustCompile(`function\s+rules\s*\([^)]*\)[^{]*\{`)
	phpArray  = regexp.MustCompile(`function\s+toArray\s*\([^)]*\)[^{]*\{`)
	phpReturn = regexp.MustCompile(`\breturn\s+(\[|array\()`)
)

func (s *shapes) phpTypes(f file) {
	for _, m := range phpClass.FindAllStringSubmatchIndex(f.text, -1) {
		body, _ := inside(f.text, m[1]-1)
		k := &kind{name: f.text[m[2]:m[3]], file: f.path, body: body}
		if m[4] >= 0 {
			k.bases = []string{last(f.text[m[4]:m[5]])}
		}
		for _, find := range []*regexp.Regexp{phpRules, phpArray} {
			at := find.FindStringIndex(body)
			if at == nil {
				continue
			}
			does, _ := inside(body, at[1]-1)
			back := phpReturn.FindStringSubmatchIndex(does)
			if back == nil {
				continue
			}
			array, _ := inside(does, back[3]-1)
			if find == phpRules {
				k.literal = writtenRules(array)
			} else {
				k.literal = s.literal("["+array+"]", nil, 3)
			}
		}
		s.add(k)
	}
}

func writtenRules(array string) *Shape {
	r := &Shape{Kind: "object"}
	defer r.lists()
	for _, p := range cut(array, ",") {
		k := regexp.MustCompile(`^["']([\w.*-]+)["']\s*=>\s*(?s:(.*))$`).FindStringSubmatch(p.text)
		if k == nil {
			continue
		}
		at := r
		steps := strings.Split(k[1], ".")
		for i, step := range steps {
			if step == "*" {
				at.Many = true
				if at.Kind == "list" {
					at.Kind = ""
				}
				if i == len(steps)-1 {
					at.Kind = ruleKind(k[2])
				}
				continue
			}
			j := slices.IndexFunc(at.Fields, func(f Shape) bool { return f.Name == step })
			if j < 0 {
				j = len(at.Fields)
				at.Fields = append(at.Fields, Shape{Name: step})
			}
			if at.Kind = "object"; i == len(steps)-1 {
				at.Fields[j].Kind = ruleKind(k[2])
				at.Fields[j].May = !strings.Contains(strings.ToLower(k[2]), "required")
				at.Fields[j].Many = at.Fields[j].Kind == "list"
			}
			at = &at.Fields[j]
		}
	}
	return r
}

func (x *Shape) lists() {
	if x.Kind == "list" {
		x.Kind = ""
	}
	for i := range x.Fields {
		x.Fields[i].lists()
	}
}

var ruleWord = regexp.MustCompile(`\b(string|email|url|uuid|integer|numeric|decimal|boolean|bool|date|file|image|mimes|array|json|alpha\w*|password|Password|date_format|in|regex)\b`)

func ruleKind(rule string) string {
	switch w := ruleWord.FindString(rule); w {
	case "array":
		return "list"
	case "password", "Password", "in", "regex", "date_format":
		return "text"
	default:
		return basics[strings.ToLower(w)]
	}
}
