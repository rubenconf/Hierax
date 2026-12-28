package code

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/scripts"
)

var helps = map[string]bool{".prisma": true, ".jinja": true, ".jinja2": true, ".ejs": true, ".hbs": true, ".xml": true}

func (r *Result) followScripts(files, more []generalFile) bool {
	var list []scripts.File
	for _, a := range append(slices.Clone(files), more...) {
		if !strings.Contains(a.route, ".min.") {
			list = append(list, scripts.File{Path: a.route, Text: a.text})
		}
	}
	read := scripts.Read(list)
	if read == nil {
		return false
	}
	quotes := func(notes []scripts.Note) (q []Quote) {
		for _, n := range notes {
			q = append(q, Quote{n.Text, n.Site, n.Inferred})
		}
		return q
	}
	for _, x := range read.Routes {
		if x.Fn.Says = says(quotes(x.Access)); x.Page && len(x.Access) == 0 {
			x.Fn.Says = "It only shows a page."
		}
		n := Route{Method: x.Method, Path: x.Path, Site: x.Site, Access: quotes(x.Access), Others: quotes(x.Others), Action: x.Action, ActionSite: x.ActionSite, Page: x.Page, fn: x.Fn}
		n.Tables, n.View = reached(x.Fn)
		for _, s := range read.Program.Functions {
			i := slices.IndexFunc(s.CallsTo, func(c calls.Call) bool { return c.Asks && c.To == x.Fn })
			if s.Kind == "screen" && i >= 0 {
				from, _, _ := strings.Cut(s.CallsTo[i].Site, ":")
				n.UsedFrom = append(n.UsedFrom, Quote{Text: from, Site: s.CallsTo[i].Site})
			}
		}
		r.Routes = append(r.Routes, n)
	}
	r.join(read.Program)
	r.askedFrom(scriptsOf(files))
	r.leftOut(files)
	return true
}

func says(access []Quote) string {
	if len(access) == 0 {
		return "Access: none found in the code."
	}
	var a []string
	for _, q := range access {
		a = append(a, q.Text)
	}
	return "Access: " + strings.Join(a, ", ") + "."
}

func (r *Result) leftOut(files []generalFile) {
	known, lost, first := map[string]bool{}, 0, ""
	for _, x := range r.Routes {
		f, _, _ := strings.Cut(x.Site, ":")
		known[f] = true
	}
	for _, a := range files {
		if known[a.route] || !strings.Contains(a.text, `('/`) && !strings.Contains(a.text, `("/`) || path.Ext(a.route) == ".html" {
			continue
		}
		for _, m := range declares.FindAllStringSubmatchIndex(a.text, -1) {
			if s := a.text[m[0]:m[1]]; !strings.HasSuffix(strings.TrimSpace(s), ",") || strings.Contains(s, "axios") {
				continue
			}
			at := a.route + ":" + strconv.Itoa(1+strings.Count(a.text[:m[0]], "\n"))
			if slices.ContainsFunc(r.Routes, func(x Route) bool {
				return strings.HasSuffix(strings.TrimSuffix(x.Path, "/"), strings.TrimSuffix(a.text[m[6]:m[7]], "/"))
			}) {
				continue
			}
			if lost++; first == "" {
				first = at
			}
		}
	}
	if lost > 0 {
		r.Notices = append(r.Notices, fmt.Sprintf("%d places look like an endpoint but could not be followed. The first one is %s.", lost, first))
	}
}
