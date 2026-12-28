package outline

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/tree"
)

type grammar struct {
	isType, flat, isFunc, param *regexp.Regexp
	bare, clauses               bool
	guesses, global, listed     bool
}

var (
	none     = regexp.MustCompile(`^$`)
	grammars = map[string]grammar{
		".rb":     {isType: kinds("module|class|singleton_class"), flat: none, isFunc: kinds("(singleton_)?method"), param: kinds(`\w*parameters?|exception_variable`), bare: true, guesses: true, global: true},
		".scala":  {isType: kinds("(class|trait|object|enum)_definition"), flat: none, isFunc: kinds("function_definition"), param: kinds(`\w*parameters?|binding|\w*_pattern`), bare: true, guesses: true, listed: true},
		".groovy": {isType: kinds("(class|interface|trait|enum)_definition"), flat: none, isFunc: kinds("function_definition"), param: none, guesses: true, listed: true},
		".lua":    {isType: none, flat: none, isFunc: kinds("function_declaration|assignment_statement|field"), param: none},
		".pm":     {isType: none, flat: kinds("package_statement"), isFunc: kinds("(subroutine|method)_declaration_statement"), param: none, guesses: true, global: true, listed: true},
		".erl":    {isType: none, flat: kinds("module_attribute"), isFunc: kinds("function_clause"), param: none, clauses: true},
		".fs":     {isType: kinds("named_module|module_defn|type_definition"), flat: none, isFunc: kinds("function_or_value_defn|method_or_prop_defn"), param: kinds("argument_patterns|identifier_pattern|paren_pattern|value_declaration_left"), bare: true, guesses: true},
		".ex":     {isType: kinds("defmodule|defimpl|defprotocol"), flat: none, isFunc: kinds("defp?|defmacrop?"), param: none, bare: true, clauses: true},
		".clj":    {isType: none, flat: kinds("ns"), isFunc: kinds("defn-?|defmacro|defmethod"), param: kinds("vec_lit"), bare: true, listed: true},
	}
	alike     = map[string]string{".pl": ".pm", ".exs": ".ex", ".cljs": ".clj", ".cljc": ".clj"}
	isPlain   = regexp.MustCompile(`^(identifier|simple_identifier|sym_name|atom|function|method|constant)$`)
	isWritten = regexp.MustCompile(`^(\w*string\w*|str_lit|quoted_content|heredoc_body|sigil|char_lit|\w*regex\w*)$`)
	isAside   = regexp.MustCompile(`^(pod|dis_expr|quoting_lit|data_section|\w*comment)$`)
	isCallee  = regexp.MustCompile(`^(function|name|method|expr|fun)$`)
	callNode  = regexp.MustCompile(`call|^(internal|external)_fun$`)
	isGiven   = regexp.MustCompile(`^(assignment|assignment_expression|match_expr|generator|operator_assignment)$`)
	isChoice  = regexp.MustCompile(`^(if|unless|case|cond|condp|match|when|when-not|if-let|when-let|while|until)(_expr|_expression|_statement)?$|^(conditional|conditional_statement|conditional_expression|match_expression)$`)
	isAfter   = regexp.MustCompile(`^(if|unless)_modifier$|^postfix_conditional_expression$`)
	isParent  = regexp.MustCompile(`^(superclass|extends_clause|class_inherits_decl)$`)
	before    = regexp.MustCompile(`((?:[\w@$]+(?:::|\.|/|-)?)+|[)\]}])(?:\s*(?:&\.|\?\.|\.)|->|::|[:/])$`)
	mixes     = regexp.MustCompile(`(?m)^\s*(?:include|extend|prepend|use\s+(?:parent|base)(?:\s+-norequire,)?)\s*\(?\s*(?:qw\()?["']?([A-Z][\w:]*)`)
	asNamed   = regexp.MustCompile(`([\w.-]+)\s+:as\s+([\w.-]+)|\balias\s+([\w.]+),\s*as:\s*(\w+)|\b(\w+)\s*=\s*require\s*\(?\s*["']([\w./-]+)["']`)
	aliases   = regexp.MustCompile(`(?m)^\s*alias\s+([A-Z][\w.]*)(?:\{([^}]*)\})?\s*$`)
	isOf      = regexp.MustCompile(`([@$]?\w+)\s*(?::\s*|=\s*(?:new\s+)?)([A-Z][\w:.]*)`)
	ofIs      = regexp.MustCompile(`\b([A-Z]\w*)\s+([a-z]\w*)\s*[,)=;\n]`)
	creates   = regexp.MustCompile(`(?:([A-Z][\w:.]*)(?:\.|->)new|\bnew\s+([A-Z][\w.]*)|(?:^|[^\w.])([A-Z]\w*))\s*$`)
	calledBy  = regexp.MustCompile(`(?m)^[ \t(]*(?:import|use|open|:?require|:use|\(:?require|from)\b.*$`)
	extra     = regexp.MustCompile(`^(attributes?|access_modifier|modifiers?|annotation|meta_lit)$`)
	twoWords  = regexp.MustCompile(`[a-z\d]_?[A-Z]|[a-z\d][_-][a-z]`)
	isAll     = regexp.MustCompile(`[_*]\s*\}?\s*$|:all\b`)
	itself    = regexp.MustCompile(`^([@$]?(self|this|super|class)|__MODULE__|__PACKAGE__|)$`)
)

