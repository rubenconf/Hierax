package schema

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	inAddress  = regexp.MustCompile(`[{:<]([A-Za-z_]\w*)`)
	springBody = regexp.MustCompile(`@RequestBody\b`)
	springAsk  = regexp.MustCompile(`@RequestParam\b(?:\(([^)]*)\))?`)
	quoted     = regexp.MustCompile(`["'](\w+)["']`)
	nestBody   = regexp.MustCompile(`^@Body\(\s*(?:["'](\w+)["'])?[^)]*\)\s*\w+\??\s*:\s*(?s:(.+))$`)
	nestQuery  = regexp.MustCompile(`^@Query\(\s*(?:["'](\w+)["'])?[^)]*\)\s*(\w+)\??\s*(?::\s*(?s:(.+)))?$`)
	csBody     = regexp.MustCompile(`^(\[FromBody[^\]]*\]\s*)?(?:\[[^\]]*\]\s*)*([\w.]+(?:<.*>)?\??)\s+(\w+)`)
	receives   = regexp.MustCompile(`\b(?:receive|receiveNotNull|bodyAsClass|bodyAs|body|bodyValidator)<([\w.<>?]+)>\(`)
	goBinds    = regexp.MustCompile(`\.(?:ShouldBind\w*|Bind\w*|BodyParser|Decode\w*|Unmarshal)\((?:[^&()]*,\s*)?&?(\w+)\)`)
	goOwnBind  = regexp.MustCompile(`\b(\w+)\.Bind\(\w+\)`)
	goMade     = `\b%s\s*:=\s*(?:&?(\w+)\{|New(\w+)\()`
	goGives    = regexp.MustCompile(`\.(?:JSON|IndentedJSON|PureJSON)\(\s*(?:http\.)?(StatusOK|StatusCreated|StatusAccepted|2\d\d)\s*,\s*|\bEncode\(\s*`)
	rsTakes    = regexp.MustCompile(`(?:^|::)(?:Json|Form)<(?s:(.+))>\s*$`)
	jsBody     = regexp.MustCompile(`\b(?:req|request|ctx\.request|c\.req)\.body((?:\??\.\w+)+)`)
	jsBodyOut  = regexp.MustCompile(`\{([^{}]*)\}\s*(?::[^=;]+)?=\s*(?:await\s+)?(?:(?:req|request|ctx\.request)\.body((?:\??\.\w+)*)|(?:req|request|c\.req)\.json\(\))`)
	jsQuery    = regexp.MustCompile(`\b(?:req|request|ctx)\.query\.(\w+)`)
	jsGives    = regexp.MustCompile(`\.json\(\s*|\breturn\s+(\{|(?:await\s+)?[\w.]+\()`)
	zodHere    = regexp.MustCompile(`\bz\s*\.\s*object\(\s*\{`)
	zodUsed    = regexp.MustCompile(`\b(\w+)\s*\.\s*(?:parse|safeParse|parseAsync|safeParseAsync)\(\s*(?:await\s+)?(?:req|request|body|ctx)\b`)
	pyModelIs  = regexp.MustCompile(`\bresponse_model\s*=\s*([\w.\[\], |]+?)\s*(?:,|\)\s*$|\n)`)
	pyData     = regexp.MustCompile(`\brequest\.(?:data|POST|form|json|get_json\([^)]*\))(?:\.get\(\s*|\[\s*)["'](\w+)["']`)
	pyArgs     = regexp.MustCompile(`\b(?:request|self\.request)\.(?:query_params|GET|args)(?:\.get\(\s*|\[\s*)["'](\w+)["']`)
	pyGives    = regexp.MustCompile(`\breturn\s+(?:\w+\.)?(?:Response|JsonResponse|jsonify|JSONResponse)?\s*(\(\s*)?`)
	pyIsForm   = regexp.MustCompile(`\bserializer_class\s*=\s*(\w+)`)
	phpAsks    = regexp.MustCompile(`\$(?:this->)?request->(?:input|get|post|string|str|integer|boolean|float|date|file|json|enum)\(\s*["'](\w+)["']|\brequest\(\s*["'](\w+)["']\s*[,)]|\$_POST\[\s*["'](\w+)["']`)
	phpOnly    = regexp.MustCompile(`->only\(\s*(?s:(.*?))\)`)
	phpChecks  = regexp.MustCompile(`(?:->validate\(\s*(?:\$\w+\s*,\s*)?|Validator::make\([^,]+,\s*)(\[)`)
	phpGet     = regexp.MustCompile(`\$_GET\[\s*["'](\w+)["']|->query\(\s*["'](\w+)["']`)
	phpGives   = regexp.MustCompile(`\breturn\s+(?:response\(\)->json\(\s*|Response::json\(\s*|new\s+JsonResponse\(\s*)?|\bjson_encode\(\s*`)
	javaMade   = regexp.MustCompile(`(?:new\s+ResponseEntity\s*(?:<([^()]*)>)?\s*\(\s*|ResponseEntity\.ok\(\s*|\.body\(\s*|\breturn\s+)`)
	javaPuts   = regexp.MustCompile(`\b(?:put|of|entry)\(\s*"(\w+)"\s*,\s*`)
	csGives    = regexp.MustCompile(`\b(?:Ok|Created|Json|CreatedAtAction|CreatedAtRoute)\(\s*`)
	noAnswer   = regexp.MustCompile(`(?i)NO_CONTENT|NOT_FOUND|CONFLICT|BAD_REQUEST|UNAUTHORIZED|FORBIDDEN|CustomErrorType|Error`)
	aService   = regexp.MustCompile(`(?i)(service|repository|mediator|manager|context|token|logger|request|response|session|pool|state|client|builder|principal)$`)
	takesBody  = regexp.MustCompile(`POST|PUT|PATCH|DELETE|ANY`)
)

