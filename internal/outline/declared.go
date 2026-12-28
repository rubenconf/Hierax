package outline

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/tree"
)

type order struct {
	word    string
	values  []string
	options map[string][]string
	spans   map[string]span
	at      int
	all     span
	inner   []*order
}

var (
	isList     = regexp.MustCompile(`^(array|symbol_array|string_array|list|sigil)$`)
	isBlock    = regexp.MustCompile(`^(do_block|block)$`)
	filled     = regexp.MustCompile(`#\{\s*(\w+)[^}]*\}`)
	itsActions = regexp.MustCompile(`\bwhen\s+action\s+(not\s+in|in|==|!=)\s*(\[[^\]]*\]|:\w+)`)
	stopsIt    = regexp.MustCompile(`\b(redirect_to|redirect_back\w*|head|render|raise|halt|throw|request_http_\w+|authenticate_or_request_with_\w+)\b`)
	asksWho    = regexp.MustCompile(`(?i)user|member|account|admin|customer`)
	letsPass   = regexp.MustCompile(`(?i)guest|anonymous|no_?(user|login)|(logged|signed)_?out|redirect_if|^(fetch|put|load|set|accepts|protect_from)_|^Ueberauth$`)
	itsUser    = `(?:@user|@?current_(?:user|account|member|admin)|logged_in|signed_in|user_signed_in|authenticated)\b`
	itsAsk     = regexp.MustCompile(`(\w+[?!]?)\(\s*` + itsUser)
	toSee      = regexp.MustCompile(`(?i)see|visible|view|show|read`)
	asksPolicy = regexp.MustCompile(`\b(?:[A-Z]\w*(?:\.|::))*(?:Polic(?:y|ies)|Permissions?|Authorization)(?:(?:\.|::)[A-Z]\w*)*\.[a-z]\w*[?!]?\([^()\n]*(?i:user|member|account|admin|actor)`)
	asksInside = regexp.MustCompile(`(?s)\b(?:unless|if\s*\(*\s*(?:!|not\b))[^\n]{0,120}?` + itsUser + `[^\n]*\n.{0,160}?\b(?:redirect_to|head|render|raise)\b|\b(?:redirect_to|head|render|raise)\b[^\n]*\b(?:unless|if\s+(?:!|not\b))[^\n]*` + itsUser)
)

func (p *plain) declared(n *tree.Node) (r []*order) {
	for _, k := range n.Kids {
		switch {
		case p.isFunc.MatchString(p.kind(k)):
		case k.Kind == "call" && !p.isType.MatchString(p.kind(k)):
			r = append(r, p.order(k))
		default:
			r = append(r, p.declared(k)...)
		}
	}
	return r
}

func (p *plain) order(n *tree.Node) *order {
	o := &order{options: map[string][]string{}, spans: map[string]span{}, at: n.A, all: span{n.A, n.B}}
	for _, k := range n.Kids {
		switch {
		case k.Field == "method" || k.Field == "target":
			o.word, o.at = p.name(k), k.A
		case k.Kind == "argument_list" || k.Kind == "arguments":
			for _, a := range k.Kids {
				p.given(o, a)
			}
		case isBlock.MatchString(k.Kind):
			o.inner = append(o.inner, p.declared(k)...)
		}
	}
	return o
}

func (p *plain) given(o *order, n *tree.Node) {
	if n.Kind == "binary_operator" && itsActions.MatchString(p.name(n)) {
		p.given(o, named(n, 0))
		return
	}
	if n.Kind == "keywords" || n.Kind == "list" && named(n, 0) != nil && named(n, 0).Kind == "keywords" {
		for _, k := range n.Kids {
			p.given(o, k)
		}
		return
	}
	if n.Kind != "pair" {
		o.values = append(o.values, p.values(n)...)
		return
	}
	key, value := n.Get("key"), n.Get("value")
	if key == nil || value == nil {
		return
	}
	name := strings.Trim(p.name(key), `:" `)
	if key.Kind == "string" || key.Kind == "constant" || key.Kind == "scope_resolution" {
		o.values, name = append(o.values, name), "to"
	}
	o.options[name], o.spans[name] = p.values(value), spanOf(value)
}

func (p *plain) values(n *tree.Node) (r []string) {
	if !n.Named || n.Kind == "comment" {
		return nil
	}
	if isList.MatchString(n.Kind) {
		for _, k := range n.Kids {
			if k.Kind == "quoted_content" {
				r = append(r, strings.Fields(p.name(k))...)
			} else {
				r = append(r, p.values(k)...)
			}
		}
		return r
	}
	text, _, _ := strings.Cut(p.name(n), " when ")
	return []string{filled.ReplaceAllString(strings.Trim(text, `:"' `), ":$1")}
}

func (o *order) first() string {
	if len(o.values) == 0 {
		return ""
	}
	return o.values[0]
}

func (o *order) option(names ...string) string {
	for _, n := range names {
		if v := o.options[n]; len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

func (o *order) includes(action string) bool {
	only, is := o.options["only"]
	return (!is || slices.Contains(only, action)) && !slices.Contains(o.options["except"], action)
}

func (o *order) covers(s *source, action string) bool {
	if m := itsActions.FindStringSubmatch(s.raw(o.all.a, o.all.b)); m != nil {
		return regexp.MustCompile(`:`+regexp.QuoteMeta(action)+`\b`).MatchString(m[2]) == (m[1] == "in" || m[1] == "==")
	}
	return o.includes(action)
}

func each(list []*order, do func(*order)) {
	for _, o := range list {
		do(o)
		each(o.inner, do)
	}
}

func (w *web) declared(s *source) {
	switch cmp.Or(alike[s.ext], s.ext) {
	case ".rb":
		w.rails(s)
	case ".ex":
		w.phoenix(s)
	}
}

func (p *project) typeLike(name string) *typ {
	same := func(a string) string { return strings.ToLower(strings.ReplaceAll(a, "_", "")) }
	if p.closest == nil {
		p.closest = map[string]*typ{}
		for n, all := range p.types {
			p.closest[same(n)] = all[0]
		}
	}
	return p.closest[same(name)]
}

func (p *project) filter(s *source, class, name, does, label string, o *order) Note {
	r, n := []target{}, Note{Text: label, Site: s.site(o.at)}
	if class != "" {
		r = p.method(s, class, does, map[string]bool{})
	}
	if len(r) == 0 && class != "" && does == name {
		r = p.brought(s, name, "", false)
	}
	asks := (isCheck.MatchString(name) || asksWho.MatchString(name)) && !letsPass.MatchString(name)
	stop := always
	if len(r) > 0 && asks {
		stop = p.stops(r[0].fn, o.options, 0)
	}
	switch {
	case asks && stop == never:
		n.Text += ", without stopping anyone"
	case asks && stop == perhaps:
		n.Text += ", only under a condition"
	case asks:
		n.Text = "signed in: " + label
	case isCheck.MatchString(name):
		n.Text += ", without stopping anyone"
	}
	return n
}

func asked(text string) string {
	m := itsAsk.FindStringSubmatch(text)
	switch {
	case m == nil:
		return "signed in: checked inside"
	case toSee.MatchString(m[1]):
		return m[1] + ", only for some"
	}
	return "permission: " + m[1]
}

func (w *web) tighten() {
	read := map[string]bool{}
	for _, r := range w.routes {
		file, _, _ := strings.Cut(r.Site, ":")
		read[Languages[path.Ext(file)]] = true
	}
	for _, f := range w.out.Functions {
		file, _, _ := strings.Cut(f.Site, ":")
		f.Loose = f.Loose && !read[Languages[path.Ext(file)]]
	}
}
