package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/network"
)

type Zone struct {
	ID     string   `json:"id,omitempty"`
	Place  *Place   `json:"place,omitempty"`
	Role   string   `json:"role,omitempty"`
	Name   string   `json:"name"`
	IP     string   `json:"ip,omitempty"`
	Nodes  []string `json:"nodes"`
	Kind   string   `json:"kind,omitempty"`
	Nets   []int    `json:"nets,omitempty"`
	Says   []string `json:"says,omitempty"`
	Ranges []string `json:"ranges,omitempty"`

	Grounds []Zone `json:"grounds,omitempty"`
}

const rowGap = 2.6

func hosts(exits []network.Exit) (r []network.Exit) {
	for _, e := range exits {
		i := slices.IndexFunc(r, func(x network.Exit) bool { return x.Name == e.Name && x.Zone == e.Zone })
		switch {
		case e.Quiet():
		case i >= 0:
			r[i].Sites = append(slices.Clone(r[i].Sites), e.Sites...)
			r[i].URLs = append(slices.Clone(r[i].URLs), e.URLs...)
		default:
			r = append(r, e)
		}
	}
	return r
}

func ReachText(r *network.Reach) string {
	var b strings.Builder
	b.WriteString("WHO CAN REACH IT, according to the code\n")
	if len(r.Doors) == 0 {
		b.WriteString("- No port was found. In a web, the server that publishes it opens one, and it is not in the code.\n")
	}
	for _, d := range r.Doors {
		fmt.Fprintf(&b, "- %s, port %s\n", d.File, cmp.Or(d.Port, "not known"))
		for _, x := range []struct {
			who string
			a   network.Answer
		}{{"this computer", d.Computer}, {"other devices on the same network", d.Network}, {"the internet, through the router", d.Internet}} {
			fmt.Fprintf(&b, "  - from %s: %s. %s (%s)\n", x.who, x.a.Can, x.a.Reason, x.a.Site)
		}
	}
	b.WriteString("\nWHO IT TALKS TO, according to the code\n")
	if len(r.Exits) == 0 {
		b.WriteString("- No call to anyone was found. That does not mean that there is none: the ways of calling that Hierax does not know do not appear.\n")
	}
	for _, e := range r.Exits {
		name := e.Name
		if e.Quiet() {
			name = map[string]string{"own": "whoever served the page", "nobody": "nobody"}[e.Zone]
		}
		if e.Variable != "" {
			name += ", unless " + e.Variable + " says another"
		}
		if e.From != "" {
			name += " (it is in " + e.From + ")"
		}
		fmt.Fprintf(&b, "- %s [%s]: %s (%s)\n", name, e.Zone, e.How, firstOf(e.Sites, 4))
		b.WriteString(asksText(e))
	}
	if len(r.Loose) > 0 {
		b.WriteString("\nOTHER ADDRESSES IN THE CODE: no call to them was found. They may be links, or calls that could not be followed\n")
		for _, u := range r.Loose {
			fmt.Fprintf(&b, "- %s (%s)\n", u.URL, u.Site)
		}
	}
	b.WriteString("\nTO LOOK AT in its connections. That something does not appear does not prove that it is fine\n")
	if len(r.Issues) == 0 {
		b.WriteString("- Nothing of what is looked for was found: no encryption, certificates not checked, addresses chosen by whoever calls, keys in the address and code from other sites.\n")
	}
	for _, x := range r.Issues {
		fmt.Fprintf(&b, "- [%s] %s: %s. %s Fix: %s (%s)\n", x.Severity, x.Title, cmp.Or(x.About, "address not known"), x.Reason, x.Fix, x.Site)
	}
	b.WriteString("Not checked: the firewall, the rules of the router, and what libraries, plugins and other programs do on their own.\n")
	return b.String()
}
