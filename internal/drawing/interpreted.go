package drawing

import (
	"slices"
	"strings"

	"hierax/internal/code"
	"hierax/internal/interpret"
)

func (h *Facts) With(found []interpret.Finding) *Facts {
	if h == nil || len(found) == 0 || len(h.seen) > 0 {
		return h
	}
	c := *h
	c.routes = slices.Clone(h.routes)
	for _, f := range found {
		if f.Kind == "request" {
			c.answers(f)
		}
	}
	for _, f := range found {
		if f.Of == "" {
			continue
		}
		for i := range c.routes {
			if r := &c.routes[i]; r.Method+" "+r.Path == f.Of {
				interpreted(r, f)
			}
		}
	}
	return &c
}

func interpreted(r *code.Route, f interpret.Finding) {
	switch f.Kind {
	case "access":
		r.Access = append(slices.Clone(r.Access), code.Quote{Text: f.What + " (interpreted)", Site: f.Site, Inferred: true})
	case "table":
		r.Tables = append(slices.Clone(r.Tables), code.TableUse{Table: f.What, Site: f.Site, Writes: r.Method != "GET" && r.Method != "ANY"})
	}
}

func (h *Facts) FilesOf(request string) (r []string) {
	add := func(site string) {
		file, _, _ := strings.Cut(site, ":")
		if file != "" && !slices.Contains(r, file) {
			r = append(r, file)
		}
	}
	for _, x := range h.routes {
		if x.Method+" "+x.Path != request {
			continue
		}
		add(x.Site)
		add(x.ActionSite)
	}
	if h.program == nil {
		return r
	}
	for _, t := range h.program.startups {
		if t.Kind == "request" && t.Text == request {
			for f := range follow(t.F) {
				add(f.Site)
			}
		}
	}
	return r
}

func (h *Facts) HandlerOf(q Request) string {
	for _, r := range h.routes {
		if r.Path == q.Path && strings.Contains(r.Method, q.Method) && r.ActionSite != "" {
			return r.ActionSite
		}
	}
	return q.Site
}

func (h *Facts) answers(f interpret.Finding) {
	method, address, has := strings.Cut(f.What, " ")
	if !has {
		method, address = "ANY", f.What
	}
	same := func(r code.Route) bool {
		return r.Path == address && (r.Method == method || r.Method == "ANY" || method == "ANY")
	}
	if !slices.ContainsFunc(h.routes, same) {
		h.routes = append(h.routes, code.Route{Method: method, Path: address, Site: f.Site, Action: "interpreted by " + f.By, ActionSite: f.Site})
	}
}
