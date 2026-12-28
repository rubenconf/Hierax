package code

import (
	"path"
	"slices"
	"strings"
)

type TableUse struct {
	Table        string   `json:"table"`
	Model        string   `json:"model"`
	Writes       bool     `json:"writes"`
	Site         string   `json:"site"`
	ByConvention bool     `json:"byConvention"`
	Columns      []string `json:"columns,omitempty"`
}

func (p *project) includedOnes(f *source, r []*source) []*source {
	if slices.Contains(r, f) || len(r) > 200 {
		return r
	}
	r = append(r, f)
	for i := range f.ts {
		if g := p.included(f, i); g != nil {
			r = p.includedOnes(g, r)
		}
	}
	return r
}

func (p *project) included(f *source, i int) *source {
	if f.k(i) != 'i' || f.is(i-1, "->") || f.is(i-1, "::") {
		return nil
	}
	switch strings.ToLower(f.ts[i].t) {
	case "require", "require_once", "include", "include_once":
	default:
		return nil
	}
	j := i + 1
	for j < len(f.ts) && !f.is(j, ";") {
		j++
	}
	return p.file(f, stretch{"", i + 1, j})
}

func (p *project) file(f *source, x stretch) *source {
	if f.is(x.a, "(") {
		return p.file(f, stretch{"", x.a + 1, f.par[x.a]})
	}
	base := path.Dir(f.route)
	if f.is(x.a, "base_path") && f.is(x.a+1, "(") {
		base, x = p.home, stretch{"", x.a + 2, f.par[x.a+1]}
	} else if f.is(x.a, "__DIR__") {
		x.a += 2
	} else if f.is(x.a, "dirname") && f.is(x.a+2, "__DIR__") {
		base, x.a = path.Dir(base), f.par[x.a+1]+2
	}
	s, ok := f.text(x)
	if !ok {
		return nil
	}
	return p.sources[path.Join(base, s)]
}
