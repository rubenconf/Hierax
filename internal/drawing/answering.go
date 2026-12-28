package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/hosting"
)

type looks struct{ kind, shape string }

var (
	aWeb     = looks{"screen", ""}
	aBase    = looks{"data", ""}
	aMachine = looks{"backend", "machine"}
	aQueue   = looks{"background", ""}
	another  = looks{"external", ""}
	looksOf  = map[string]looks{
		"HTTP": aWeb, "HTTPS": aWeb,
		"SSH": aMachine, "Telnet": aMachine, "VNC": aMachine, "Remote Desktop": aMachine, "Docker": aMachine,
		"MySQL": aBase, "MariaDB": aBase, "PostgreSQL": aBase, "SQL Server": aBase, "Oracle": aBase, "MongoDB": aBase, "Redis": aBase, "CouchDB": aBase, "Elasticsearch": aBase, "Memcached": aBase,
		"RabbitMQ": aQueue,
	}
	mails   = []string{"SMTP", "POP3", "IMAP"}
	inOrder = []looks{aWeb, aMachine, aBase, aQueue, another}
)

const (
	servicesOfOne = 28
	besides       = 4
)

func (b *system) server(s hosting.Scan, at Place) int {
	n := Node{ID: "server-" + s.Server, Kind: "backend", Shape: "machine", Name: limit(s.Server, 30), Role: PortsSaid(s), Host: s.Server, Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1, Place: &at}
	b.Nodes = append(b.Nodes, n)
	b.join("outside", n.ID, plural(len(s.Open), "open port"), true, "")
	b.Flows[len(b.Flows)-1].Kind = "side"
	if len(s.Open) == 0 {
		return 1
	}
	ground, row := Zone{Name: limit(s.Server, 30), Nodes: []string{n.ID}}, 0
	pieces := servicesOf(s)
	for _, kind := range inOrder {
		same := slices.DeleteFunc(slices.Clone(pieces), func(n Node) bool { return looks{n.Kind, n.Shape} != kind })
		for i, x := range same {
			x.Place = &Place{at.Column + 1 + i%besides, at.Row + float64(row+i/besides)*rowGap}
			b.Nodes = append(b.Nodes, x)
			ground.Nodes = append(ground.Nodes, x.ID)
			if i%besides > 0 {
				continue
			}
			b.join(n.ID, x.ID, x.Role, !strings.HasSuffix(x.Name, "?"), "")
			b.Flows[len(b.Flows)-1].Kind = map[looks]string{aBase: "data", aWeb: "request"}[kind]
		}
		row += (len(same) + besides - 1) / besides
	}
	b.Zones = append(b.Zones, ground)
	return row
}

func servicesOf(s hosting.Scan) (r []Node) {
	found := slices.Clone(s.Open)
	slices.SortFunc(found, func(x, y hosting.Open) int {
		return cmp.Or(btoi(x.Usual == "")-btoi(y.Usual == ""), x.Port-y.Port)
	})
	make := func(key any, name string, is looks, role string, parts ...string) *Node {
		r = append(r, Node{ID: fmt.Sprintf("port-%s-%v", s.Server, key), Kind: is.kind, Shape: is.shape, Name: name, Role: role, Host: s.Server, Parts: append([]string{}, parts...), Refs: []string{}, Evidence: []Fact{}, Weight: 1})
		return &r[len(r)-1]
	}
	groups := map[string]*[]string{"Mail": {}, "Not known": {}, "More": {}}
	for _, o := range found {
		name, guess := o.Service()
		group := ""
		switch {
		case name == "":
			group = "Not known"
		case slices.Contains(mails, name):
			group = "Mail"
		case len(r) >= servicesOfOne:
			group = "More"
		}
		if group != "" {
			*groups[group] = append(*groups[group], strings.TrimSpace(fmt.Sprint(o.Port, " ", name)))
			continue
		}
		is, known := looksOf[name]
		if !known {
			is = another
		}
		if guess {
			name += "?"
		}
		says := []string{}
		if o.Version != "" {
			says = append(says, limit(o.Version, 20))
		}
		if o.NoPassword {
			says = append(says, "without a password")
		}
		make(o.Port, name, is, fmt.Sprint("port ", o.Port), says...)
	}
	for _, name := range []string{"Mail", "Not known", "More"} {
		if ports := *groups[name]; len(ports) > 0 {
			is := map[string]looks{"Mail": aQueue}[name]
			make(strings.ReplaceAll(strings.ToLower(name), " ", "-"), name, cmp.Or(is, another), plural(len(ports), "port"), ports...)
		}
	}
	return r
}
