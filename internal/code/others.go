package code

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/outline"
)

var isPage = map[string]bool{".html": true, ".js": true, ".mjs": true, ".jsx": true, ".ts": true, ".tsx": true, ".vue": true, ".svelte": true}

func (r *Result) followOthers(files, more []generalFile) bool {
	var list []outline.File
	for _, a := range append(slices.Clone(files), more...) {
		if e := path.Ext(a.route); outline.Languages[e] != "" || e == ".xml" {
			list = append(list, outline.File{Path: a.route, Text: a.text})
		}
	}
	read := outline.Read(list)
	if read == nil {
		return false
	}
	if read.Skipped > 0 {
		r.Notices = append(r.Notices, fmt.Sprintf("%d calls could go to more than 3 places, and they are not drawn.", read.Skipped))
	}
	r.about, r.seen = read.About, read.Seen
	for _, n := range read.Open {
		r.Open = append(r.Open, Quote{n.Text, n.Site, false})
	}
	if len(read.Program.Triggers) == 0 {
		r.join(read.Program)
		return false
	}
	quotes := func(notes []outline.Note) (q []Quote) {
		for _, n := range notes {
			q = append(q, Quote{n.Text, n.Site, n.Inferred})
		}
		return q
	}
	where, first := map[string][]int{}, len(r.Routes)
	for _, x := range read.Routes {
		n := Route{Method: x.Method, Path: x.Path, Site: x.Site, Access: quotes(x.Access), Others: quotes(x.Others), Action: x.Action, ActionSite: x.ActionSite, fn: x.Fn}
		x.Fn.Says = says(n.Access)
		n.Tables, _ = reached(x.Fn)
		where[x.Path] = append(where[x.Path], len(r.Routes))
		r.Routes = append(r.Routes, n)
	}
	r.mentioned(files, where)
	r.askedFrom(scriptsOf(files))
	screens := map[string]*calls.Function{}
	for _, x := range r.Routes[first:] {
		for _, u := range x.UsedFrom {
			if !isPage[path.Ext(u.Text)] {
				continue
			}
			s := screens[u.Text]
			if s == nil {
				s = &calls.Function{Method: true, Kind: "screen", Owner: PageName(u.Text), Name: "open", Site: u.Text + ":1"}
				screens[u.Text] = s
				read.Program.Functions = append(read.Program.Functions, s)
				read.Program.Sites[s.Owner] = s.Site
			}
			s.CallsTo = append(s.CallsTo, calls.Call{To: x.fn, Site: u.Site, Asks: true})
		}
	}
	r.join(read.Program)
	return true
}

func (r *Result) join(p *calls.Program) {
	isUnknown := func(f *calls.Function) bool { return f.Loose && r.isMain(f) }
	r.Followed = r.Followed || len(p.Triggers) > 0 && !slices.ContainsFunc(p.Functions, isUnknown)
	if r.Program == nil {
		r.Program = p
		return
	}
	r.Program.Functions = append(r.Program.Functions, p.Functions...)
	r.Program.Triggers = append(r.Program.Triggers, p.Triggers...)
	for k, v := range p.Sites {
		if r.Program.Sites[k] == "" {
			r.Program.Sites[k] = v
		}
	}
}

func (r *Result) HasCalls() bool {
	return r.Program != nil && (len(r.Program.Triggers) > 0 || slices.ContainsFunc(r.Program.Functions, r.isMain))
}

func (r *Result) isMain(f *calls.Function) bool {
	file, _, _ := strings.Cut(f.Site, ":")
	return len(r.Languages) > 0 && languages[path.Ext(file)] == r.Languages[0]
}

func (r *Result) settled() map[string]bool {
	s := map[string]bool{}
	for x := range r.seen {
		s["request "+x], s["file "+x], s["access "+x] = true, true, true
	}
	for _, x := range r.Routes {
		s["request "+x.Site], s["file "+x.Site] = true, true
		for _, q := range append(slices.Clone(x.Access), x.Others...) {
			s["access "+q.Site], s["request "+q.Site], s["file "+q.Site] = true, true, true
		}
	}
	if r.Program != nil {
		for _, f := range r.Program.Functions {
			for _, c := range f.CallsTo {
				if c.To.Table != "" {
					s["table "+c.Site] = true
				}
			}
		}
	}
	if r.Reach != nil {
		for _, d := range r.Reach.Doors {
			s["port "+d.Site] = true
		}
		for _, e := range r.Reach.Exits {
			for _, x := range e.Sites {
				s["talks "+x] = true
			}
			for _, u := range e.URLs {
				s["talks "+u.Site] = true
			}
		}
	}
	return s
}

func isMapper(file, text string) bool {
	return path.Ext(file) != ".xml" || strings.Contains(text, "<mapper")
}