func (s *shapes) exchange(a Ask) (e Exchange) {
	f, ok := s.function(a)
	if !ok {
		return e
	}
	in, out := map[string]func(*function, *Exchange, Ask){
		".java": s.springIn, ".kt": s.springIn, ".cs": s.csharpIn, ".py": s.pythonIn, ".go": s.goIn, ".rs": s.rustIn, ".php": s.phpIn,
	}[path.Ext(f.file)], map[string]func(*function, *Exchange){
		".java": s.springOut, ".kt": s.springOut, ".cs": s.csharpOut, ".py": s.pythonOut, ".go": s.goOut, ".rs": s.rustOut, ".php": s.phpOut,
	}[path.Ext(f.file)]
	if in == nil {
		in, out = s.scriptIn, s.scriptOut
	}
	in(&f, &e, a)
	out(&f, &e)
	if !takesBody.MatchString(a.Method) || e.In != nil && !e.In.says() {
		e.In = nil
	}
	if e.Out != nil && !e.Out.says() {
		e.Out = nil
	}
	return e
}

func (e *Exchange) takes(x Shape) { e.In = &x }
func (e *Exchange) gives(x Shape) {
	if e.Out == nil || !e.Out.says() {
		e.Out = &x
	}
}

func (e *Exchange) asks(name, kind string, may bool) {
	if name != "" && !slices.ContainsFunc(e.Query, func(x Shape) bool { return x.Name == name }) {
		e.Query = append(e.Query, Shape{Name: name, Kind: kind, May: may})
	}
}

func (e *Exchange) named(steps ...string) {
	if e.In == nil {
		e.In = &Shape{Kind: "object"}
	}
	at := e.In
	for _, n := range steps {
		i := slices.IndexFunc(at.Fields, func(x Shape) bool { return x.Name == n })
		if i < 0 {
			i = len(at.Fields)
			at.Fields = append(at.Fields, Shape{Name: n})
		}
		if at.Kind == "" {
			at.Kind = "object"
		}
		at = &at.Fields[i]
	}
}

func (s *shapes) springIn(f *function, e *Exchange, _ Ask) {
	for _, p := range cutTypes(f.params) {
		head, rest := annotations(p.text)
		typ, name := "", ""
		if n, t, is := strings.Cut(rest, ":"); is && path.Ext(f.file) == ".kt" {
			typ, name = strings.TrimSpace(t), strings.TrimSpace(n)
		} else if i := strings.LastIndexByte(rest, ' '); i > 0 {
			typ, name = strings.TrimSpace(strings.TrimPrefix(rest[:i], "final ")), rest[i+1:]
		}
		if springBody.MatchString(head) {
			e.takes(s.of(typ, f.file, false, deepest, nil))
		} else if m := springAsk.FindStringSubmatch(head); m != nil {
			if n := quoted.FindStringSubmatch(m[1]); n != nil {
				name = n[1]
			}
			e.asks(name, s.of(typ, f.file, false, 0, nil).Kind, strings.Contains(m[1], "false") || strings.Contains(m[1], "defaultValue"))
		}
	}
	if m := receives.FindStringSubmatch(f.body); m != nil {
		e.takes(s.of(m[1], f.file, false, deepest, nil))
	}
}