func kinds(names string) *regexp.Regexp { return regexp.MustCompile("^(?:" + names + ")$") }

func grammarOf(ext string) (grammar, bool) {
	g, is := grammars[cmp.Or(alike[ext], ext)]
	return g, is
}

type plain struct {
	*reader
	grammar
	owner string
}

func (r *reader) plain(g grammar) {
	r.also = map[string]string{}
	p := &plain{reader: r, grammar: g}
	for _, m := range asNamed.FindAllStringSubmatch(r.code, -1) {
		r.also[cmp.Or(m[2], m[4], m[5])] = dotted(cmp.Or(m[1], m[3], m[6]))
	}
	for _, m := range aliases.FindAllStringSubmatch(r.code, -1) {
		for _, n := range several(m[1], m[2]) {
			r.also[short(n)] = n
		}
	}
	r.flat = strings.ReplaceAll(r.code, "::", ".")
	r.asks = calledBy.FindAllString(r.flat, -1)
	if last := r.returned(); r.ext == ".lua" {
		p.owner = last
	}
	p.walk(r.top, nil, nil)
	if hasRoutes(r.ext) {
		r.orders = p.declared(r.top)
	}
	for _, t := range r.types {
		for _, m := range mixes.FindAllStringSubmatch(r.raw(t.body.a, t.body.b), -1) {
			t.parents = append(t.parents, dotted(m[1]))
		}
	}
	p.typed()
	slices.SortStableFunc(r.types, func(a, b *typ) int { return a.body.a - b.body.a })
	slices.SortStableFunc(r.fns, func(a, b *fn) int { return a.at - b.at })
	slices.SortFunc(r.calls, func(a, b call) int { return a.at - b.at })
}

func dotted(name string) string {
	return strings.NewReplacer("::", ".", "/", ".").Replace(strings.Trim(name, ":&"))
}

func (r *reader) returned() string {
	if n := r.top.First("return_statement"); n != nil {
		return strings.TrimSpace(strings.TrimPrefix(r.name(n), "return"))
	}
	return ""
}

func (p *plain) kind(n *tree.Node) string {
	if n.Kind == "call" || n.Kind == "list_lit" {
		if k := named(n, 0); k != nil && (p.ext == ".clj" || p.ext == ".cljs" || p.ext == ".cljc" || k.Field == "target") {
			return p.name(k)
		}
	}
	return n.Kind
}

func named(n *tree.Node, i int) *tree.Node {
	for _, k := range n.Kids {
		if k.Named {
			if i--; i < 0 {
				return k
			}
		}
	}
	return nil
}

func (p *plain) walk(n *tree.Node, t *typ, f *fn) {
	kind := p.kind(n)
	switch {
	case isAside.MatchString(n.Kind) || strings.HasSuffix(n.Kind, "_type") || n.Kind == "meta_lit":
		return
	case p.isType.MatchString(kind):
		if x := p.opens(n, t); x != nil {
			t, f = x, nil
		}
	case p.isFunc.MatchString(kind):
		if x := p.declares(n, t, f); x != nil {
			f = x
		}
	case t != nil && (n.Kind == "primary_constr_args" || n.Kind == "class_parameters"):
		n.Each(func(k *tree.Node) bool {
			if isPlain.MatchString(k.Kind) && t.fields[p.name(k)] == "" {
				t.fields[p.name(k)] = "-"
			}
			return !strings.HasSuffix(k.Kind, "_type")
		})
	case isPlain.MatchString(n.Kind) && !slices.ContainsFunc(n.Kids, func(k *tree.Node) bool { return isPlain.MatchString(k.Kind) }):
		p.mention(n, f)
	}
	p.choice(n, kind)
	if hasRoutes(p.ext) {
		p.fork(n)
	}
	for _, k := range n.Kids {
		if p.flat.MatchString(p.kind(k)) {
			t = p.opens(k, nil)
			continue
		}
		p.walk(k, t, f)
	}
}

