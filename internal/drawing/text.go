package drawing

import (
	"fmt"
	"strings"

	"hierax/internal/code"
	"hierax/internal/network"
)

func (h *Facts) AsText(d *Drawing) string {
	var b strings.Builder
	how := "read from the code without running it"
	if len(h.seen) > 0 {
		how = "seen from outside, without its code and without an account"
	}
	fmt.Fprintf(&b, "MAP OF %s, %s\n", d.Title, how)
	d.piecesText(&b)
	d.connectionsText(&b)
	for _, r := range d.Journeys {
		fmt.Fprintf(&b, "\nACTION: %s\n%s", r.Name, r.AsText(d))
	}
	for _, s := range h.network {
		networkText(&b, s)
	}
	if _, areas := h.Overview(); len(areas) > 0 && !h.HasAPI() {
		b.WriteString("\nAREAS, seen from above\n")
		for _, a := range areas[:min(areasTold, len(areas))] {
			fmt.Fprintf(&b, "- %s: %d classes\n", a.Name, len(a.Classes))
		}
	}
	if e := h.endpoints(); len(e) > 0 {
		fmt.Fprintf(&b, "\nENDPOINTS (%d)\n- %s\n", len(e), strings.Join(e[:min(endpointsTold, len(e))], "\n- "))
	}
	fmt.Fprintf(&b, "\nThe map shows %d of the %d parts found in the code.\n", d.Total-len(d.Missing), d.Total)
	return b.String()
}

const (
	areasTold     = 30
	endpointsTold = 80
)

func at(site string) string {
	if site == "" {
		return ""
	}
	return " (" + site + ")"
}

func (d *Drawing) piecesText(b *strings.Builder) {
	b.WriteString("\nPIECES\n")
	for _, n := range d.Nodes {
		site := ""
		if len(n.Evidence) > 0 {
			site = n.Evidence[0].Site
		}
		fmt.Fprintf(b, "- %s%s\n", n.Name, at(site))
	}
}

func (d *Drawing) connectionsText(b *strings.Builder) {
	name := d.names()
	b.WriteString("\nCONNECTIONS (who calls → who does the work)\n")
	for _, f := range d.Flows {
		if f.Skips {
			continue
		}
		fmt.Fprintf(b, "- %s → %s: %s", name[f.From], name[f.To], f.Carries)
		if len(f.Sites) > 0 {
			fmt.Fprintf(b, " (%s)", f.Sites[0])
		}
		if f.Shared {
			b.WriteString(" [queue: one leaves it and the other picks it up]")
		}
		if f.Both {
			b.WriteString(" [both ways]")
		}
		if !f.Seen {
			b.WriteString(" [inferred]")
		}
		b.WriteString("\n")
	}
}

func networkText(b *strings.Builder, s network.Server) {
	fmt.Fprintf(b, "\nNETWORK: %s opens %s\n", s.File, s.Template)
	for _, p := range s.Requests {
		fmt.Fprintf(b, "- %s %s (%s)\n", p.Method, p.Path, p.Site)
	}
	for _, t := range s.Traits {
		fmt.Fprintf(b, "- %s: %s%s\n", t.Topic, t.Says, at(t.Site))
	}
	fmt.Fprintf(b, "- Someone watching the network sees: %s\n", strings.Join(s.Visible, ". "))
	if len(s.Concealed) > 0 {
		fmt.Fprintf(b, "- Someone watching the network does not see: %s\n", strings.Join(s.Concealed, ". "))
	}
}

func (h *Facts) endpoints() (r []string) {
	for _, id := range h.order {
		if id[:1] == "R" && len(h.seen) == 0 {
			r = append(r, h.list[id].Text+" ("+h.list[id].Site+")")
		}
	}
	for _, q := range h.seen {
		r = append(r, q.Text+": "+q.Says)
	}
	if !h.followed {
		return r
	}
	for _, x := range h.routes {
		does := ""
		if x.Action != "" {
			does = " → " + x.Action
		}
		for _, t := range x.Tables {
			does += map[bool]string{true: ", writes ", false: ", reads "}[t.Writes] + t.Table
		}
		r = append(r, fmt.Sprintf("%s %s%s [%s] (%s)", x.Method, x.Path, does, accessOf(x), x.Site))
	}
	return r
}

func accessOf(x code.Route) string {
	switch opened := x.Opened(); {
	case len(x.Access) > 0:
		return strings.Join(texts(x.Access), ", ")
	case opened != "":
		return "open on purpose: " + opened
	case x.Page:
		return "it only shows a page"
	}
	return "no access control found"
}

func (r *Journey) AsText(d *Drawing) string {
	var b strings.Builder
	name := d.names()
	for i, p := range r.Steps {
		what := p.Function
		if what == "" || !strings.HasSuffix(what, "()") && p.Site == "" {
			what = strings.TrimSpace(name[p.Node] + " " + p.Function)
		}
		fmt.Fprintf(&b, "%d. %s", i+1, what)
		if p.Site != "" {
			fmt.Fprintf(&b, " (%s)", p.Site)
		}
		if p.Table != "" {
			fmt.Fprintf(&b, " [%s the table %s]", map[bool]string{true: "writes", false: "reads"}[p.Writes], p.Table)
		}
		if p.Back {
			b.WriteString(" [what it returns]")
		}
		if p.Sometimes {
			b.WriteString(" [only on a condition]")
		}
		if p.Queue != "" {
			fmt.Fprintf(&b, " [through the queue %s, not a call]", p.Queue)
		} else if p.Spawns {
			b.WriteString(" [without waiting]")
		}
		if p.Unsure {
			b.WriteString(" [uncertain]")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (d *Drawing) names() map[string]string {
	r := map[string]string{}
	for _, n := range d.Nodes {
		r[n.ID] = n.Name
	}
	return r
}
