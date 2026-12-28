package schema

import (
	"cmp"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/folders"
)

type Shape struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Many   bool    `json:"many"`
	May    bool    `json:"may"`
	Fields []Shape `json:"fields,omitempty"`
}

type Exchange struct {
	Query []Shape `json:"query,omitempty"`
	In    *Shape  `json:"in,omitempty"`
	Out   *Shape  `json:"out,omitempty"`
}

type Ask struct {
	Method, Path string
	Route, Site  string
}

const (
	deepest    = 5
	mostFields = 60
)

type shapes struct {
	types map[string][]*kind
	files map[string]string

	answers map[string][]answer
	inside  []*kind
}

type kind struct {
	name, file string
	params     []string
	bases      []string
	fields     []member
	literal    *Shape
	body       string
}

type member struct {
	name, typ      string
	may            bool
	noIn, noOut    bool
	shape          *Shape
	inside, hidden bool
}

func Exchanges(root fs.FS, asks []Ask) (r []Exchange) {
	r = make([]Exchange, len(asks))
	s := &shapes{types: map[string][]*kind{}, files: map[string]string{}, answers: map[string][]answer{}}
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
		if !d.Type().IsRegular() || readers[path.Ext(p)] == nil || noFile.MatchString(p) || err != nil || info.Size() > maxFile>>2 {
			return nil
		}
		if b, err := fs.ReadFile(root, p); err == nil {
			f := file{p, strings.ReplaceAll(string(b), "\r\n", "\n")}
			f.text = uncommented(f)
			s.files[p] = f.text
			readers[path.Ext(p)](s, f)
			s.functions(f)
		}
		return nil
	})
	for i, a := range asks {
		func() {
			defer func() { recover() }()
			r[i] = s.exchange(a)
		}()
	}
	return r
}

func (s *shapes) add(k *kind) *kind {
	s.types[k.name] = append(s.types[k.name], k)
	return k
}

func (s *shapes) find(name, from string) (best *kind) {
	most := -1
	for _, k := range s.types[name] {
		near := 0
		for near < min(len(k.file), len(from)) && k.file[near] == from[near] {
			near++
		}
		if k.file == from {
			near += 1000
		}
		if near > most {
			best, most = k, near
		}
	}
	return best
}

var (
	basics = map[string]string{}
	wraps  = words(`ResponseEntity HttpEntity Mono Promise Task ValueTask ActionResult Json Result Option Optional Annotated Box Arc Observable Awaitable ApiResponse Form JsonResult Ok Created Some Partial Readonly Mapped Nullable CompletableFuture Response JSONResponse HttpResult Depends NonNull Required IResult`)
	lists  = words(`List Set Vec Array Iterable Collection IEnumerable IList ICollection IReadOnlyList IReadOnlyCollection Sequence Flux Seq ArrayList MutableList HashSet Tuple QuerySet AsyncIterable`)
	loose  = words(`Map HashMap Dictionary IDictionary Dict Record BTreeMap object JSONObject JsonNode Object Any any unknown Value MutableMap Mapping JObject dynamic`)
	aWord  = regexp.MustCompile(`^[\w.:$]+`)
)

func words(s string) map[string]bool {
	r := map[string]bool{}
	for _, w := range strings.Fields(s) {
		r[w], r[strings.ToLower(w)] = true, true
	}
	return r
}

func init() {
	for k, names := range map[string]string{
		"text":          `string str char character charfield textfield slugfield emailfield urlfield uuid uuidfield uuid4 email emailstr url httpurl anyurl anyhttpurl uri guid charsequence bytes secretstr choicefield alpha regex`,
		"number":        `int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 i8 i16 i32 i64 u8 u16 u32 u64 usize isize f32 f64 integer long short byte float float32 float64 double decimal decimalfield bigdecimal biginteger bigint number numeric integerfield floatfield positiveint`,
		"true or false": `bool boolean booleanfield nullbooleanfield`,
		"date":          `date datetime datetimefield datefield datetimeoffset dateonly localdate localdatetime zoneddatetime offsetdatetime instant timestamp timestamptz naivedatetime naivedate time carbon`,
		"file":          `file multipartfile iformfile uploadfile uploadedfile image filefield imagefield mimes`,
	} {
		for _, n := range strings.Fields(names) {
			basics[n] = k
		}
	}
}

