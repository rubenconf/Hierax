package scripts

import (
	"regexp"
	"slices"
	"strings"
)

const Tool = "TOOL"

var (
	offers      = regexp.MustCompile(`^(registerTool|tool|addTool|registerResource|registerPrompt)$`)
	doesTool    = regexp.MustCompile(`^(handler|execute|run|callback|cb)$`)
	schemaOf    = regexp.MustCompile(`^(inputSchema|parameters|input_schema)$`)
	pythonMCP   = regexp.MustCompile(`^(FastMCP|MCPServer|Server)$`)
	overHTTP    = regexp.MustCompile(`^(\w*StreamableHTTPServerTransport|SSEServerTransport|createMcpHandler|http_app|streamable_http_app|sse_app|StreamableHTTPSessionManager)$`)
	asksForAuth = regexp.MustCompile(`^(requireBearerAuth|withMcpAuth|experimental_withMcpAuth)$`)
	authOption  = regexp.MustCompile(`^(auth|token_verifier|auth_server_provider)$`)
	byProgram   = regexp.MustCompile(`^(StdioServerTransport|stdio_server)$`)
	webNames    = regexp.MustCompile(`^(streamable-http|http|sse|httpStream)$`)
)

type offer struct {
	http, stdio, auth []Note
}

func (w *web) tools() {
	if !w.p.mcp {
		return
	}
	var all []declared
	o := offer{}
	for _, n := range sorted(w.p.files) {
		f := w.p.files[n]
		if f.py {
			all = append(all, w.pythonTools(f)...)
		} else {
			all = append(all, w.scriptTools(f)...)
		}
		if f.mcp {
			o.look(f)
		}
	}
	for _, d := range all {
		d.method = Tool
		d.checked, d.notes = w.accessOfTool(o, d.h.f.path)
		w.answers(d, "mcp/"+d.path, d.notes)
	}
}

func (w *web) pythonTools(f *source) (r []declared) {
	for _, n := range sorted(f.funcs) {
		m := f.funcs[n]
		for _, d := range m.decos {
			if !f.is(d+1, ".") || !f.is(d+2, "tool") {
				continue
			}
			t := w.p.lookup(f, f.ts[d].t, deep)
			if t.f == nil || !pythonMCP.MatchString(t.f.textAt(t.value.a)) {
				continue
			}
			name := m.name
			if f.is(d+3, "(") {
				if args := f.parts(d + 3); len(args) > 0 && !f.is(args[0].a+1, "=") {
					name = orElse(w.p, f, args[0], name)
				}
				for _, x := range f.fields(span{d + 4, f.par[d+3]}) {
					if x.key == "name" {
						name = orElse(w.p, f, x.span, name)
					}
				}
			}
			r = append(r, declared{path: name, site: f.site(d), at: d, h: handler{fn: m, f: f}})
		}
	}
	return r
}

func orElse(p *project, f *source, s span, other string) string {
	if t, ok := p.constant(f, s, deep); ok && t != "" {
		return t
	}
	return other
}

func (w *web) scriptTools(f *source) (r []declared) {
	for i := range f.ts {
		if f.mcp && f.is(i-1, ".") && f.k(i) == 'i' && offers.MatchString(f.ts[i].t) && f.is(i+1, "(") {
			args := f.parts(i + 1)
			if len(args) < 2 || f.ts[i].t == "registerResource" || f.ts[i].t == "registerPrompt" {
				continue
			}
			if name := orElse(w.p, f, args[0], ""); name != "" {
				r = append(r, declared{path: name, site: f.site(i), at: i, h: w.handler(f, args[len(args)-1])})
			}
		}
		if f.is(i, "{") {
			if d, is := w.toolObject(f, i); is {
				r = append(r, d)
			}
		}
	}
	return r
}