func (p *plain) choice(n *tree.Node, kind string) {
	first := named(n, 0)
	if kind != n.Kind {
		first = named(n, 1)
	}
	if first == nil {
		return
	}
	if isAfter.MatchString(kind) {
		p.perhaps = append(p.perhaps, span{n.A, first.B})
	} else if isChoice.MatchString(kind) {
		p.perhaps = append(p.perhaps, span{first.B, n.B})
	}
}

func (p *plain) title(n *tree.Node) *tree.Node {
	for _, field := range []string{"name", "function"} {
		if k := n.Get(field); k != nil {
			return k
		}
	}
	if p.kind(n) != n.Kind {
		n = named(n, 1)
	}
	for n != nil && !isPlain.MatchString(n.Kind) && n.Kind != "alias" && n.Kind != "long_identifier" {
		i := 0
		for k := named(n, i); k != nil && extra.MatchString(k.Kind); k = named(n, i) {
			i++
		}
		n = named(n, i)
	}
	return n
}

func (p *plain) opens(n *tree.Node, up *typ) *typ {
	at := p.title(n)
	if at == nil {
		return nil
	}
	name := dotted(p.name(at))
	if up != nil {
		name = up.name + "." + name
	}
	t := &typ{src: p.source, name: name, at: at.A, fields: map[string]string{}, head: span{n.A, at.A}, body: span{at.B, n.B}}
	if p.flat.MatchString(p.kind(n)) {
		t.body.b = len(p.text)
		if i := len(p.types) - 1; i >= 0 {
			p.types[i].body.b = n.A
		}
	}
	n.Each(func(k *tree.Node) bool {
		if isParent.MatchString(k.Kind) || k.Field == "superclass" {
			k.Each(func(x *tree.Node) bool {
				if len(x.Kids) == 0 && x.Named {
					t.parents = append(t.parents, dotted(p.name(x)))
				}
				return true
			})
		}
		return k == n || k.Up == n && k.Field != "body"
	})
	p.types = append(p.types, t)
	return t
}

func (p *plain) declares(n *tree.Node, t *typ, up *fn) *fn {
	at := p.title(n)
	switch n.Kind {
	case "assignment_statement", "field":
		if at = named(n, 0); at == nil || n.Up == nil || named(n, 1) == nil || !p.isFunction(named(n, 1)) {
			return nil
		}
	case "function_or_value_defn":
		left := named(n, 0)
		if left == nil || left.Kind != "function_declaration_left" {
			return nil
		}
		at = left.First("identifier")
	}
	if at == nil {
		return nil
	}
	of, name, is := p.name(at), "", false
	if i := strings.LastIndexAny(of, ".:"); i >= 0 && n.Kind != "singleton_method" && !strings.ContainsAny(of, "`'\"") {
		of, name, is = of[:i], of[i+1:], true
	} else {
		name = of
	}
	if n.Kind == "field" {
		of, is = "self", true
	}
	if is && p.ext == ".lua" {
		if of == p.owner || of == "self" {
			of = strings.TrimSuffix(path.Base(p.path), p.ext)
			if of == "init" {
				of = path.Base(path.Dir(p.path))
			}
			p.also[p.owner], p.also["self"] = of, of
		}
		if t = p.known(of); t == nil {
			t = &typ{src: p.source, name: of, at: at.A, fields: map[string]string{}, body: span{0, len(p.text)}}
			p.types = append(p.types, t)
		}
	}
	if i := len(p.fns) - 1; p.clauses && i >= 0 && p.fns[i].name == name && p.fns[i].of == t {
		p.fns[i].body.b = n.B
		return p.fns[i]
	}
	f := &fn{src: p.source, name: name, of: t, in: up, at: at.B - len(name), head: span{n.A, at.A}, params: span{at.B, at.B}, body: span{at.B, n.B}, vars: map[string]string{}}
	p.fns = append(p.fns, f)
	return f
}

func (p *plain) isFunction(n *tree.Node) bool {
	return n.Kind == "function_definition" || n.Kind == "expression_list" && named(n, 0) != nil && named(n, 0).Kind == "function_definition"
}

