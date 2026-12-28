package containers

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/yaml"
)

type Mount struct {
	Kind     string `json:"kind"`
	From     string `json:"from"`
	To       string `json:"to"`
	ReadOnly bool   `json:"readOnly"`
	Site     string `json:"site"`
}

type Store struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	External bool   `json:"external"`
	Users    []Use  `json:"users"`
}

type Use struct {
	ID       string `json:"id"`
	To       string `json:"to"`
	ReadOnly bool   `json:"readOnly"`
	Site     string `json:"site"`
}

var (
	variable = regexp.MustCompile(`\$\{(\w+)[^{}]*\}`)
	ofDrive  = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
)

func (c *Container) mounts(e *yaml.Entry, file string, real func(string) string) {
	for _, v := range e.At("volumes").Inside {
		m := Mount{Site: site(file, v.Line)}
		if len(v.Inside) > 0 {
			m.From, m.To, m.ReadOnly = clean(v.At("source").Value), clean(cmp.Or(v.At("target").Value, v.At("destination").Value)), v.At("read_only").Value == "true"
			if v.At("type").Value == "tmpfs" {
				m.Kind = "memory"
			}
		} else {
			m.From, m.To, m.ReadOnly = splitMount(clean(v.Value))
		}
		switch {
		case m.Kind != "":
		case m.From == "":
			m.Kind = "unnamed"
		case strings.HasPrefix(m.From, "."):
			m.Kind, m.From = "project", path.Join(path.Dir(file), m.From)
		case strings.HasPrefix(m.From, "/"), strings.HasPrefix(m.From, "~"), strings.HasPrefix(m.From, "$"), ofDrive.MatchString(m.From):
			m.Kind = "folder"
			if m.From != "/" {
				m.From = strings.TrimSuffix(m.From, "/")
			}
		default:
			m.Kind, m.From = "volume", real(m.From)
		}
		c.mount(m)
	}
	for _, t := range append([]*yaml.Entry{e.At("tmpfs")}, e.At("tmpfs").Inside...) {
		if t.Value != "" {
			to, _, _ := strings.Cut(t.Value, ":")
			c.mount(Mount{Kind: "memory", To: to, Site: site(file, t.Line)})
		}
	}
}

func (c *Container) mount(m Mount) {
	if i := slices.IndexFunc(c.Mounts, func(x Mount) bool { return x.To == m.To }); i >= 0 {
		c.Mounts[i] = m
		return
	}
	c.Mounts = append(c.Mounts, m)
}

func clean(s string) string { return variable.ReplaceAllString(plainValue(s), "${$1}") }

func splitMount(s string) (from, to string, readOnly bool) {
	drive := ""
	if ofDrive.MatchString(s) {
		drive, s = s[:2], s[2:]
	}
	parts := strings.Split(s, ":")
	if len(parts) == 1 {
		return "", drive + s, false
	}
	return drive + parts[0], parts[1], len(parts) > 2 && slices.Contains(strings.Split(parts[2], ","), "ro")
}

func (s *System) stores(external map[string]bool) {
	for _, c := range s.Containers {
		for _, m := range c.Mounts {
			if m.Kind == "memory" || m.Kind == "unnamed" {
				continue
			}
			i := slices.IndexFunc(s.Stores, func(x Store) bool { return x.Kind == m.Kind && x.Name == m.From })
			if i < 0 {
				i = len(s.Stores)
				s.Stores = append(s.Stores, Store{Kind: m.Kind, Name: m.From, External: m.Kind == "volume" && external[m.From]})
			}
			s.Stores[i].Users = append(s.Stores[i].Users, Use{c.ID, m.To, m.ReadOnly, m.Site})
		}
	}
}

func (s *System) Inside(outer Store) (names []string) {
	for _, x := range s.Stores {
		if x.Kind == outer.Kind && x.Kind != "volume" && x.Name != outer.Name && (outer.Name == "/" || strings.HasPrefix(x.Name, outer.Name+"/")) {
			names = append(names, x.Name)
		}
	}
	return names
}