func (s *shapes) springOut(f *function, e *Exchange) {
	if f.gives != "" {
		if x := s.of(strings.ReplaceAll(f.gives, "?>", ">"), f.file, true, deepest, nil); x.says() {
			e.gives(x)
			return
		}
	}
	for _, m := range javaMade.FindAllStringSubmatchIndex(f.body, -1) {
		end := m[1] + statement(f.body[m[1]:])
		if noAnswer.MatchString(f.body[m[0]:end]) {
			continue
		}
		if m[2] >= 0 && f.body[m[2]:m[3]] != "" {
			if x := s.of(f.body[m[2]:m[3]], f.file, true, deepest, nil); x.says() {
				e.gives(x)
				return
			}
		}
		if args := cut(f.body[m[1]:end], ","); len(args) > 0 {
			if x := s.expression(args[0].text, f, deepest); x.says() {
				e.gives(x)
				return
			}
		}
	}
	r := Shape{Kind: "object"}
	for _, m := range javaPuts.FindAllStringSubmatchIndex(f.body, -1) {
		v := s.value(f.body[m[1]:m[1]+statement(f.body[m[1]:])], f, deepest-1)
		v.Name = f.body[m[2]:m[3]]
		r.Fields = append(r.Fields, v)
	}
	if len(r.Fields) > 0 {
		e.gives(r)
	}
}

func (s *shapes) csharpIn(f *function, e *Exchange, a Ask) {
	for _, p := range cutTypes(f.params) {
		m := csBody.FindStringSubmatch(p.text)
		if m == nil || strings.Contains(p.text, "[FromServices]") {
			continue
		}
		x := s.of(m[2], f.file, false, deepest, nil)
		switch {
		case m[1] != "", len(x.Fields) > 0 && !aService.MatchString(m[2]) && !strings.Contains(p.text, "FromQuery"):
			e.takes(x)
		case strings.Contains(p.text, "FromQuery"), a.Method == "GET" && x.Kind != m[2] && x.Fields == nil && !strings.Contains(a.Path, "{"+m[3]):
			e.asks(m[3], x.Kind, x.May)
		}
	}
}

func (s *shapes) csharpOut(f *function, e *Exchange) {
	if x := s.of(f.gives, f.file, true, deepest, nil); x.says() && x.Kind != "IActionResult" {
		e.gives(x)
		return
	}
	for _, m := range csGives.FindAllStringIndex(f.body, -1) {
		if args := cut(f.body[m[1]:m[1]+statement(f.body[m[1]:])], ","); len(args) > 0 {
			e.gives(s.value(args[len(args)-1].text, f, deepest))
		}
	}
}

func (s *shapes) scriptIn(f *function, e *Exchange, _ Ask) {
	for _, p := range cutTypes(f.params) {
		if m := nestBody.FindStringSubmatch(p.text); m != nil {
			x := s.of(m[2], f.file, false, deepest, nil)
			if m[1] != "" {
				x.Name = m[1]
				x = Shape{Kind: "object", Fields: []Shape{x}}
			}
			e.takes(x)
		} else if m := nestQuery.FindStringSubmatch(p.text); m != nil {
			if m[1] != "" {
				e.asks(m[1], s.of(m[3], f.file, false, 0, nil).Kind, true)
			} else {
				for _, x := range s.of(m[3], f.file, false, 1, nil).Fields {
					e.asks(x.Name, x.Kind, x.May)
				}
			}
		}
	}
	if m := zodUsed.FindStringSubmatch(f.body); m != nil {
		if k := s.find(m[1], f.file); k != nil && k.literal != nil {
			e.takes(*k.literal)
			return
		}
	}
	if m := zodHere.FindStringIndex(f.body); m != nil {
		body, _ := inside(f.body, m[1]-1)
		e.takes(*zod(body))
		return
	}
	for _, m := range jsBody.FindAllStringSubmatch(f.body, -1) {
		e.named(strings.FieldsFunc(m[1], func(c rune) bool { return c == '.' || c == '?' })...)
	}
	for _, m := range jsBodyOut.FindAllStringSubmatch(f.body, -1) {
		under := strings.FieldsFunc(m[2], func(c rune) bool { return c == '.' || c == '?' })
		for _, p := range cut(m[1], ",") {
			if n := aParam.FindString(p.text); n != "" && !strings.HasPrefix(p.text, "...") {
				e.named(append(slices.Clone(under), n)...)
			}
		}
	}
	for _, m := range jsQuery.FindAllStringSubmatch(f.body, -1) {
		e.asks(m[1], "", true)
	}
}

