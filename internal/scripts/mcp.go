package scripts

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/mcp"
)

var (
	aboutMCP  = regexp.MustCompile(`(?i)mcp|modelcontextprotocol`)
	connects  = regexp.MustCompile(`^(StdioClientTransport|StdioServerParameters|(Experimental_)?StdioMCPTransport|StdioTransport|MCPServerStdio|(Streamable(HTTP|Http)|SSE)ClientTransport|StreamableHttpTransport|streamable_?http_client|sse_client|MCPServer(StreamableHttp|StreamableHTTP|HTTP|Sse|SSE)|(experimental_)?createMCPClient|HostedMCPTool|hostedMcpTool)$`)
	manyMCP   = regexp.MustCompile(`^(mcpServers|mcp_servers|MultiServerMCPClient)$`)
	inEnv     = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)+$`)
	mcpKeys   = regexp.MustCompile(`^(authorization_?[tT]oken|authorization|api_?[kK]ey)$`)
	isAddress = regexp.MustCompile(`^https?://`)
)

type field struct {
	key  string
	at   int
	span span
}

func Servers(files []File) (r []mcp.Server) {
	files = slices.DeleteFunc(slices.Clone(files), func(a File) bool { return !aboutMCP.MatchString(a.Text) })
	if len(files) == 0 {
		return nil
	}
	p, in := newProject(files), map[string][]string{}
	for _, n := range sorted(p.files) {
		f := p.files[n]
		for _, s := range p.serversIn(f, span{0, len(f.ts)}) {
			r = append(r, s.Server)
			if !slices.Contains(in[n], s.Name) {
				in[n] = append(in[n], s.Name)
			}
		}
	}
	return p.toolCalls(mcp.Distinct(r), in)
}

type serverAt struct {
	mcp.Server
	at int
}

func (p *project) serversIn(f *source, s span) (r []serverAt) {
	if !f.mcp {
		return nil
	}
	for i := s.a; i < s.b; i++ {
		var found []serverAt
		end, name := i, f.ts[i].t
		opens := f.is(i+1, "(") || f.is(i+1, ":") || f.is(i+1, "=")
		switch {
		case manyMCP.MatchString(name) && opens:
			found, end = p.severalServers(f, i)
		case f.k(i) == 'i' && f.is(i+1, "(") && (connects.MatchString(name) || name == "Client" && strings.HasPrefix(f.imports[name].from, "fastmcp")):
			end = f.par[i+1]
			if found = p.serversIn(f, span{i + 2, end}); found == nil {
				found = p.server(f, i, span{i + 2, end}, "")
			}
		case f.is(i, "{") && f.isToolOfMCP(i):
			end = f.par[i]
			found = p.server(f, i, span{i + 1, end}, "")
		}
		r, i = append(r, found...), max(i, end)
	}
	return r
}

func (f *source) isToolOfMCP(open int) bool {
	return slices.ContainsFunc(f.fields(span{open + 1, f.par[open]}), func(x field) bool {
		value, _ := f.text(x.span)
		return x.key == "type" && value == "mcp"
	})
}

func (p *project) severalServers(f *source, i int) (r []serverAt, end int) {
	open := i + 2
	if f.is(i+1, "(") && f.is(open, "connections") {
		open += 2
	}
	switch {
	case f.is(open, "["):
		for _, x := range f.parts(open) {
			if f.is(x.a, "{") {
				r = append(r, p.server(f, x.a, span{x.a + 1, f.par[x.a]}, "")...)
			} else {
				r = append(r, p.serversIn(f, x)...)
			}
		}
	case f.is(open, "{"):
		for _, x := range f.fields(span{open + 1, f.par[open]}) {
			if manyMCP.MatchString(x.key) {
				return p.severalServers(f, x.at)
			}
			if f.is(x.span.a, "{") {
				r = append(r, p.server(f, x.at, span{x.span.a + 1, f.par[x.span.a]}, x.key)...)
			}
		}
	default:
		return nil, i
	}
	return r, f.par[open]
}

