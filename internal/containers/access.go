package containers

import (
	"cmp"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/yaml"
)

type Reach struct {
	Containers []string `json:"containers"`
	Unused     []string `json:"unused"`
	Internet   string   `json:"internet"`
	Path       []string `json:"path"`
}

var (
	ofComputer = regexp.MustCompile(`^(/|/(etc|root|home|boot|dev|proc|sys|usr|bin|lib|run|var|var/run|var/lib|var/lib/docker|var/lib/docker/.+))$`)
	isKey      = regexp.MustCompile(`(?i)(passw|pwd|secret|token|api_?key|private_?key|access_?key)`)
	keyInURL   = regexp.MustCompile(`://[^/\s:@]*:[^/\s$@]+@`)
)

func (c *Container) box(e *yaml.Entry, file string) {
	add := func(to *[]Note, what string, line int) {
		if !slices.ContainsFunc(*to, func(n Note) bool { return n.Text == what }) {
			*to = append(*to, Note{what, site(file, line)})
		}
	}
	for _, x := range []struct{ Key, Value, what string }{
		{"network_mode", "host", "uses the network of the computer"}, {"privileged", "true", "privileged"}, {"pid", "host", "sees the processes of the computer"},
		{"ipc", "host", "shares memory with the computer"}, {"userns_mode", "host", "its users are the ones of the computer"},
	} {
		if v := e.At(x.Key); v.Value == x.Value {
			add(&c.Powers, x.what, v.Line)
		}
	}
	for _, v := range e.At("cap_add").Inside {
		add(&c.Powers, "extra permission "+v.Value, v.Line)
	}
	for _, v := range e.At("devices").Inside {
		from, _, _ := strings.Cut(cmp.Or(v.At("source").Value, v.Value), ":")
		add(&c.Powers, "uses the device "+from, v.Line)
	}
	for _, v := range e.At("cap_drop").Inside {
		add(&c.Limits, "gives up the permission "+v.Value, v.Line)
	}
	if v := e.At("read_only"); v.Value == "true" {
		add(&c.Limits, "its own disk is read only", v.Line)
	}
	for _, v := range e.At("security_opt").Inside {
		if name, how, _ := strings.Cut(strings.Replace(v.Value, "=", ":", 1), ":"); how == "unconfined" {
			add(&c.Powers, "without "+name, v.Line)
		} else if name == "no-new-privileges" && how != "false" {
			add(&c.Limits, "cannot gain permissions", v.Line)
		}
	}
	if v := e.At("user"); v.Value != "" {
		c.User = plainValue(v.Value)
	}
	for _, kind := range []string{"secrets", "configs"} {
		for _, v := range e.At(kind).Inside {
			add(&c.Keys, strings.TrimSuffix(kind, "s")+" "+cmp.Or(v.At("source").Value, v.Value), v.Line)
		}
	}
	for _, v := range e.At("environment").Inside {
		name, value := v.Key, v.Value
		if name == "" {
			name, value, _ = strings.Cut(v.Value, "=")
		}
		written := isKey.MatchString(name) && !strings.HasSuffix(name, "_FILE") && value != "" && !strings.Contains(value, "$")
		if written || keyInURL.MatchString(value) {
			add(&c.Keys, name+", with its value written in the file", v.Line)
		}
	}
}

func (c *Container) touches() {
	for _, m := range c.Mounts {
		if m.Kind != "folder" {
			continue
		}
		what := map[bool]string{true: "reads ", false: "writes in "}[m.ReadOnly] + m.From + " of the computer"
		if strings.HasSuffix(m.From, socket) {
			what = "can talk to Docker"
		} else if !ofComputer.MatchString(m.From) {
			continue
		}
		c.Powers = append(c.Powers, Note{what, m.Site})
	}
}

func (s *System) meet(a, b Container) bool {
	return slices.ContainsFunc(s.Networks, func(n Network) bool {
		return !n.Closed && slices.Contains(a.Networks, n.Name) && slices.Contains(b.Networks, n.Name)
	})
}

func (s *System) reaches() {
	var wave []int
	for i := range s.Containers {
		c := &s.Containers[i]
		c.Reach = Reach{Containers: []string{}, Unused: []string{}, Internet: s.internet(*c), Path: []string{}}
		for j, o := range s.Containers {
			if i == j || c.Mode != "host" && !s.meet(*c, o) {
				continue
			}
			c.Reach.Containers = append(c.Reach.Containers, o.ID)
			uses := func(a Container, b string) bool {
				return slices.ContainsFunc(a.Links, func(l Link) bool { return l.To == b && !l.Waits })
			}
			if !uses(*c, o.ID) && !uses(o, c.ID) {
				c.Reach.Unused = append(c.Reach.Unused, o.ID)
			}
		}
		if slices.ContainsFunc(c.Ports, func(p Port) bool { return p.Outside != "" && !p.Computer }) {
			c.Reach.Path = []string{c.ID}
			wave = append(wave, i)
		}
	}
	for len(wave) > 0 {
		from := s.Containers[wave[0]]
		wave = wave[1:]
		for j := range s.Containers {
			if to := &s.Containers[j]; len(to.Reach.Path) == 0 && slices.Contains(from.Reach.Containers, to.ID) {
				to.Reach.Path = append(slices.Clone(from.Reach.Path), to.ID)
				wave = append(wave, j)
			}
		}
	}
}

func (s *System) internet(c Container) string {
	if c.Mode == "host" {
		return "yes"
	}
	r := "no"
	for _, n := range s.Networks {
		if slices.Contains(c.Networks, n.Name) && !n.Internal {
			if !n.External {
				return "yes"
			}
			r = "not known"
		}
	}
	return r
}

func (s *System) Overlap() (pairs [][2]string) {
	for i, a := range s.Networks {
		for _, b := range s.Networks[i+1:] {
			if slices.ContainsFunc(a.Ranges, func(x string) bool {
				return slices.ContainsFunc(b.Ranges, func(y string) bool {
					p, err1 := netip.ParsePrefix(x)
					q, err2 := netip.ParsePrefix(y)
					return err1 == nil && err2 == nil && p.Overlaps(q)
				})
			}) {
				pairs = append(pairs, [2]string{a.Name, b.Name})
			}
		}
	}
	return pairs
}