func (s *shapes) scriptOut(f *function, e *Exchange) {
	if f.gives != "" {
		if x := s.of(f.gives, f.file, true, deepest, nil); x.says() {
			e.gives(x)
			return
		}
	}
	for _, m := range jsGives.FindAllStringSubmatchIndex(f.body, -1) {
		at := m[1]
		if m[2] >= 0 {
			at = m[2]
		}
		around := f.body[max(0, m[0]-30):m[0]]
		if value := f.body[at : at+statement(f.body[at:])]; !regexp.MustCompile(`status\(\s*[45]`).MatchString(around) && !strings.Contains(value, "error") {
			e.gives(s.value(value, f, deepest))
		}
	}
}

func (s *shapes) pythonIn(f *function, e *Exchange, a Ask) {
	inPath := map[string]bool{}
	for _, m := range inAddress.FindAllStringSubmatch(a.Path, -1) {
		inPath[m[1]] = true
	}
	for _, p := range cutTypes(f.params) {
		m := pyAnnotated.FindStringSubmatch(p.text)
		if m == nil || inPath[m[1]] || strings.Contains(p.text, "Depends") || strings.HasSuffix(m[2], "Dep") {
			continue
		}
		x := s.of(m[2], f.file, false, deepest, nil)
		if len(x.Fields) > 0 && takesBody.MatchString(a.Method) {
			e.takes(x)
		} else if strings.Contains(m[3], "Body(") {
			x.Name = m[1]
			if e.In == nil {
				e.In = &Shape{Kind: "object"}
			}
			e.In.Fields = append(e.In.Fields, x)
		} else if x.Fields == nil && (basics[strings.ToLower(last(aWord.FindString(m[2])))] != "" || strings.Contains(m[3], "Query(")) {
			e.asks(m[1], x.Kind, m[3] != "" || x.May)
		}
	}
	for _, m := range pyData.FindAllStringSubmatch(f.body, -1) {
		e.named(m[1])
	}
	for _, m := range pyArgs.FindAllStringSubmatch(f.body, -1) {
		e.asks(m[1], "", true)
	}
	if k := s.serializer(f); k != nil && strings.Contains(f.body, "data=") {
		x := s.object(k, false, deepest, nil)
		if e.In != nil && len(e.In.Fields) == 1 && e.In.Fields[0].Fields == nil {
			x.Name = e.In.Fields[0].Name
			x = Shape{Kind: "object", Fields: []Shape{x}}
		}
		e.takes(x)
	}
}

func (s *shapes) serializer(f *function) *kind {
	if f.class == nil {
		return nil
	}
	if m := pyIsForm.FindStringSubmatch(f.class.body); m != nil {
		return s.find(m[1], f.file)
	}
	return nil
}

func (s *shapes) pythonOut(f *function, e *Exchange) {
	if m := pyModelIs.FindStringSubmatch(f.before); m != nil {
		e.gives(s.of(m[1], f.file, true, deepest, nil))
		return
	}
	if f.gives != "" {
		if x := s.of(f.gives, f.file, true, deepest, nil); x.says() {
			e.gives(x)
			return
		}
	}
	if k := s.serializer(f); k != nil && strings.Contains(f.body, "serializer.data") {
		x := s.object(k, true, deepest, nil)
		x.Many = strings.Contains(f.body, "many=True")
		e.gives(x)
		return
	}
	for _, m := range pyGives.FindAllStringIndex(f.body, -1) {
		value := f.body[m[1] : m[1]+statement(f.body[m[1]:])]
		if x := s.value(value, f, deepest); len(x.Fields) > 0 {
			e.gives(x)
		}
	}
}

