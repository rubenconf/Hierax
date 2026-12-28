package scripts

import "slices"

type Offer struct {
	Name  string
	Takes []string
}

func Offered(files []File) (r []Offer) {
	p := newProject(files)
	if !p.mcp {
		return nil
	}
	w := &web{p: p, t: p.tracer(), routers: map[string]*router{}, no: map[*function]bool{}}
	for _, n := range sorted(p.files) {
		f := p.files[n]
		if f.py {
			for _, d := range append(w.pythonTools(f), w.pythonObjects(f)...) {
				r = append(r, Offer{d.path, w.takenBy(f, d)})
			}
			continue
		}
		for _, d := range w.scriptTools(f) {
			r = append(r, Offer{d.path, w.takenBy(f, d)})
		}
	}
	return r
}

func (w *web) pythonObjects(f *source) (r []declared) {
	for i := range f.ts {
		if !f.is(i, "Tool") || !f.is(i+1, "(") {
			continue
		}
		for _, x := range f.fields(span{i + 2, f.par[i+1]}) {
			if name, ok := w.p.constant(f, x.span, deep); ok && x.key == "name" && name != "" {
				r = append(r, declared{path: name, site: f.site(i), at: i})
			}
		}
	}
	return r
}

func (w *web) takenBy(f *source, d declared) (names []string) {
	if f.py && d.h.fn != nil {
		for _, x := range f.split(d.h.fn.params, ",") {
			if name := f.textAt(x.a); name != "" && name != "self" && name != "ctx" {
				names = append(names, name)
			}
		}
		return names
	}
	given := []span{{d.at, d.at + 1}}
	if !f.is(d.at, "{") {
		given = f.parts(d.at + 1)
	}
	for i, x := range given {
		if !f.is(x.a, "{") {
			if f.py {
				names = append(names, w.schemaIn(f, []span{x})...)
			}
			continue
		}
		options := f.fields(span{x.a + 1, f.par[x.a]})
		if at := slices.IndexFunc(options, func(o field) bool { return schemaOf.MatchString(o.key) }); at >= 0 {
			return w.keysOfSchema(f, options[at].span, 2)
		}
		if i > 0 && i < len(given)-1 {
			return w.keysOfSchema(f, x, 2)
		}
	}
	return names
}

func (w *web) schemaIn(f *source, args []span) (names []string) {
	for _, x := range args {
		for _, o := range f.fields(x) {
			if schemaOf.MatchString(o.key) {
				names = w.keysOfSchema(f, o.span, 2)
			}
		}
	}
	return names
}

func (w *web) keysOfSchema(f *source, s span, jumps int) []string {
	for i := s.a; i < s.b; i++ {
		if f.is(i, "{") {
			for _, x := range f.fields(span{i + 1, f.par[i]}) {
				if x.key == "properties" && f.is(x.span.a, "{") {
					return f.keysIn(x.span.a)
				}
			}
			return f.keysIn(i)
		}
	}
	for i := s.a; i < s.b && jumps > 0; i++ {
		if f.k(i) != 'i' || f.is(i-1, ".") || f.is(i+1, "(") {
			continue
		}
		if t := w.p.lookup(f, f.ts[i].t, deep); t.f != nil {
			if keys := w.keysOfSchema(t.f, t.value, jumps-1); len(keys) > 0 {
				return keys
			}
		}
	}
	return nil
}

func (f *source) keysIn(open int) (names []string) {
	for _, x := range f.fields(span{open + 1, f.par[open]}) {
		names = append(names, x.key)
	}
	return names
}
