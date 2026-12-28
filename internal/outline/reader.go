package outline

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"hierax/internal/tree"
)

type reader struct {
	*source
	text          string
	clean, hollow []byte
	top           *tree.Node
}

var (
	isTest     = regexp.MustCompile(`^#\[cfg\(test\)\]`)
	isText     = regexp.MustCompile(`^(string|(raw|interpreted|verbatim|line|multi_?line|template)_string|char(acter)?|rune)_literal$|^(interpolated_string_expression|raw_str(ing)?|character_literal)$`)
	isTyp      = regexp.MustCompile(`^(class|interface|struct|enum|record|record_struct|object|protocol|mixin|extension|annotation_type)_(declaration|definition)$|^(struct|enum|union|trait|impl)_item$`)
	isFn       = regexp.MustCompile(`^(protocol_)?(method|constructor|compact_constructor|function)_(declaration|definition|item|signature|signature_item)$|^(method_elem|local_function_statement)$`)
	isInside   = regexp.MustCompile(`^(interpolat(ion|ed_expression|ed_identifier)|template_substitution)$`)
	isWord     = regexp.MustCompile(`identifier$`)
	isKeyword  = regexp.MustCompile(`^(fn|fun|func)$`)
	isParams   = regexp.MustCompile(`^(parameters|parameter_list|formal_parameters|function_value_parameters)$`)
	isArgs     = regexp.MustCompile(`^(argument_list|value_arguments|arguments|token_tree)$`)
	notCall    = regexp.MustCompile(`^(constructor_invocation|constructor_initializer|primary_constructor_base_type|annotation|attribute)$`)
	isGeneric  = regexp.MustCompile(`^(type_arguments|type_argument_list|type_parameters|type_parameter_list)$`)
	isHeritage = regexp.MustCompile(`^(superclass|super_interfaces|extends_interfaces|base_list|delegation_specifier|inheritance_specifier|mixins|interfaces|trait_bounds)$`)
	isVar      = regexp.MustCompile(`^(formal_parameter|spread_parameter|parameter|parameter_declaration|variadic_parameter_declaration|field_declaration|local_variable_declaration|variable_declaration|property_declaration|class_parameter|let_declaration|var_spec|short_var_declaration|assignment_statement|assignment_expression|assignment|declaration|initialized_variable_definition|resource|enhanced_for_statement|foreach_statement|type_pattern|record_pattern_component|declaration_pattern|declaration_expression|instanceof_expression)$`)
	isKind     = regexp.MustCompile(`^(user_type|nullable_type|optional_type|type_annotation|type_identifier)$`)
	noType     = regexp.MustCompile(`^(modifiers?|annotation|attribute_list|lifetime|mutable_specifier|function_type|formal_parameter_list|argument_list|value_arguments)$`)
	isNamed    = regexp.MustCompile(`^(variable_declarator|variable_declaration|initialized_identifier_list|initialized_identifier|expression_list|pattern|mut_pattern)$`)
	wraps      = regexp.MustCompile(`^(Arc|Rc|Box|Option|Result|Task|ValueTask|Future|Optional|Extension|State|Data|Mutex|RwLock)$`)
	created    = regexp.MustCompile(`^\s*(?:new\s+|&|await\s+|try[?!]?\s+)*(?:\w+\.)?(?:New)?([A-Z]\w*)\s*(?:::|[({<.[])`)
	itsCall    = regexp.MustCompile(`^\s*(?:(?:await|try[?!]?)\s+)*(?:\w+(?:\.|::))*(\w+)\s*\((?:[^()]|\([^()]*\))*\)\s*(?:(?:\.await)?[?!]*;?\s*$|\n)`)
	turned     = regexp.MustCompile(`\(\s*([A-Z]\w*)::\w+\s*\)\s*\.\s*\w+\s*\(\s*$`)
	made       = regexp.MustCompile(`^\s*(?:make\(|new\()?(?:map\[[^\]]*\]|\[\]|&|\*)*(?:\w+\.)?([A-Z]\w*)\s*[,){]`)
	keeps      = regexp.MustCompile(`\w*(?:Repository|Dao|DAO|Mapper|Store)\s*<\s*(\w+)`)
)