func (w *web) toolObject(f *source, open int) (d declared, is bool) {
	inside := span{open + 1, f.par[open]}
	name, hasSchema := "", false
	d = declared{site: f.site(open), at: open, h: handler{f: f}}
	for _, x := range f.split(inside, ",") {
		key := f.textAt(x.a)
		if f.is(x.a, "async") {
			key = f.textAt(x.a + 1)
		}
		switch {
		case key == "name" && f.is(x.a+1, ":"):
			name, _ = w.p.constant(f, span{x.a + 2, x.b}, deep)
		case schemaOf.MatchString(key):
			hasSchema = true
		case doesTool.MatchString(key) && f.is(x.a+1, ":"):
			d.h = w.handler(f, span{x.a + 2, x.b})
		case doesTool.MatchString(key):
			d.h = handler{f: f, code: x}
		}
	}
	if name == "" || !hasSchema {
		return d, false
	}
	if d.path = name; d.h.fn == nil && d.h.code.b == 0 {
		if !f.mcp {
			return d, false
		}
		d.h.code = f.caseOf(name)
	}
	return d, true
}

func (f *source) caseOf(name string) span {
	for i := range f.ts {
		if !f.is(i, "case") || f.k(i+1) != 's' || f.ts[i+1].t != name || !f.is(i+2, ":") {
			continue
		}
		end := i + 3
		for ; end < len(f.ts) && !f.is(end, "}") && !f.is(end, "case") && !f.is(end, "default"); end++ {
			if f.is(end, "{") || f.is(end, "(") || f.is(end, "[") {
				end = f.par[end]
			}
		}
		return span{i + 3, end}
	}
	return span{}
}

func (o *offer) look(f *source) {
	for i := range f.ts {
		name, note := f.ts[i].t, Note{Text: f.ts[i].t, Site: f.site(i)}
		calls := f.k(i) == 'i' && f.is(i+1, "(")
		switch {
		case calls && asksForAuth.MatchString(name):
			if strings.HasSuffix(name, "Auth") && name != "requireBearerAuth" && !f.has(span{i + 2, f.par[i+1]}, "required") {
				note.Text = "optional: " + name
				continue
			}
			o.auth = append(o.auth, note)
		case calls && overHTTP.MatchString(name):
			o.http = append(o.http, note)
		case calls && byProgram.MatchString(name):
			o.stdio = append(o.stdio, note)
		case f.py && calls && pythonMCP.MatchString(name):
			for _, x := range f.fields(span{i + 2, f.par[i+1]}) {
				if authOption.MatchString(x.key) && !f.is(x.span.a, "None") {
					o.auth = append(o.auth, Note{Text: x.key + " of the server", Site: f.site(x.at)})
				}
			}
		case f.py && calls && (name == "run" || name == "run_async") && f.is(i-1, "."):
			o.runs(f, i)
		}
	}
}

func (o *offer) runs(f *source, i int) {
	note := Note{Text: "run()", Site: f.site(i)}
	for j := i + 2; j < f.par[i+1]; j++ {
		if f.k(j) == 's' && webNames.MatchString(f.ts[j].t) {
			o.http = append(o.http, note)
			return
		}
	}
	if f.par[i+1] == i+2 || f.has(span{i + 2, f.par[i+1]}, "transport") {
		o.stdio = append(o.stdio, note)
	}
}

func (w *web) accessOfTool(o offer, file string) (checked, notes []Note) {
	if n := nearest(o.http, file); n != nil {
		if auth := nearest(o.auth, file); auth != nil {
			return []Note{*auth}, []Note{*auth}
		}
		return w.accessOfRoute(*n), nil
	}
	if n := nearest(o.stdio, file); n != nil {
		return []Note{{Text: "stdio: only the program that starts it", Site: n.Site}}, nil
	}
	return nil, nil
}

func (w *web) accessOfRoute(served Note) (access []Note) {
	file, _, _ := strings.Cut(served.Site, ":")
	for _, r := range w.routes {
		if !strings.HasPrefix(r.Site, file+":") || r.Method == Tool || !strings.Contains(r.Path, "mcp") {
			continue
		}
		if len(r.Access) == 0 {
			return nil
		}
		access = r.Access
	}
	return access
}

func nearest(notes []Note, file string) *Note {
	shared := func(n Note) (same int) {
		for same < min(len(n.Site), len(file)) && n.Site[same] == file[same] {
			same++
		}
		return strings.Count(file[:same], "/")
	}
	if len(notes) == 0 {
		return nil
	}
	best := slices.MaxFunc(notes, func(a, b Note) int { return shared(a) - shared(b) })
	return &best
}