func (s *source) known(name string) *typ {
	if i := slices.IndexFunc(s.types, func(t *typ) bool { return t.name == name }); i >= 0 {
		return s.types[i]
	}
	return nil
}

func (p *plain) mention(n *tree.Node, f *fn) {
	if f == nil || n.A < f.body.a || n.Kind == "constant" {
		return
	}
	text := strings.TrimPrefix(p.name(n), "&")
	from := n.B - len(text)
	if i := strings.LastIndex(text, "::"); i >= 0 {
		text, from = text[i+2:], from+i+2
	}
	if p.bare && p.local(n) {
		if f.vars[text] == "" {
			f.vars[text] = "-"
		}
		return
	}
	if !p.bare && !called(n) {
		return
	}
	who := ""
	if m := before.FindStringSubmatchIndex(p.text[max(0, from-120):from]); m != nil {
		a := max(0, from-120)
		if who = dotted(p.text[a+m[2] : a+m[3]]); strings.Contains(")]}", who) {
			who = p.made(a + m[2])
		}
	}
	p.who[from] = who
	p.calls = append(p.calls, call{from, n.B, n.B})
}

func (p *plain) made(close int) string {
	if open, is := p.pair[close]; is {
		if m := foundRow.FindStringSubmatch(p.bareCut(open)); m != nil && p.ext == ".rb" {
			return dotted(m[1])
		} else if m := creates.FindStringSubmatch(p.bareCut(open)); m != nil {
			return dotted(m[1] + m[2] + m[3])
		} else if p.ext == ".rb" && regexp.MustCompile(`(^|[^\w.])new$`).MatchString(p.bareCut(open)) {
			return "self"
		}
	}
	return ")"
}

func (p *plain) bareCut(open int) string { return p.source.bare[max(0, open-120):open] }

func called(n *tree.Node) bool {
	for ; n.Up != nil; n = n.Up {
		if callNode.MatchString(n.Up.Kind) {
			return isCallee.MatchString(n.Field)
		}
		if n.At != len(n.Up.Kids)-1 {
			return false
		}
	}
	return false
}

func (p *plain) local(n *tree.Node) bool {
	for k := n; k.Up != nil; k = k.Up {
		switch up := k.Up; {
		case p.param.MatchString(k.Kind) && k.Kind != "vec_lit":
			return k.Field != "default" && k.Field != "value"
		case k.Kind == "vec_lit":
			return regexp.MustCompile(`^(defn-?|defmacro|defmethod|fn|let|loop|for|doseq|if-let|when-let)$`).MatchString(p.kind(up)) || p.isFunc.MatchString(p.kind(up.Up))
		case isGiven.MatchString(up.Kind) && k.Field == "left", up.Kind == "binary_operator" && k.Field == "left" && regexp.MustCompile(`^\s*(=|<-)[^=]`).MatchString(p.text[k.B:min(k.B+12, len(p.text))]):
			return true
		case up.Kind == "stab_clause" && k.Field == "left", up.Kind == "val_definition" && k.Field == "pattern", up.Kind == "lambda_expression" && k.Field == "parameters":
			return true
		case up.Kind == "arguments" && up.Up != nil && up.Up.Kind == "call" && p.isFunc.MatchString(p.kind(up.Up)):
			return k.Kind != "keywords" && k.Kind != "identifier"
		case k.Kind == "list_lit" || k.Kind == "do_block" || k.Kind == "body_statement" || k.Kind == "block":
			return false
		}
	}
	return false
}

func (p *plain) typed() {
	put := func(at int, name, kind string) {
		kind = strings.TrimSuffix(strings.TrimRight(dotted(kind), "."), ".new")
		if m := aFinder.FindStringSubmatch(kind); m != nil && p.ext == ".rb" {
			kind = m[1]
		}
		if f := p.innermost(at); f != nil && name[0] != '@' {
			f.vars[name] = kind
		} else if t := p.typeAt(at); t != nil {
			t.fields[name] = kind
		}
	}
	for _, m := range isOf.FindAllStringSubmatchIndex(p.source.bare, -1) {
		put(m[2], p.cut(m[2], m[3]), p.cut(m[4], m[5]))
	}
	if p.ext == ".groovy" {
		for _, m := range ofIs.FindAllStringSubmatchIndex(p.source.bare, -1) {
			put(m[2], p.cut(m[4], m[5]), p.cut(m[2], m[3]))
		}
	}
}

