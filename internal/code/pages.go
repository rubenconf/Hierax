package code

import (
	"path"
	"slices"
	"strings"

	"hierax/internal/scripts"
)

type Page struct {
	File   string   `json:"file"`
	Fields []string `json:"fields"`
}

func PageName(file string) string {
	name, folder := path.Base(file), path.Base(path.Dir(file))
	if path.Ext(name) == ".html" {
		return name
	}
	name = strings.TrimSuffix(name, path.Ext(name))
	if (name == "index" || name == "page" || name == "+page") && folder != "src" && folder != "." {
		return folder
	}
	return name
}

func (r *Result) askedFrom(files []scripts.File) {
	files = slices.DeleteFunc(files, func(f scripts.File) bool {
		built := len(f.Text) > 20000 && len(f.Text) > 400*strings.Count(f.Text, "\n")
		return !isPage[path.Ext(f.Path)] || strings.Contains(f.Path, ".min.") || built
	})
	list := make([]scripts.Address, len(r.Routes))
	for i, x := range r.Routes {
		list[i] = scripts.Address{Method: x.Method, Path: x.Path}
	}
	from := map[int][]Quote{}
	for _, p := range scripts.Parts(files, list) {
		r.Pages = append(r.Pages, Page{p.File, p.Fields})
		for _, a := range p.Asks {
			from[a.Route] = append(from[a.Route], Quote{Text: p.File, Site: a.Site})
			for _, s := range a.Sends {
				if x := &r.Routes[a.Route]; !slices.Contains(x.Sends, s) {
					x.Sends = append(x.Sends, s)
				}
			}
		}
	}
	for i := range r.Routes {
		x := &r.Routes[i]
		x.UsedFrom = slices.DeleteFunc(x.UsedFrom, func(q Quote) bool {
			if slices.ContainsFunc(r.Pages, func(p Page) bool { return p.File == q.Text }) {
				return !slices.ContainsFunc(from[i], func(o Quote) bool { return o.Text == q.Text })
			}
			e := path.Ext(q.Text)
			return from[i] != nil && (e == ".js" || e == ".ts" || e == ".mjs")
		})
		for _, q := range from[i] {
			if !slices.ContainsFunc(x.UsedFrom, func(o Quote) bool { return o.Text == q.Text }) {
				x.UsedFrom = append(x.UsedFrom, q)
			}
		}
	}
}

func scriptsOf(files []generalFile) (r []scripts.File) {
	for _, f := range files {
		r = append(r, scripts.File{Path: f.route, Text: f.text})
	}
	return r
}