func (r *reader) clear(top *tree.Node) {
	r.top = top
	top.Each(func(n *tree.Node) bool {
		switch {
		case strings.HasSuffix(n.Kind, "comment"), n.Kind == "macro_definition", r.isTest(n):
			blank(r.clean, n.A, n.B)
			blank(r.hollow, n.A, n.B)
			n.Kids, n.Kind = nil, "comment"
			return false
		case n.Kind == "token_tree" && slices.ContainsFunc(n.Kids, func(k *tree.Node) bool { return r.name(k) == "fn" || r.name(k) == "impl" }):
			r.again(n)
		case isText.MatchString(n.Kind) || r.who != nil && isWritten.MatchString(n.Kind):
			x := r.inner(n)
			r.texts = append(r.texts, x)
			blank(r.hollow, x.a, x.b)
			for _, k := range n.Kids {
				if isInside.MatchString(k.Kind) {
					copy(r.hollow[k.A:k.B], r.text[k.A:k.B])
				}
			}
		}
		return true
	})
	sort.Slice(r.texts, func(i, j int) bool { return r.texts[i].a < r.texts[j].a })
	r.texts = slices.CompactFunc(r.texts, func(a, b span) bool { return a.a < b.b && b.a < a.b })
}

func (r *reader) again(n *tree.Node) {
	from := n.A + 1
	n.Kids = tree.Read(r.ext, r.text[from:n.B-1]).Kids
	for _, k := range n.Kids {
		k.Up = n
		k.Each(func(x *tree.Node) bool {
			x.A, x.B = x.A+from, x.B+from
			return true
		})
	}
}

func blank(b []byte, from, to int) {
	for i := from; i < min(to, len(b)); i++ {
		if b[i] != '\n' {
			b[i] = ' '
		}
	}
}

func (r *reader) isTest(n *tree.Node) bool {
	if n.Kind != "mod_item" {
		return false
	}
	for k := prev(n); k != nil && k.Kind == "attribute_item"; k = prev(k) {
		if isTest.MatchString(r.name(k)) {
			return true
		}
	}
	return false
}

func (r *reader) inner(n *tree.Node) span {
	t := r.text[n.A:n.B]
	open := strings.IndexAny(t, "\"'`")
	if open < 0 {
		return span{n.A, n.B}
	}
	mark := t[open : open+1]
	if strings.HasPrefix(t[open:], `"""`) {
		mark = `"""`
	}
	from := open + len(mark)
	end := strings.LastIndex(t, mark)
	if end < from {
		end = len(t)
	}
	return span{n.A + from, n.A + end}
}

func prev(n *tree.Node) *tree.Node {
	if n.Up == nil {
		return nil
	}
	i := n.At
	for i--; i >= 0; i-- {
		if k := n.Up.Kids[i]; k.Kind != "comment" {
			return k
		}
	}
	return nil
}

func (r *reader) pieces() {
	r.walk(r.top, nil, nil)
	slices.SortStableFunc(r.types, func(a, b *typ) int { return a.body.a - b.body.a })
	slices.SortStableFunc(r.fns, func(a, b *fn) int { return a.at - b.at })
	slices.SortFunc(r.calls, func(a, b call) int { return a.at - b.at })
}

func (r *reader) walk(n *tree.Node, t *typ, f *fn) {
	switch {
	case isTyp.MatchString(n.Kind) || n.Kind == "type_spec" && n.First("struct_type", "interface_type") != nil:
		if x := r.typ(n); x != nil {
			t, f = x, nil
		}
	case isParams.MatchString(n.Kind) && (n.Up.Kind == "ERROR" || prev(n) != nil && prev(n).Kind == "ERROR"):
		if name := lastWord(prev(n)); name != nil {
			f = r.fn(n.Up, name, t, f)
		}
	case isFn.MatchString(n.Kind) && n.Up.Kind != "method_signature" || n.Kind == "method_signature":
		if x := r.declared(n, t, f); x != nil {
			f = x
		}
	case n.Kind == "function_body" && r.ext == ".dart":
		if len(r.fns) > 0 && r.fns[len(r.fns)-1].body.a == n.A {
			f = r.fns[len(r.fns)-1]
		}
	case n.Kind == "type_parameter" || n.Kind == "type_parameter_declaration" || n.Kind == "where_predicate":
		if w := words(n); len(w) > 1 && f != nil {
			f.vars[r.name(w[0])] = r.name(w[1])
		}
	case n.Kind == "closure_expression" || n.Kind == "lambda_expression":
		m, given := turned.FindStringSubmatch(r.cut(n.A-200, n.A)), n.Get("parameters")
		if m != nil && given != nil && f != nil && len(words(given)) == 1 {
			f.vars[r.name(words(given)[0])] = m[1]
		}
	case isVar.MatchString(n.Kind):
		r.variable(n, t, f)
	case isArgs.MatchString(n.Kind) || n.Kind == "(" && (n.Up.Kind == "ERROR" || n.Up.Kind == "type_conversion_expression"):
		r.call(n)
	}
	for _, k := range n.Kids {
		r.walk(k, t, f)
	}
}

