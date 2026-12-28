package code

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"hierax/internal/calls"
	"hierax/internal/folders"
	"hierax/internal/forms"
	"hierax/internal/network"
)

type original struct {
	routes   []Route
	program  *calls.Program
	followed bool
}

func (r *Result) Sources(wanted func(ext string) bool) (list []forms.File) {
	if r == nil || r.files == nil {
		return nil
	}
	fs.WalkDir(r.files, ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && name != "." && (folders.Skip(name) || notOwn.MatchString(d.Name()) || beside.MatchString(d.Name()) && !folders.InSource(name)):
			return fs.SkipDir
		case !d.Type().IsRegular() || !wanted(path.Ext(name)) || !readable(name) || isTest.MatchString(d.Name()) || strings.HasPrefix(d.Name(), ".env"):
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > maxFile {
			return nil
		}
		if b, err := fs.ReadFile(r.files, name); err == nil {
			list = append(list, forms.File{Path: name, Text: string(b)})
		}
		return nil
	})
	return list
}

func (r *Result) Has(place string) bool {
	if r == nil || r.files == nil {
		return false
	}
	_, err := fs.Stat(r.files, strings.Trim(place, "/"))
	return err == nil
}

func (r *Result) SourcesOf(learnt []forms.Form) []forms.File {
	return r.Sources(func(ext string) bool {
		return slices.ContainsFunc(learnt, func(f forms.Form) bool { return f.Ext == ext && ext != "" })
	})
}

func (r *Result) Suspects() []forms.Suspect {
	known := map[string][]int{}
	for _, x := range r.Routes {
		file, line := forms.Split(x.Site)
		known[file] = append(known[file], line)
	}
	files := r.Sources(func(ext string) bool { return languages[ext] != "" || spoken[ext] || ext == ".php" })
	return forms.Suspects(files, func(file string, line int) bool {
		return isPage[path.Ext(file)] && strings.HasSuffix(file, ".html") || slices.Contains(known[file], line)
	})
}

func (r *Result) PortsWritten() []network.Written {
	var files []network.File
	for _, f := range r.Sources(func(ext string) bool { return languages[ext] != "" || ext == ".php" }) {
		files = append(files, network.File{Path: f.Path, Text: f.Text})
	}
	return slices.DeleteFunc(network.PortsWritten(files), func(w network.Written) bool {
		return r.Reach != nil && slices.ContainsFunc(r.Reach.Doors, func(d network.Door) bool { return d.Port == w.Port })
	})
}

func (r *Result) Apply(found forms.Found) {
	if r.before == nil {
		r.before = &original{slices.Clone(r.Routes), r.Program, r.Followed}
	}
	for _, x := range r.before.routes {
		if x.fn != nil {
			x.fn.Name = x.Method + " " + x.Path
		}
	}
	r.Routes, r.Program, r.Followed = slices.Clone(r.before.routes), r.before.program, r.before.followed
	if len(found.Routes) == 0 {
		return
	}
	for _, x := range found.Routes {
		r.learnt(x)
	}
	slices.SortStableFunc(r.Routes, func(a, b Route) int { return strings.Compare(a.Path, b.Path) })
	p := &calls.Program{Sites: map[string]string{}, Comments: map[string]string{}}
	if old := r.before.program; old != nil {
		q := *old
		p = &q
	}
	p.Functions, p.Triggers = slices.Clone(p.Functions), slices.DeleteFunc(slices.Clone(p.Triggers), func(t calls.Trigger) bool {
		return t.Kind == "request" && slices.ContainsFunc(r.Routes, func(x Route) bool { return x.fn == t.F })
	})
	for _, x := range r.Routes {
		if x.fn != nil {
			p.Triggers = append(p.Triggers, calls.Trigger{Kind: "request", Text: x.fn.Name, F: x.fn})
		}
		if x.fn != nil && !slices.Contains(p.Functions, x.fn) {
			p.Functions = append(p.Functions, x.fn)
		}
	}
	r.Program, r.Followed = p, true
}

func (r *Result) learnt(x forms.Route) {
	file, _ := forms.Split(x.Site)
	var access []Quote
	for _, c := range x.Access {
		access = append(access, Quote{Text: c.Text + " (interpreted)", Site: c.Site, Inferred: true})
	}
	same := func(o Route) bool {
		at, line := forms.Split(o.Site)
		written := at == file && line >= x.First && line <= x.Last && sameEnd(o.Path, x.Path)
		return (written || o.Path == x.Path) && (o.Method == x.Method || o.Method == "ANY" || x.Method == "ANY")
	}
	if i := slices.IndexFunc(r.Routes, same); i >= 0 {
		o := &r.Routes[i]
		if pieces(x.Path) >= pieces(o.Path) {
			o.Path = x.Path
		}
		if o.Method == "ANY" {
			o.Method = x.Method
		}
		o.Access = append(slices.Clone(o.Access), access...)
		if o.fn != nil {
			o.fn.Name, o.fn.Says = o.Method+" "+o.Path, says(o.Access)
		}
		return
	}
	n := Route{Method: x.Method, Path: x.Path, Site: x.Site, Access: access, Action: "interpreted by the chat", ActionSite: x.Site}
	n.fn = &calls.Function{Method: true, Kind: "start", Owner: path.Base(file), Name: x.Method + " " + x.Path, Site: x.Site, Starts: true, Says: says(access)}
	if x.HandlerSite != "" {
		n.Action, n.ActionSite = x.Handler, x.HandlerSite
		if to := r.functionAt(x.HandlerSite); to != nil {
			n.fn.CallsTo = []calls.Call{{To: to, Site: x.Site}}
		}
	}
	n.Tables, n.View = reached(n.fn)
	r.Routes = append(r.Routes, n)
}

func pieces(address string) int { return strings.Count(strings.Trim(address, "/"), "/") }

func sameEnd(a, b string) bool {
	x, y := strings.Split(strings.Trim(a, "/"), "/"), strings.Split(strings.Trim(b, "/"), "/")
	for i := 1; i <= min(len(x), len(y)); i++ {
		p, q := x[len(x)-i], y[len(y)-i]
		if p != q && p != "" && q != "" && !(strings.HasPrefix(p, "{") && strings.HasPrefix(q, "{")) && !(strings.HasPrefix(p, ":") && strings.HasPrefix(q, "{")) {
			return false
		}
	}
	return true
}

func (r *Result) functionAt(site string) *calls.Function {
	if r.before.program == nil {
		return nil
	}
	i := slices.IndexFunc(r.before.program.Functions, func(f *calls.Function) bool { return f.Site == site })
	if i < 0 {
		return nil
	}
	return r.before.program.Functions[i]
}
