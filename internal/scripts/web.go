package scripts

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/calls"
)

type Route struct {
	Method, Path, Site string
	Action, ActionSite string
	Access, Others     []Note
	Page               bool
	Fn                 *calls.Function
}

type Note struct {
	Text, Site string
	Inferred   bool
}

type Reading struct {
	Routes  []Route
	Program *calls.Program
}

type handler struct {
	fn   *function
	k    *class
	f    *source
	code span
}

type declared struct {
	method, path, site string
	h                  handler
	notes              []Note
	checked            []Note
	at                 int
	slash              bool
	page               bool
	does               string
	on                 *class
}

type router struct {
	prefix string
	notes  []Note
	own    []declared
	uses   []used
	hung   bool
}

type used struct {
	prefix  string
	to      string
	notes   []Note
	checked []Note
	at      int
}

type ahead struct {
	under          string
	notes, checked []Note
}

func (a ahead) reaches(address string) bool {
	under, _, _ := strings.Cut(a.under, "*")
	under = strings.TrimSuffix(under, "/")
	return address == under || strings.HasPrefix(address, under+"/")
}

type web struct {
	p       *project
	t       *tracer
	routers map[string]*router
	order   []string
	routes  []Route
	far     []rule
	no      map[*function]bool
}

var (
	isCheck   = regexp.MustCompile(`(?i)auth|guard|protect|login|logged|session_?(required|auth|guard|check)|(ensure|require|need|has|with|valid)\w*session|permission|role|admin|jwt|token|verif|acl|allow|current_?user|signed|staff|superuser|owner|api_?key|secur|passport|can[A-Z]`)
	noCheck   = regexp.MustCompile(`(?i)optional|loose|(^|_)try_|guest|anonymous|AllowAny|public|refresh|csrf|exempt|validator|^locals\.|template|create|setup|table$|initialize|passport\.session|(^|\.)verify$`)
	ofAccess  = regexp.MustCompile(`(?i)^(required?|check|middleware|handle|ensure|user|only|any|all|default)$`)
	inOrder   = regexp.MustCompile(`^(get|post|put|patch|delete|head|options|all|del)$`)
	isRouter  = regexp.MustCompile(`^(express|Router|fastify|Fastify|Hono|OpenAPIHono|Elysia|FastAPI|APIRouter|Flask|Blueprint|APIBlueprint|Quart|Starlette)$`)
	likeOne   = regexp.MustCompile(`^(app|router|server|fastify|api|instance)$`)
	entrance  = regexp.MustCompile(`(?i)/(login|log-in|signin|sign-in|signup|sign-up|register|logout|token|(reset|forgot|change)?[-_]?password[\w-]*|verify)(?:[/.]|$)`)
	refusal   = regexp.MustCompile(`^(HTTP_40[13]_\w+|PermissionDenied|Unauthorized\w*|Forbidden\w*|HttpResponseForbidden)$`)
	refused   = regexp.MustCompile(`^(UNAUTHORIZED|UNAUTHENTICATED|FORBIDDEN|unauthenticated|permission-denied)$`)
	skips     = regexp.MustCompile(`(?i)\b(skip_?auth\w*|no_?auth|without_?auth|is_?public|allow_?anonymous)\b`)
	signature = regexp.MustCompile(`^(constructEvent(Async)?|(verify|validate|check)\w*(Signature|Webhook)\w*|timingSafeEqual|compare_digest)$`)
	readsUser = regexp.MustCompile(`^(getServerSession|auth|getSession|requireAuth|requireUser|requireAdmin|currentUser|getCurrentUser|getUser|getAuth|validateRequest|verifySession|withAuth|getToken\w*|safeGetSession|getUserSession|getUserIdentity|getAuthUserId|require(User|Admin|Auth|Login|Session)[A-Z]\w*)$`)
)

func namesCheck(text string) bool {
	name := text
	if i := strings.IndexByte(text, '('); i > 0 && text[i-1] != ' ' {
		name = text[:i]
	}
	at := strings.LastIndexByte(name, '.')
	home, last := name[:max(at, 0)], name[at+1:]
	return !noCheck.MatchString(text) && !noCheck.MatchString(name) && (isCheck.MatchString(last) || isCheck.MatchString(home) && ofAccess.MatchString(last))
}

func checks(notes []Note) (access, others []Note) {
	for _, n := range notes {
		if namesCheck(n.Text) {
			access = append(access, n)
		} else {
			others = append(others, n)
		}
	}
	return access, others
}