func (p *project) server(f *source, at int, inside span, name string) []serverAt {
	s := serverAt{mcp.Server{Name: name, Site: f.site(at)}, at}
	command, address, variable := "", "", ""
	var args []string
	for _, x := range f.fieldsWithin(inside) {
		value, isText := p.constant(f, x.span, deep)
		switch x.key {
		case "command", "fullCommand":
			command = cmp.Or(value, "a program decided at run time")
		case "args":
			args = f.texts(x.span)
		case "url", "server_url", "serverUrl":
			address, variable = p.addressOf(f, x.span)
		case "name", "server_label", "serverLabel":
			s.Name = cmp.Or(s.Name, value)
		case "env", "headers":
			for _, e := range f.fieldsWithin(x.span) {
				given, _ := f.text(e.span)
				s.Give(e.key, given)
			}
		default:
			if mcpKeys.MatchString(x.key) {
				if !isText {
					value = ""
				}
				s.Give(x.key, value)
			}
		}
	}
	if command == "" && address == "" && variable == "" {
		address, variable = p.addressOf(f, inside)
	}
	s.Start(command, args)
	s.At(address)
	if s.Runs == "" && s.Host == "" && variable == "" && !connects.MatchString(f.ts[at].t) {
		return nil
	}
	_, program, _ := strings.Cut(s.Runs, " ")
	s.Name = cmp.Or(s.Name, s.Host, program, s.Runs, variable, "decided at run time")
	return []serverAt{s}
}

func (p *project) addressOf(f *source, s span) (address, variable string) {
	for i := s.a; i < s.b; i++ {
		switch {
		case f.k(i) == 's' && isAddress.MatchString(f.ts[i].t):
			return f.ts[i].t, ""
		case inEnv.MatchString(f.ts[i].t):
			variable = cmp.Or(variable, f.ts[i].t)
		case f.k(i) == 'i' && !f.is(i-1, "."):
			if t, ok := p.constant(f, span{i, i + 1}, deep); ok && isAddress.MatchString(t) {
				return t, ""
			}
		}
	}
	return "", variable
}

func (f *source) fields(s span) (r []field) {
	for _, x := range f.split(s, ",") {
		if (f.k(x.a) == 'i' || f.k(x.a) == 's') && (f.is(x.a+1, ":") || f.py && f.is(x.a+1, "=")) {
			r = append(r, field{f.ts[x.a].t, x.a, span{x.a + 2, x.b}})
		}
	}
	return r
}

func (f *source) fieldsWithin(s span) (r []field) {
	for _, x := range f.split(s, ",") {
		if own := f.fields(x); own != nil {
			r = append(r, own...)
			if own[0].key == "env" || own[0].key == "headers" || own[0].key == "args" {
				continue
			}
		}
		for i := x.a; i < x.b; i++ {
			if f.is(i, "{") || f.is(i, "(") {
				r = append(r, f.fieldsWithin(span{i + 1, f.par[i]})...)
				i = f.par[i]
			}
		}
	}
	return r
}

func (p *project) serversOf(f *source, s span, left int) (r []serverAt) {
	r = p.serversIn(f, s)
	if left == 0 {
		return r
	}
	for i := s.a; i < s.b; i++ {
		if f.k(i) != 'i' || f.is(i-1, ".") {
			continue
		}
		if t := p.lookup(f, f.ts[i].t, deep); t.f != nil && t.cls == nil && t.f.mcp && !(t.f == f && t.value.a <= i && i < t.value.b) {
			for _, x := range p.serversOf(t.f, t.value, left-1) {
				x.at = i
				r = append(r, x)
			}
		}
	}
	return r
}

const ServerPrefix = "MCP server "

func (x *body) mcpServers(s span) {
	if !x.p.mcp {
		return
	}
	for _, m := range x.p.serversOf(x.f, s, 3) {
		x.to(x.put("external", ServerPrefix+m.Name, "tools", m.Site), m.at, false)
	}
}