func words(n *tree.Node) (all []*tree.Node) {
	n.Each(func(k *tree.Node) bool {
		if k != n && (isGeneric.MatchString(k.Kind) || noType.MatchString(k.Kind)) {
			return false
		}
		if isLeaf(k) {
			all = append(all, k)
		}
		return true
	})
	return all
}

func isLeaf(n *tree.Node) bool {
	return isWord.MatchString(n.Kind) && !slices.ContainsFunc(n.Kids, func(k *tree.Node) bool { return k.Named })
}

func lastWord(n *tree.Node) *tree.Node {
	for n != nil && len(n.Kids) > 0 && !isLeaf(n) {
		i := len(n.Kids) - 1
		for i > 0 && (isGeneric.MatchString(n.Kids[i].Kind) || n.Kids[i].Kind == "::") {
			i--
		}
		if n.Kind == "index_expression" {
			i = 0
		}
		n = n.Kids[i]
	}
	if n == nil || !isLeaf(n) {
		return nil
	}
	return n
}

func (r *reader) name(n *tree.Node) string { return r.text[n.A:n.B] }

func (r *reader) typ(n *tree.Node) *typ {
	at := n.Get("name")
	if n.Kind == "impl_item" {
		at = n.Get("type")
	} else if at == nil {
		at = n.First("type_identifier", "simple_identifier", "identifier")
	}
	if at == nil || len(words(at)) == 0 {
		return nil
	}
	name := words(at)[len(words(at))-1]
	t := &typ{src: r.source, name: r.name(name), at: name.A, fields: map[string]string{}, body: span{n.B, n.B}, head: r.head(n, name.A)}
	if n.Kind == "impl_item" {
		t.at, t.head.b = n.A, n.A
	}
	t.open = strings.HasPrefix(n.Kind, "interface") || strings.HasPrefix(n.Kind, "trait") || strings.HasPrefix(n.Kind, "protocol") || n.First("interface", "interface_type") != nil
	for i := name.B; i < n.B; i++ {
		if r.bare[i] == '{' {
			t.body = r.within(i, n.B)
			break
		} else if r.bare[i] == '(' {
			i = min(r.closes(i), n.B)
		}
	}
	for _, k := range n.Kids {
		if isHeritage.MatchString(k.Kind) {
			t.parents = append(t.parents, r.parents(k)...)
		} else if k.Field == "trait" {
			t.parents = append(t.parents, r.name(words(k)[len(words(k))-1]))
		}
	}
	if m := keeps.FindStringSubmatch(r.cut(name.B, t.body.a)); m != nil {
		t.kept = m[1]
	}
	r.types = append(r.types, t)
	return t
}

func (r *reader) within(open, end int) span {
	if end > open+1 && r.bare[end-1] == '}' {
		end--
	}
	return span{open, end}
}

func (r *reader) parents(n *tree.Node) (all []string) {
	for _, w := range words(n) {
		if next := strings.TrimLeft(r.cut(w.B, w.B+1), " "); next != "." && next != ":" && !slices.Contains(all, r.name(w)) {
			all = append(all, r.name(w))
		}
	}
	return all
}

func (r *reader) head(n *tree.Node, at int) span {
	from := n
	for k := prev(n); k != nil && (k.Kind == "attribute_item" || k.Kind == "annotation" || k.Kind == "marker_annotation"); k = prev(k) {
		from = k
	}
	return span{from.A, at}
}

func (r *reader) declared(n *tree.Node, t *typ, f *fn) *fn {
	for k := n.Up; k != nil && !isTyp.MatchString(k.Kind); k = k.Up {
		if k.Kind == "object_creation_expression" || k.Kind == "enum_constant" {
			return nil
		}
	}
	signature := n
	if n.Kind == "method_signature" {
		if signature = n.First("function_signature"); signature == nil {
			return nil
		}
	}
	name := signature.Get("name")
	if name == nil {
		name = signature.First("simple_identifier", "identifier")
	}
	if name == nil {
		return nil
	}
	return r.fn(n, name, t, f)
}