func Read(files []File) *Reading {
	p := newProject(files)
	w := &web{p: p, t: p.tracer(), routers: map[string]*router{}, no: map[*function]bool{}}
	w.far = w.rules()
	for _, r := range sorted(p.files) {
		f := p.files[r]
		if f.py {
			w.python(f)
			w.django(f)
		} else {
			w.express(f)
			w.nest(f)
			w.next(f)
			w.bun(f)
			w.serverless(f)
			w.actions(f)
			w.sveltekit(f)
			w.nuxt(f)
			w.tanstack(f)
			w.cloud(f)
		}
	}
	for _, k := range w.order {
		if r := w.routers[k]; !r.hung {
			w.hang(k, "", nil, nil)
		}
	}
	w.trpc()
	w.remix()
	w.graphql()
	w.tools()
	if len(w.routes) == 0 {
		return nil
	}
	slices.SortStableFunc(w.routes, func(a, b Route) int { return strings.Compare(a.Path, b.Path) })
	w.screens()
	out := &calls.Program{Sites: w.t.sites, Comments: map[string]string{}}
	for _, r := range w.routes {
		r.Fn.Starts = true
		out.Triggers = append(out.Triggers, calls.Trigger{Kind: "request", Text: r.Fn.Name, F: r.Fn})
	}
	out.Functions = w.t.order
	return &Reading{w.routes, out}
}

func (w *web) router(k string) *router {
	if w.routers[k] == nil {
		w.routers[k] = &router{}
		w.order = append(w.order, k)
	}
	return w.routers[k]
}

func (w *web) hang(k, prefix string, before []ahead, above []string) {
	r := w.routers[k]
	if r == nil || slices.Contains(above, k) {
		return
	}
	above = append(slices.Clone(above), k)
	prefix = joined(prefix, r.prefix)
	before = append(slices.Clone(before), ahead{notes: r.notes})
	until := func(at int) []ahead {
		n := slices.Clone(before)
		for _, u := range r.uses {
			if u.to == "" && u.at < at {
				n = append(n, ahead{joined(prefix, u.prefix), u.notes, u.checked})
			}
		}
		return n
	}
	for _, d := range r.own {
		address := joined(prefix, d.path)
		if d.slash && !strings.HasSuffix(address, "/") {
			address += "/"
		}
		var notes []Note
		for _, a := range until(d.at) {
			if a.reaches(address) {
				notes, d.checked = append(notes, a.notes...), append(d.checked, a.checked...)
			}
		}
		w.answers(d, address, append(notes, d.notes...))
	}
	for _, u := range r.uses {
		if u.to != "" {
			w.hang(u.to, joined(prefix, u.prefix), append(until(u.at), ahead{notes: u.notes, checked: u.checked}), above)
		}
	}
}

func joined(a, b string) string {
	if b == "" || b == "/" && a != "" {
		return a
	}
	if a = strings.TrimSuffix(a, "/"); !strings.HasPrefix(b, "/") {
		b = "/" + b
	}
	return a + b
}

func (w *web) answers(d declared, address string, notes []Note) {
	if address == "" {
		address = "/"
	}
	r := Route{Method: d.method, Path: address, Site: d.site}
	name := d.method + " " + address
	if slices.ContainsFunc(w.routes, func(x Route) bool { return x.Fn.Name == name }) {
		return
	}
	file, _, _ := strings.Cut(d.site, ":")
	fn := w.t.put("start", path.Base(file), name, d.site)
	if m := d.h.fn; m != nil && !d.page && strings.HasPrefix(d.site, m.f.path+":") {
		fn.Owner, fn.Kind = w.p.owner(m.f, d.h.k), ""
	}
	r.Fn = fn
	x := &body{tracer: w.t, f: d.h.f, k: d.h.k, fn: fn, local: map[string]target{}, passes: true}
	if m := d.h.fn; m != nil {
		to := w.t.function(m, d.h.k)
		if d.page {
			to.Kind, to.Method = "screen", true
		}
		x.calls(to, d.site, false)
		r.Action, r.ActionSite = m.name, m.f.path+":"+itoa(m.l)
		if d.h.k != nil {
			r.Action = d.h.k.name + "." + m.name
		}
		for _, a := range append(w.p.depends(m.f, m.params, deep), w.p.classDepends(d.h.k)...) {
			notes = append(notes, w.asked(a))
		}
	} else {
		x.run(d.h.code)
	}
	if d.on != nil && (d.does != "" || len(fn.CallsTo) == 0) {
		x.table(w.p.owner(d.on.f, d.on), w.p.is[d.on], cmp.Or(d.does, "get"), d.on.f.path+":"+itoa(d.on.l), d.h.code.a)
	}
	controller := ""
	if d.h.k != nil {
		controller = d.h.k.name
	}
	for _, c := range w.far {
		if d.method == "ACTION" || d.method == Tool {
			break
		}
		if strings.HasPrefix(d.h.f.path, c.folder) && c.reaches(d.method, address, controller) {
			notes = append(notes, c.note)
			if c.note.Inferred {
				d.checked = append(d.checked, c.note)
			}
		}
	}
	r.Access, r.Others = checks(notes)
	if len(r.Access) == 0 {
		r.Access = d.checked
	}
	if i := slices.IndexFunc(r.Access, func(n Note) bool { return strings.HasSuffix(n.Text, "OrReadOnly") }); i >= 0 && d.method == "GET" {
		r.Others = append(r.Others, r.Access[i])
		r.Access = slices.Delete(r.Access, i, i+1)
	}
	if len(r.Access) == 0 {
		if n, ok := w.inside(d.h, address); ok {
			r.Access = append(r.Access, n)
		}
	}
	r.Page = d.page && !touches(fn, map[*calls.Function]bool{})
	w.routes = append(w.routes, r)
}

