package drawing

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/docs"
	"hierax/internal/network"
)

const (
	endpointsDrawn = 12
	restTold       = 60
)

var aVersion = regexp.MustCompile(`^v\d+\w*$`)

func (d *Drawing) Unfold(all []Connection) {
	for _, c := range all {
		i := slices.IndexFunc(d.Nodes, func(n Node) bool { return n.ID == c.ID })
		if i < 0 || c.Docs == nil || c.Docs.Error != "" {
			continue
		}
		used, rest := c.used(), c.Docs.Rest()
		var tiles []Node
		for _, e := range used {
			tiles = append(tiles, endpointTile(e, "backend", "used"))
		}
		tiles = append(tiles, restTiles(rest)...)
		if more := len(tiles) - endpointsDrawn; more > 0 {
			tiles = append(tiles[:endpointsDrawn-1], groupTile(fmt.Sprintf("and %d more", more+1), "only in the list"))
		}
		d.Nodes[i].Inside, d.Nodes[i].Role = tiles, fmt.Sprintf("%d of %d used", len(used), len(used)+len(rest))
	}
}

func (c Connection) used() (r []docs.Endpoint) {
	for i := range c.Docs.Endpoints {
		if slices.Contains(c.Docs.Used, i) {
			r = append(r, c.Docs.Endpoints[i])
		}
	}
	return r
}

func restTiles(rest []docs.Endpoint) (tiles []Node) {
	groups, names := map[string][]docs.Endpoint{}, []string{}
	for _, e := range rest {
		name := resourceOf(e.Path)
		if groups[name] == nil {
			names = append(names, name)
		}
		groups[name] = append(groups[name], e)
	}
	slices.SortStableFunc(names, func(a, b string) int { return len(groups[b]) - len(groups[a]) })
	for _, name := range names {
		if all := groups[name]; len(all) == 1 {
			tiles = append(tiles, endpointTile(all[0], "external", "not used"))
		} else {
			tiles = append(tiles, groupTile(name, fmt.Sprintf("%d not used", len(all))))
		}
	}
	return tiles
}

func resourceOf(path string) string {
	if !strings.HasPrefix(path, "/") {
		return path
	}
	parts := strings.Split(path[1:], "/")
	if len(parts) > 1 && aVersion.MatchString(parts[0]) {
		parts = parts[1:]
	}
	return "/" + parts[0]
}

func groupTile(name, says string) Node {
	return Node{Kind: "external", Name: name, Parts: []string{says}, Weight: 1, Refs: []string{}, Evidence: []Fact{}}
}

func endpointTile(e docs.Endpoint, kind, state string) Node {
	if e.Old {
		state += ", deprecated"
	}
	return Node{Kind: kind, Shape: "address", Name: e.Path, Parts: []string{e.Method, "- " + state}, Weight: 1, Refs: []string{}, Evidence: []Fact{}}
}

func DocsText(c Connection) string {
	u := c.Docs
	used, rest := c.used(), u.Rest()
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d of %d used. From %s", c.Name, len(used), len(used)+len(rest), u.From)
	if u.Version != "" {
		fmt.Fprintf(&b, ", version %s", u.Version)
	}
	if u.Copied != "" {
		fmt.Fprintf(&b, ". It is a copy of %s and may be out of date", u.Copied)
	}
	b.WriteString("\nWhat the project asks for:\n")
	for i, a := range c.Asks {
		fmt.Fprintf(&b, "- %s (%s): %s\n", askText(a), a.Site, stateOf(c, i, a))
	}
	b.WriteString("Not used:\n")
	for i, e := range rest {
		if i == restTold {
			fmt.Fprintf(&b, "- and %d more, on the page\n", len(rest)-restTold)
			break
		}
		fmt.Fprintf(&b, "- %s %s%s\n", e.Method, e.Path, map[bool]string{true: ", deprecated"}[e.Old])
	}
	return b.String()
}

func stateOf(c Connection, i int, a network.Ask) string {
	e := c.Docs.How(i)
	switch {
	case c.Docs.Used[i] == docs.NotIn:
		return "NOT IN ITS DOCUMENTATION"
	case e == nil:
		return "it is not clear which endpoint it is"
	}
	said := []string{}
	if e.Old {
		said = append(said, "DEPRECATED")
	}
	if !strings.HasPrefix(a.Path, "/") && a.Method != e.Method {
		said = append(said, "it is "+e.Method+" "+e.Path+", inferred")
	}
	if len(e.Takes) > 0 {
		said = append(said, "takes "+strings.Join(e.Takes, ", "))
	}
	if len(e.Gives) > 0 {
		said = append(said, "gives "+strings.Join(e.Gives, ", "))
	}
	return cmp.Or(strings.Join(said, "; "), "documented")
}
