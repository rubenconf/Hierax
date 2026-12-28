package containers

import (
	"cmp"
	"io/fs"
	"path"
	"slices"

	"hierax/internal/yaml"
)

const maxAlternatives = 4

func (s *System) alternatives(root fs.FS, dockers []string) {
	for _, o := range s.Others {
		if len(s.Alternatives) == maxAlternatives || path.Dir(o) != path.Dir(s.File) || !whole(yaml.Read(read(root, o))) {
			continue
		}
		a := newSystem(o)
		a.compose(root, "", o)
		a.borrow(s)
		a.finish(root)
		for _, f := range append([]string{s.File}, s.Others...) {
			if f != o {
				a.Others = append(a.Others, f)
			}
		}
		s.Alternatives = append(s.Alternatives, a)
	}
	if k := readCluster(root, dockers); k != nil {
		k.borrow(s)
		k.finish(root)
		k.Others = append(k.Others, s.File)
		s.Alternatives = append(s.Alternatives, k)
	}
}

func whole(doc *yaml.Entry) bool {
	services := doc.At("services").Inside
	return len(services) > 0 && !slices.ContainsFunc(services, func(e *yaml.Entry) bool { return e.At("image").Line == 0 && e.At("build").Line == 0 })
}

func (s *System) borrow(from *System) {
	for i := range s.Containers {
		if c, o := &s.Containers[i], from.find("", s.Containers[i].Name); o != nil && c.Built == "" && o.Built != "" {
			c.homes, c.Base, c.Data = o.homes, o.Image, c.Data || o.Data
			s.Borrowed = append(s.Borrowed, c.ID)
		}
	}
}

func (s *System) Files() []string {
	if s == nil {
		return nil
	}
	r := []string{s.File}
	for _, a := range s.Alternatives {
		r = append(r, a.File)
	}
	return r
}

func (s *System) Pick(file string) *System {
	if s != nil {
		for _, a := range s.Alternatives {
			if a.File == file {
				return a
			}
		}
	}
	return s
}

func (c Container) Made() string { return cmp.Or(c.Base, c.Image) }