func (s *shapes) of(t, from string, out bool, deep int, with map[string]string) Shape {
	t, may := bare(t)
	if x := with[t]; x != "" && x != t {
		return s.of(x, from, out, deep, nil).orNothing(may)
	}
	many := func(of string) Shape {
		r := s.of(of, from, out, deep, with)
		if r.Many {
			r = Shape{Kind: "object"}
		}
		r.Many, r.May = true, may
		return r
	}
	switch {
	case t == "":
		return Shape{May: may}
	case strings.HasPrefix(t, "[]"):
		return many(t[2:])
	case strings.HasSuffix(t, "[]"):
		return many(strings.Trim(t[:len(t)-2], "()"))
	case strings.HasPrefix(t, "map["):
		return Shape{Kind: "object", May: may}
	case strings.HasPrefix(t, "{"), strings.HasPrefix(t, "struct"):
		body, _ := inside(t, strings.Index(t, "{"))
		r := s.object(&kind{file: from, fields: membersOf(path.Ext(from), body)}, out, deep, with)
		r.May = may
		return r
	}
	name, args := typeAndArgs(t)
	short := name[strings.LastIndexAny(name, ".:")+1:]
	k := s.find(name, from)
	if k == nil {
		k = s.find(short, from)
	}
	basic := basics[strings.ToLower(short)]
	if k != nil && (basic == "" || k.file == from) {
		return s.declared(k, short, args, out, deep, with).orNothing(may)
	}
	switch {
	case basic != "":
		return Shape{Kind: basic, May: may}
	case (lists[short] || wraps[short]) && len(args) == 0:
		return Shape{Many: lists[short], May: may}
	case lists[short]:
		return many(args[0].text)
	case wraps[short]:
		return s.of(args[0].text, from, out, deep, with).orNothing(may || strings.HasPrefix(short, "Option"))
	case loose[short]:
		return Shape{Kind: "object", May: may}
	case strings.Contains(t, "|") && strings.ContainsAny(t, `"'`):
		return Shape{Kind: "text", May: may}
	case strings.Contains(t, "|"), strings.HasSuffix(short, "Field"), strings.Contains(short, "ActionResult"):
		return Shape{May: may}
	case short == "void" || short == "None" || short == "Void" || short == "Unit" || t == "()":
		return Shape{Kind: "nothing"}
	}
	return Shape{Kind: short, May: may}
}

func (r Shape) orNothing(may bool) Shape {
	r.May = r.May || may
	return r
}

func bare(t string) (bare string, may bool) {
	t = strings.TrimSpace(t)
	for _, end := range []string{"| null", "|null", "| undefined", "| None", "|None", "?", "!"} {
		if x := strings.TrimSpace(strings.TrimSuffix(t, end)); x != t && x != "" {
			t, may = x, may || end != "!"
		}
	}
	t = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(t, "null |"), "None |"))
	return strings.TrimRight(strings.TrimLeft(t, "&*?'\" "), "'\" "), may
}

func typeAndArgs(t string) (name string, args []part) {
	name = aWord.FindString(t)
	rest := t[len(name):]
	switch end := strings.LastIndex(rest, ">"); {
	case strings.HasPrefix(rest, "<") && end > 0:
		args = cutTypes(rest[1:end])
	case strings.HasPrefix(rest, "["):
		x, _ := inside(rest, 0)
		args = cutTypes(x)
	}
	return name, args
}

func (s *shapes) declared(k *kind, short string, args []part, out bool, deep int, with map[string]string) Shape {
	isEmpty := k.fields == nil && k.literal == nil && len(k.bases) == 0
	if deep <= 0 || isEmpty || slices.Contains(s.inside, k) {
		return Shape{Kind: short}
	}
	given := map[string]string{}
	for i, p := range k.params {
		p, usual, _ := strings.Cut(p, "=")
		given[p] = usual
		if i < len(args) {
			given[p] = cmp.Or(with[args[i].text], args[i].text)
		}
	}
	s.inside = append(s.inside, k)
	defer func() { s.inside = s.inside[:len(s.inside)-1] }()
	r := s.object(k, out, deep, given)
	r.May = false
	return r
}