func (p *project) called(s *source, f *fn, c call, name string) []target {
	g, _ := grammarOf(s.ext)
	who := s.who[c.at]
	if who == "" && (f.vars[name] != "" || f.of != nil && f.of.fields[name] != "") {
		return nil
	}
	if who == "" {
		for in := f; in != nil; in = in.in {
			if i := slices.IndexFunc(p.all[name], func(x *fn) bool { return x.in == in || x == in && x.in != nil }); i >= 0 {
				return []target{{p.all[name][i], false}}
			}
		}
	}
	if itself.MatchString(who) {
		if f.of != nil && (who != "" || s.ext != ".lua") {
			if r := p.method(s, f.of.name, name, map[string]bool{}); len(r) > 0 {
				return r
			}
		}
		if r := p.nearest(s, p.loose[name], nil); who == "" && len(r) > 0 && (g.global || r[0].fn.src == s && s.visible(r[0].fn, c.at)) {
			return r
		}
		return p.brought(s, name, who, g.listed)
	}
	kind := strings.Trim(p.typeOf(s, f, who), "-")
	if name == "new" {
		name = "initialize"
	}
	if t := p.named(s, cmp.Or(kind, who), true); t != "" {
		return p.method(s, t, name, map[string]bool{})
	}
	if !g.guesses || kind != "" || who[0] >= 'A' && who[0] <= 'Z' {
		return nil
	}
	if t := p.named(s, camel(who), false); t != "" {
		r := p.method(s, t, name, map[string]bool{})
		for i := range r {
			r[i].unsure = true
		}
		return r
	}
	if all := p.all[name]; g.global && len(all) == 1 && all[0].of != nil && twoWords.MatchString(name) && !common.MatchString(name) {
		return []target{{all[0], true}}
	}
	return nil
}

func (p *project) nested(in, name string) string {
	for i := strings.LastIndex(in, "."); i > 0; i = strings.LastIndex(in, ".") {
		if in = in[:i]; len(p.types[in+"."+name]) > 0 {
			return in + "." + name
		}
	}
	return name
}

func camel(name string) (r string) {
	for _, w := range strings.Split(strings.Trim(name, "@$"), "_") {
		if w != "" {
			r += strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return r
}

func (s *source) visible(f *fn, at int) bool {
	return s.ext != ".lua" || f.at < at || regexp.MustCompile(`\blocal\s[^\n=]*\b`+regexp.QuoteMeta(f.name)+`\b`).MatchString(s.cut(0, at))
}

func (p *project) brought(s *source, name, who string, listed bool) (r []target) {
	for _, f := range p.all[name] {
		if who == "" && f.of != nil && f.of.name != "" && f.src.ext == s.ext && s.names(f.of.name, name, listed) {
			r = append(r, target{f, false})
		}
	}
	if len(r) > 1 {
		return nil
	}
	return r
}

func (s *source) names(module, name string, listed bool) bool {
	return slices.ContainsFunc(s.asks, func(line string) bool {
		return hasWord(line, module) && (!listed || hasWord(line, name) || isAll.MatchString(line))
	})
}

func (s *source) whole(name string) string {
	first, rest, is := strings.Cut(name, ".")
	if s.also[name] != "" || !is || s.also[first] == "" {
		return cmp.Or(s.also[name], name)
	}
	return s.also[first] + "." + rest
}

func hasWord(text, name string) bool {
	i := strings.Index(text, name)
	return i >= 0 && (i+len(name) == len(text) || !word(text[i+len(name)]))
}

func (p *project) named(s *source, who string, sure bool) string {
	who = s.whole(who)
	if len(p.types[who]) > 0 {
		return who
	}
	var found []*typ
	for _, t := range p.ends[who[strings.LastIndex(who, ".")+1:]] {
		if in, is := strings.CutSuffix(t.name, "."+who); sure && is && (cmp.Or(alike[s.ext], s.ext) == ".pm" || !strings.Contains(s.flat, in)) {
			continue
		}
		if strings.HasSuffix("."+t.name, "."+who) || strings.HasSuffix("."+who, "."+t.name) {
			found = append(found, t)
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.SortStableFunc(found, func(a, b *typ) int {
		if x, y := strings.Contains(s.flat, a.name), strings.Contains(s.flat, b.name); x != y {
			return map[bool]int{true: -1, false: 1}[x]
		}
		return far(s, &fn{src: a.src}) - far(s, &fn{src: b.src})
	})
	return found[0].name
}

func hasRoutes(ext string) bool {
	ext = cmp.Or(alike[ext], ext)
	return ext == ".rb" || ext == ".ex"
}