func touches(fn *calls.Function, seen map[*calls.Function]bool) bool {
	if seen[fn] {
		return false
	}
	seen[fn] = true
	return fn.Table != "" || slices.ContainsFunc(fn.CallsTo, func(c calls.Call) bool { return touches(c.To, seen) })
}

func (w *web) asked(d dependency) Note {
	n := Note{Text: d.is, Site: d.at}
	if d.fn == nil || isCheck.MatchString(d.is) {
		return n
	}
	for _, a := range w.p.depends(d.fn.f, d.fn.params, deep) {
		if m := w.asked(a); isCheck.MatchString(m.Text) && !noCheck.MatchString(m.Text) {
			if _, last, more := strings.Cut(m.Text, " ("); more {
				m.Text = strings.TrimSuffix(last, ")")
			}
			return Note{d.is + " (" + m.Text + ")", d.at, false}
		}
	}
	return n
}

func (w *web) inside(h handler, address string) (Note, bool) {
	f, s := h.f, h.code
	if h.fn != nil {
		f, s = h.fn.f, h.fn.body
	}
	for i := s.a; i < s.b; i++ {
		if h.fn != nil {
			i = h.fn.skips(i)
		}
		if i > s.a+1 && f.is(i, "{") && f.k(i+1) == 's' && f.ts[i+1].t == useServer {
			i = f.par[i]
		}
		if f.k(i) == 'i' && f.is(i+1, "(") && readsUser.MatchString(f.ts[i].t) && !f.loose(i, s) {
			return Note{f.ts[i].t + "() in the code", f.site(i), true}, true
		}
		if f.is(i, "updateUser") && f.is(i-1, ".") && f.is(i-2, "auth") {
			return Note{"auth.updateUser() in the code", f.site(i), true}, true
		}
		if f.k(i) == 'i' && f.is(i+1, "(") && signature.MatchString(f.ts[i].t) && !entrance.MatchString(address) {
			return Note{f.ts[i].t + "() in the code", f.site(i), true}, true
		}
		if name := f.denies(i); name != "" && !entrance.MatchString(address) {
			return Note{"looks at " + name + " in the code", f.site(i), true}, true
		}
		if entrance.MatchString(address) || f.k(i) == 'p' {
			continue
		}
		if f.sendsToEnter(i) {
			return Note{"sends to sign in, in the code", f.site(i), true}, true
		}
		if f.saysNo(i) && !f.missing(i, s) {
			return Note{"answers " + f.ts[i].t + " in the code", f.site(i), true}, true
		}
		if f.is(i+1, "(") && !skips.MatchString(f.said(span{i + 1, f.par[i+1]})) {
			if fn, name := w.callee(f, i); fn != nil && (w.refuses(fn, 3) || f.leavesWithout(i, s) && w.readsWho(fn, 3)) {
				return Note{name + "() in the code", f.site(i), true}, true
			}
		}
	}
	return Note{}, false
}

func (f *source) saysNo(i int) bool {
	return f.k(i) == 'n' && (f.ts[i].t == "401" || f.ts[i].t == "403") || f.k(i) == 'i' && refusal.MatchString(f.ts[i].t) || f.k(i) == 's' && refused.MatchString(f.ts[i].t)
}

func (w *web) refuses(m *function, left int) bool {
	if no, known := w.no[m]; known || left == 0 {
		return no
	}
	w.no[m] = false
	f, asks := m.f, false
	for i := m.body.a; i < m.body.b; i++ {
		asks = asks || f.k(i) == 'i' && f.is(i+1, "(") && readsUser.MatchString(f.ts[i].t)
		if f.saysNo(i) || f.sendsToEnter(i) || asks && f.is(i, "throw") {
			w.no[m] = true
			break
		}
		if f.k(i) == 'i' && f.is(i+1, "(") {
			if fn, _ := w.callee(f, i); fn != nil && w.refuses(fn, left-1) {
				w.no[m] = true
				break
			}
		}
	}
	return w.no[m]
}

func (w *web) callee(f *source, i int) (*function, string) {
	first := i
	for f.is(first-1, ".") && f.k(first-2) == 'i' {
		first -= 2
	}
	name := f.ts[first].t
	t := w.p.lookup(f, name, deep)
	for j := first + 2; j <= i; j += 2 {
		name += "." + f.ts[j].t
		t = w.p.member(t, f.ts[j].t)
	}
	if f.is(first-1, ".") || first < i && !namesCheck(name) {
		return nil, ""
	}
	return t.fn, name
}

func (f *source) said(s span) string {
	var b strings.Builder
	for i := s.a; i < s.b; i++ {
		if f.k(i) == 'i' {
			b.WriteString(f.ts[i].t + " ")
		}
	}
	return b.String()
}
