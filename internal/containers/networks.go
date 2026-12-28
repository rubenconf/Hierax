package containers

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"hierax/internal/yaml"
)

type Network struct {
	Name     string   `json:"name"`
	External bool     `json:"external"`
	Internal bool     `json:"internal"`
	Implicit bool     `json:"implicit"`
	Cluster  bool     `json:"cluster,omitempty"`
	Physical bool     `json:"physical"`
	Closed   bool     `json:"closed"`
	Ranges   []string `json:"ranges"`
	Gateway  string   `json:"gateway"`
	Mask     string   `json:"mask"`
	Room     int      `json:"room"`
	Guess    bool     `json:"guess"`
	Site     string   `json:"site"`
	from     string
}

const socket = "/docker.sock"

func (s *System) connect() {
	real := map[[2]string]string{}
	prefix := map[string]string{}
	for _, f := range s.files {
		if n := plainValue(f.doc.At("name").Value); n != "" {
			prefix[f.app] = n + "_"
		} else if prefix[f.app] == "" && f.app != "" {
			prefix[f.app] = path.Base(f.app) + "_"
		}
	}
	for _, f := range s.files {
		for _, e := range f.doc.At("networks").Inside {
			name, outside := realName(e, prefix[f.app])
			real[[2]string{f.app, e.Key}] = name
			n := Network{Name: name, External: outside, Internal: e.At("internal").Value == "true", Ranges: []string{}, Site: site(f.path, e.Line)}
			n.Physical = strings.HasSuffix(e.At("driver").Value, "vlan")
			n.Closed = e.At("driver_opts").At("com.docker.network.bridge.enable_icc").Value == "false"
			for _, x := range e.At("ipam").At("config").Inside {
				if r := plainValue(x.At("subnet").Value); r != "" {
					n.Ranges = append(n.Ranges, r)
				}
				n.Gateway = cmp.Or(n.Gateway, plainValue(x.At("gateway").Value))
				n.from = cmp.Or(n.from, plainValue(x.At("ip_range").Value))
			}
			s.network(n)
		}
	}
	volumes, created, external := map[[2]string]string{}, map[string]bool{}, map[string]bool{}
	for _, f := range s.files {
		for _, e := range f.doc.At("volumes").Inside {
			name, outside := realName(e, prefix[f.app])
			volumes[[2]string{f.app, e.Key}] = name
			created[name] = created[name] || !outside
			external[name] = !created[name]
		}
	}
	for _, f := range s.files {
		for _, e := range f.doc.At("services").Inside {
			c := s.find(f.app, e.Key)
			c.Mode = cmp.Or(plainValue(e.At("network_mode").Value), c.Mode)
			for _, n := range e.At("networks").Inside {
				key := cmp.Or(n.Key, n.Value)
				name := cmp.Or(real[[2]string{f.app, key}], prefix[f.app]+key)
				if key == "default" {
					s.network(Network{Name: name, Implicit: true, Ranges: []string{}, Site: c.Site})
				}
				c.on(name)
				for _, k := range []string{"ipv4_address", "ipv6_address"} {
					if a := plainValue(n.At(k).Value); a != "" {
						c.Fixed = append(c.Fixed, Fixed{Network: name, Address: a})
					}
				}
				for _, a := range n.At("aliases").Inside {
					c.names = append(c.names, a.Value)
				}
			}
			c.box(e, f.path)
			c.mounts(e, f.path, func(key string) string { return cmp.Or(volumes[[2]string{f.app, key}], prefix[f.app]+key) })
		}
	}
	for i := range s.Containers {
		if c := &s.Containers[i]; c.Mode == "" && len(c.Networks) == 0 && c.Name != "" {
			name := cmp.Or(real[[2]string{c.App, "default"}], prefix[c.App]+"default")
			s.network(Network{Name: name, Implicit: true, Ranges: []string{}, Site: c.Site})
			c.on(name)
		}
	}
	for i := range s.Containers {
		c := &s.Containers[i]
		if kind, other, is := strings.Cut(c.Mode, ":"); is && (kind == "service" || kind == "container") {
			for _, o := range s.Containers {
				if o.App == c.App && o.Name == other || kind == "container" && slices.Contains(o.names, other) {
					c.Networks = slices.Clone(o.Networks)
				}
			}
		}
		c.touches()
	}
	s.stores(external)
}

func realName(e *yaml.Entry, prefix string) (name string, outside bool) {
	outside = e.At("external").Value == "true" || len(e.At("external").Inside) > 0
	name = plainValue(cmp.Or(e.At("name").Value, e.At("external").At("name").Value))
	return cmp.Or(name, map[bool]string{true: e.Key, false: prefix + e.Key}[outside]), outside
}

type Fixed struct {
	Network string `json:"network"`
	Address string `json:"address"`
	Now     bool   `json:"now"`
	Guess   bool   `json:"guess"`
}

func (s *System) network(n Network) {
	i := slices.IndexFunc(s.Networks, func(x Network) bool { return x.Name == n.Name })
	switch {
	case i < 0:
		s.Networks = append(s.Networks, n)
	case s.Networks[i].External && !n.External:
		s.Networks[i] = n
	}
}

func (c *Container) on(network string) {
	if !slices.Contains(c.Networks, network) {
		c.Networks = append(c.Networks, network)
	}
}

func (s *System) Repeated(network string) (names []string) {
	seen := map[string]string{}
	for _, c := range s.Containers {
		if slices.Contains(c.Networks, network) && !strings.Contains(c.Mode, ":") {
			if other, is := seen[c.Name]; is && other != c.ID && !slices.Contains(names, c.Name) {
				names = append(names, c.Name)
			}
			seen[c.Name] = c.ID
		}
	}
	return names
}

func plainValue(s string) string { return byDefault.ReplaceAllString(s, "$1") }