func cutTypes(s string) (r []part) {
	deep, from := 0, 0
	for i := 0; i <= len(s); i++ {
		switch {
		case i == len(s) || s[i] == ',' && deep == 0:
			r = append(r, part{strings.TrimSpace(s[from:i]), from})
			from = i + 1
		case strings.IndexByte("<[({", s[i]) >= 0:
			deep++
		case strings.IndexByte(">])}", s[i]) >= 0:
			deep--
		}
	}
	return r
}

func (s *shapes) object(k *kind, out bool, deep int, with map[string]string) Shape {
	r := Shape{Kind: "object"}
	if k.literal != nil {
		r = *k.literal
		return r
	}
	put := func(f Shape) {
		if i := slices.IndexFunc(r.Fields, func(o Shape) bool { return o.Name == f.Name }); i >= 0 {
			r.Fields[i] = f
		} else if len(r.Fields) < mostFields {
			r.Fields = append(r.Fields, f)
		}
	}
	for _, b := range k.bases {
		if up := s.find(b, k.file); up != nil && up != k && deep > 0 {
			for _, f := range s.object(up, out, deep-1, with).Fields {
				put(f)
			}
		}
	}
	for _, m := range k.fields {
		if m.hidden || out && m.noOut || !out && m.noIn {
			continue
		}
		f := Shape{}
		if m.shape != nil {
			f = *m.shape
		} else {
			f = s.of(m.typ, k.file, out, deep-1, with)
		}
		if m.inside {
			for _, x := range f.Fields {
				put(x)
			}
			continue
		}
		f.Name, f.May = m.name, f.May || m.may
		put(f)
	}
	return r
}

func (x Shape) says() bool {
	return x.Kind != "" && !words("Response IActionResult JsonResponse HttpResponse Object Context object nothing impl")[x.Kind] || len(x.Fields) > 0
}

func lineStart(text string, line int) int {
	at := 0
	for range line - 1 {
		n := strings.IndexByte(text[at:], '\n')
		if n < 0 {
			return len(text)
		}
		at += n + 1
	}
	return at
}

type function struct {
	file, method                string
	before, params, gives, body string
	class                       *kind
}

func cutSite(site string) (string, int) {
	i := strings.LastIndexByte(site, ':')
	if i < 0 {
		return "", 0
	}
	n, _ := strconv.Atoi(site[i+1:])
	return site[:i], n
}

func (s *shapes) function(a Ask) (f function, ok bool) {
	p, line := cutSite(a.Site)
	if p == "" {
		p, line = cutSite(a.Route)
	}
	text, is := s.files[p]
	if !is || line == 0 {
		return f, false
	}
	at := lineStart(text, line)
	f = function{file: p, method: a.Method, class: s.classAround(p, text[at:min(len(text), at+60)])}
	if from, l := cutSite(a.Route); from == p && l < line && line-l < 12 {
		f.before = text[lineStart(text, l):at]
	}
	ext := path.Ext(p)
	rest := text[at:]
	if ext != ".java" && ext != ".kt" {
		if rest, ok = f.skipDecorators(rest); !ok {
			return f, false
		}
	}
	if m := goReceiver.FindStringIndex(rest); m != nil {
		_, end := inside(rest, m[1]-1)
		rest = rest[end:]
	}
	open := strings.IndexByte(rest, '(')
	if m := rustFunction.FindStringIndex(rest); m != nil {
		open = m[1] - 1
	}
	if open < 0 {
		return f, false
	}
	head := rest[:open]
	params, end := inside(rest, open)
	if isCallback(params) {
		f.body = params
		return f, true
	}
	f.params, rest = params, rest[end:]
	if ext == ".py" {
		f.pythonBody(head, rest)
		return f, true
	}
	starts := f.bracesBody(rest)
	if starts < 0 {
		return f, true
	}
	if ext == ".java" || ext == ".cs" {
		f.gives = strings.TrimSpace(javaGives.ReplaceAllString(lastLine(head), ""))
		if i := strings.LastIndexByte(f.gives, ' '); i > 0 {
			f.gives = f.gives[:i]
		}
		return f, true
	}
	f.gives, _, _ = strings.Cut(strings.TrimSpace(strings.TrimLeft(rest[:starts], ":-> \n")), "\nwhere")
	return f, true
}