func (r *reader) fn(n, name *tree.Node, t *typ, up *fn) *fn {
	f := &fn{src: r.source, name: r.name(name), of: t, in: up, at: name.A, vars: map[string]string{}, params: span{name.B, name.B}}
	for _, k := range n.Kids {
		if isKeyword.MatchString(k.Kind) {
			f.at = k.A
			break
		}
	}
	f.head = r.head(n, f.at)
	if open := name.B + strings.IndexByte(r.cut(name.B, n.B)+"(", '('); open < n.B {
		f.params = span{open, min(r.closes(open), n.B) + 1}
	}
	for _, field := range []string{"result", "return_type", "returns", "type"} {
		if f.gives == "" {
			f.gives = r.typeName(n.Get(field))
		}
	}
	f.body = span{f.params.b, f.params.b}
	body := n.Get("body")
	if body == nil {
		body = n.First("function_body", "block")
	}
	if r.ext == ".dart" && n.Up != nil {
		if i := n.At + 1; i < len(n.Up.Kids) && n.Up.Kids[i].Kind == "function_body" {
			body = n.Up.Kids[i]
		}
	}
	if open := f.params.b + strings.IndexAny(r.cut(f.params.b, len(r.bare))+"{", "{;"); n.Kind == "ERROR" && r.at(open, "{") {
		f.body = span{open, r.closes(open)}
	} else if body != nil && body.A >= f.params.a {
		f.body = r.within(body.A, body.B)
	}
	if of := n.Get("receiver"); of != nil && r.ext == ".go" {
		if w := words(of); len(w) > 0 {
			f.of = &typ{src: r.source, name: r.name(w[len(w)-1])}
			f.vars[r.name(w[0])] = f.of.name
		}
	}
	r.fns = append(r.fns, f)
	return f
}

func (r *reader) call(n *tree.Node) {
	if r.text[n.A] != '(' {
		return
	}
	at := n
	for prev(at) == nil && at.Up != nil {
		if at = at.Up; notCall.MatchString(at.Kind) {
			return
		}
	}
	if at.Up == nil || notCall.MatchString(at.Up.Kind) {
		return
	}
	before := prev(at)
	for before != nil && isGeneric.MatchString(before.Kind) {
		before = prev(before)
	}
	if name := lastWord(before); name != nil {
		r.calls = append(r.calls, call{name.A, name.B, n.A})
	}
}

func (s *source) callsIn(x span) []call {
	from := sort.Search(len(s.calls), func(i int) bool { return s.calls[i].at >= x.a })
	to := sort.Search(len(s.calls), func(i int) bool { return s.calls[i].at >= x.b })
	return s.calls[from:max(from, to)]
}

func (r *reader) variable(n *tree.Node, t *typ, f *fn) {
	to := map[string]string{}
	if f != nil {
		to = f.vars
	} else if t != nil {
		to = t.fields
	}
	if name := n.Get("name"); n.Kind == "instanceof_expression" {
		if name != nil {
			to[r.name(name)] = r.typeName(n.Get("right"))
		}
		return
	}
	typed, values, names := n.Get("type"), []*tree.Node{}, []*tree.Node{}
	for _, field := range []string{"right", "value"} {
		if v := n.Get(field); v != nil && v.Kind == "expression_list" {
			values = append(values, v.Kids...)
		} else if v != nil {
			values = append(values, v)
		}
	}
	values = slices.DeleteFunc(values, func(v *tree.Node) bool { return !v.Named })
	var find func(k *tree.Node)
	find = func(k *tree.Node) {
		switch {
		case typed == nil && isKind.MatchString(k.Kind):
			typed = k
		case k.Field == "type" || k.Field == "right" || k.Field == "value" || noType.MatchString(k.Kind):
		case isLeaf(k) && k.Field != "external_name":
			names = append(names, k)
		case isNamed.MatchString(k.Kind):
			for _, x := range k.Kids {
				find(x)
			}
			if v := k.Get("value"); v != nil {
				values = append(values, v)
			}
		case k.Field == "left" || k.Field == "target":
			if w := lastWord(k); w != nil {
				names = append(names, w)
			}
		case k.Named && len(values) == 0:
			values = append(values, k)
		}
	}
	for _, k := range n.Kids {
		find(k)
	}
	kind := r.typeName(typed)
	for i, name := range names {
		if kind != "" {
			to[r.name(name)] = kind
		} else if i < len(values) && to[r.name(name)] == "" {
			value := r.cut(values[i].A, n.B)
			if m := itsCall.FindStringSubmatch(value); m != nil && m[1] != "new" && m[1] != "make" {
				to[r.name(name)] = m[1] + "()"
				continue
			}
			for _, x := range []*regexp.Regexp{created, made} {
				if m := x.FindStringSubmatch(value); m != nil {
					to[r.name(name)] = m[1]
					break
				}
			}
		}
	}
}

func (r *reader) typeName(n *tree.Node) string {
	if n == nil {
		return ""
	}
	w := words(n)
	if len(w) == 0 {
		return ""
	}
	last := w[len(w)-1]
	if name := r.name(last); !wraps.MatchString(name) {
		if name[0] < 'A' || name[0] > 'Z' {
			return ""
		}
		return name
	}
	inside := ""
	n.Each(func(k *tree.Node) bool {
		if inside == "" && isGeneric.MatchString(k.Kind) && k.A >= last.B {
			for _, x := range k.Kids {
				if inside == "" && x.Named {
					inside = r.typeName(x)
				}
			}
			return false
		}
		return true
	})
	return inside
}