func (s *shapes) goIn(f *function, e *Exchange, _ Ask) {
	name := first(goBinds.FindStringSubmatch(f.body))
	if own := goOwnBind.FindStringSubmatch(f.body); own != nil && f.typeOf(name) == "" && !strings.Contains(f.params, own[1]+" ") {
		name = own[1]
	}
	if name == "" {
		return
	}
	if m := regexp.MustCompile(`\bvar\s+` + name + `\s+(struct\s*\{)`).FindStringSubmatchIndex(f.body); m != nil {
		_, end := inside(f.body, m[3]-1)
		e.takes(s.of(f.body[m[2]:end], f.file, false, deepest, nil))
	} else if t := f.typeOf(name); t != "" {
		e.takes(s.of(t, f.file, false, deepest, nil))
	} else if m := regexp.MustCompile(strings.Replace(goMade, "%s", name, 1)).FindStringSubmatch(f.body); m != nil {
		e.takes(s.of(m[1]+m[2], f.file, false, deepest, nil))
	}
}

func (s *shapes) goOut(f *function, e *Exchange) {
	for _, m := range goGives.FindAllStringIndex(f.body, -1) {
		e.gives(s.value(f.body[m[1]:m[1]+statement(f.body[m[1]:])], f, deepest))
	}
}

func (s *shapes) rustIn(f *function, e *Exchange, _ Ask) {
	for _, p := range cutTypes(f.params) {
		if i := strings.LastIndex(p.text, "): "); i >= 0 || strings.Contains(p.text, ":") {
			t := p.text[strings.Index(p.text, ":")+1:]
			if i >= 0 {
				t = p.text[i+3:]
			}
			if m := rsTakes.FindStringSubmatch(strings.TrimSpace(t)); m != nil {
				e.takes(s.of(m[1], f.file, false, deepest, nil))
			}
		}
	}
}

func (s *shapes) rustOut(f *function, e *Exchange) {
	if strings.Contains(f.gives, "Json<") {
		e.gives(s.of(f.gives, f.file, true, deepest, nil))
		return
	}
	for _, m := range regexp.MustCompile(`\.json\(\s*&?|\bJson\(\s*`).FindAllStringIndex(f.body, -1) {
		e.gives(s.value(f.body[m[1]:m[1]+statement(f.body[m[1]:])], f, deepest))
	}
}

func (s *shapes) phpIn(f *function, e *Exchange, _ Ask) {
	for _, p := range cut(f.params, ",") {
		if w := strings.Fields(p.text); len(w) > 1 {
			if k := s.find(last(w[len(w)-2]), f.file); k != nil {
				for up := k; up != nil && e.In == nil; {
					if up.literal != nil && strings.Contains(up.body, "function rules") {
						e.takes(*up.literal)
					}
					if len(up.bases) == 0 || up.bases[0] == up.name {
						break
					}
					up = s.find(up.bases[0], up.file)
				}
			}
		}
	}
	if m := phpChecks.FindStringSubmatchIndex(f.body); m != nil {
		array, _ := inside(f.body, m[2])
		e.takes(*writtenRules(array))
	}
	if e.In != nil {
		return
	}
	for _, m := range phpAsks.FindAllStringSubmatch(f.body, -1) {
		e.named(m[1] + m[2] + m[3])
	}
	for _, m := range phpOnly.FindAllStringSubmatch(f.body, -1) {
		for _, n := range quoted.FindAllStringSubmatch(m[1], -1) {
			e.named(n[1])
		}
	}
	for _, m := range phpGet.FindAllStringSubmatch(f.body, -1) {
		e.asks(m[1]+m[2], "", true)
	}
}

func (s *shapes) phpOut(f *function, e *Exchange) {
	if x := s.of(f.gives, f.file, true, deepest, nil); len(x.Fields) > 0 {
		e.gives(x)
		return
	}
	for _, m := range phpGives.FindAllStringIndex(f.body, -1) {
		e.gives(s.value(f.body[m[1]:m[1]+statement(f.body[m[1]:])], f, deepest))
	}
}

func (x Shape) Text() string {
	var b strings.Builder
	x.write(&b, "")
	return b.String()
}

func (x Shape) write(b *strings.Builder, indent string) {
	if x.Many {
		b.WriteString("[")
	}
	if len(x.Fields) == 0 {
		b.WriteString(map[bool]string{true: "?", false: x.Kind}[x.Kind == ""])
	} else {
		b.WriteString("{\n")
		for i, f := range x.Fields {
			b.WriteString(indent + "  \"" + f.Name + "\"" + map[bool]string{true: "?"}[f.May] + ": ")
			f.write(b, indent+"  ")
			if i < len(x.Fields)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "}")
	}
	if x.Many {
		b.WriteString("]")
	}
}