var (
	goReceiver   = regexp.MustCompile(`^\s*func\s+\(`)
	rustFunction = regexp.MustCompile(`\bfn\s+\w+[^(]*\(`)
)

func (s *shapes) classAround(file, begins string) (class *kind) {
	for _, ks := range s.types {
		for _, k := range ks {
			if k.file == file && k.body != "" && (class == nil || len(k.body) < len(class.body)) && strings.Contains(k.body, begins) {
				class = k
			}
		}
	}
	return class
}

func (f *function) skipDecorators(rest string) (string, bool) {
	for strings.HasPrefix(strings.TrimSpace(rest), "@") {
		open, end := strings.IndexByte(rest, '('), strings.IndexByte(rest, '\n')
		if open >= 0 && open < end {
			_, end = inside(rest, open)
		}
		if end < 0 {
			return "", false
		}
		f.before += rest[:end]
		rest = rest[end:]
	}
	return rest, true
}

func isCallback(params string) bool {
	return strings.Contains(params, "{") && (strings.Contains(params, "=>") || strings.Contains(params, "function") || strings.Contains(params, "func("))
}

func (f *function) pythonBody(head, rest string) {
	gives, body, ok := strings.Cut(rest, ":\n")
	if !ok {
		return
	}
	f.gives, f.body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(gives), "->")), body
	own := indent(head)
	for i := 0; i < len(body); {
		n := strings.IndexByte(body[i:], '\n')
		if n < 0 {
			return
		}
		if line := body[i : i+n]; strings.TrimLeft(line, " \t") != "" && indent(line) <= own {
			f.body = body[:i]
			return
		}
		i += n + 1
	}
}

func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

func (f *function) bracesBody(rest string) (starts int) {
	brace, arrow := strings.IndexByte(rest, '{'), strings.Index(rest, "=>")
	if arrow >= 0 && (brace < 0 || arrow < brace) {
		f.body = rest[arrow:max(strings.IndexByte(rest, ';'), arrow)]
		return arrow
	}
	if brace < 0 {
		return -1
	}
	for strings.Count(rest[:brace], "<") > strings.Count(rest[:brace], ">")-strings.Count(rest[:brace], "->") {
		_, next := inside(rest, brace)
		n := strings.IndexByte(rest[next:], '{')
		if n < 0 {
			break
		}
		brace = next + n
	}
	f.body, _ = inside(rest, brace)
	return brace
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

var (
	javaGives = regexp.MustCompile(`\b(public|private|protected|async|static|final|virtual|override|synchronized)\b\s*`)
	aLiteral  = regexp.MustCompile(`^(?:gin\.H|echo\.Map|fiber\.Map|H|map\[string\]\w+(?:\{\})?|json!|jsonify|dict|array|new)?\s*[({[]`)
	aKey      = regexp.MustCompile(`^(?:["'](\w[\w-]*)["']|([A-Za-z_]\w*))\s*(?:=>|:|=)\s*(?s:(.*))$`)
	aShort    = regexp.MustCompile(`^["']?([A-Za-z_]\w*)["']?$`)
	aNumber   = regexp.MustCompile(`^-?\d[\d_.]*$`)
)

func (s *shapes) literal(text string, f *function, deep int) *Shape {
	text = strings.TrimSpace(text)
	m := aLiteral.FindString(text)
	if m == "" || deep == 0 {
		return nil
	}
	body, _ := inside(text, len(m)-1)
	r := &Shape{Kind: "object"}
	for _, p := range cut(body, ",") {
		if t := strings.TrimSpace(p.text); aKey.MatchString(t) {
			k := aKey.FindStringSubmatch(t)
			v := s.value(k[3], f, deep-1)
			v.Name = k[1] + k[2]
			r.Fields = append(r.Fields, v)
		} else if k := aShort.FindStringSubmatch(t); k != nil && t[0] != '"' && t[0] != '\'' && strings.HasSuffix(m, "{") {
			v := s.value(t, f, deep-1)
			v.Name = k[1]
			r.Fields = append(r.Fields, v)
		} else if strings.HasSuffix(m, "[") && len(r.Fields) == 0 {
			v := s.value(t, f, deep-1)
			v.Many = true
			return &v
		}
	}
	if len(r.Fields) == 0 {
		return nil
	}
	return r
}

func (s *shapes) value(v string, f *function, deep int) Shape {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		return Shape{}
	case v[0] == '"' || v[0] == '\'' || v[0] == '`':
		return Shape{Kind: "text"}
	case aNumber.MatchString(v), strings.HasPrefix(v, "len("), strings.HasPrefix(v, "(int)"):
		return Shape{Kind: "number"}
	case v == "true" || v == "false" || v == "True" || v == "False" || v[0] == '!' || strings.HasPrefix(v, "(bool)"):
		return Shape{Kind: "true or false"}
	case strings.HasPrefix(v, "(string)"):
		return Shape{Kind: "text"}
	}
	if x := s.literal(v, f, deep); x != nil {
		return *x
	}
	if f == nil {
		return Shape{}
	}
	return s.expression(v, f, deep)
}

var (
	resource = regexp.MustCompile(`^(?:new\s+)?(\w+Resource\w*)\s*(?:::(make|collection)\s*)?\(`)
	makesOne = regexp.MustCompile(`^(?:&|new\s+)?([A-Z][\w.]*(?:<[^(){]*>)?)\s*(?:\.model_validate|::from|::new|\.from)?\s*[({]`)
	varName  = regexp.MustCompile(`^[&*$]?(\w+)$`)
)

func (s *shapes) expression(v string, f *function, deep int) Shape {
	v = strings.TrimSpace(v)
	if m := resource.FindStringSubmatch(v); m != nil {
		r := s.of(m[1], f.file, true, deep, nil)
		r.Many = m[2] == "collection"
		return r
	}
	if m := makesOne.FindStringSubmatch(v); m != nil && s.find(aWord.FindString(m[1]), f.file) != nil {
		return s.of(m[1], f.file, true, deep, nil)
	}
	if m := varName.FindStringSubmatch(v); m != nil {
		if t := f.typeOf(m[1]); t != "" {
			return s.of(t, f.file, true, deep, nil)
		}
		if as := regexp.MustCompile(`(?:^|[^\w.])\$?` + m[1] + `\s*:?=\s*([^=;\n][^;\n]*)`).FindStringSubmatchIndex(f.body); as != nil && deep > 0 {
			value := f.body[as[2]:]
			if name := varName.FindStringSubmatch(strings.TrimSpace(f.body[as[2]:as[3]])); name == nil || name[1] != m[1] {
				return s.value(value[:statement(value)], f, deep-1)
			}
		}
		return Shape{}
	}
	return s.called(strings.TrimPrefix(v, "await "), f, deep)
}

func statement(text string) int {
	deep := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case strings.IndexByte("([{", c) >= 0:
			deep++
		case strings.IndexByte(")]}", c) >= 0:
			if deep--; deep < 0 {
				return i
			}
		case (c == ';' || c == '\n') && deep == 0:
			return i
		}
	}
	return len(text)
}

func (f *function) typeOf(name string) string {
	n := regexp.QuoteMeta(name)
	both := f.params + "\n" + f.body
	for _, x := range []string{
		`(?:var|let|const|val)\s+(?:mut\s+)?` + n + `\s*:\s*([\w.:<>\[\], |]+?)\s*[=;\n]`,
		`\bvar\s+` + n + `\s+([\w.\[\]*]+)`,
		`(?:^|[(,\n])\s*(?:mut\s+)?` + n + `\s*:\s*([\w.:<>\[\]]+)`,
		`(?:^|[;{}(,\n]|final)\s*([A-Z][\w.]*(?:<[^=;(){}]*>)?(?:\[\])?|int|long|double|boolean)\s+` + n + `\s*(?:[=;,:)]|$)`,
	} {
		if m := regexp.MustCompile(x).FindStringSubmatch(both); m != nil && m[1] != "return" {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}
