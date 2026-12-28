package drawing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/code"
)

type Effect struct {
	What    string `json:"what"`
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	Site    string `json:"site"`
	Look    bool   `json:"look"`
}

type deed struct {
	subject, text, site string
	kind                string
}

func (d deed) key() string { return d.subject + "\x00" + d.kind + "\x00" + d.text }

func deedsOf(r *code.Result) (list []deed) {
	put := func(subject, kind, text, site string) { list = append(list, deed{subject, text, site, kind}) }
	for _, x := range r.Routes {
		s := x.Method + " " + x.Path
		for _, a := range x.Access {
			put(s, "access", "asks for "+a.Text, a.Site)
		}
		if x.Page && len(x.Access) == 0 {
			put(s, "page", "it only shows a page", x.Site)
		}
		if r.Program == nil {
			put(s, "starts", "", x.Site)
		}
	}
	if r.Program != nil {
		for _, t := range r.Program.Triggers {
			if t.Kind == "system" || t.Kind == "thread" || t.Kind == "notice" {
				continue
			}
			s := cmp.Or(t.Text, title(t))
			put(s, "starts", "", t.F.Site)
			for f, v := range follow(t.F) {
				where := cmp.Or(v.via.Site, f.Site)
				switch {
				case f.Table != "" && f.Writes:
					put(s, "writes", "writes the table "+f.Table, where)
				case f.Table != "":
					put(s, "reads", "reads the table "+f.Table, where)
				case f.Kind == "external" && f.Name == "send":
					put(s, "talks", "sends "+f.Owner, where)
				case f.Kind == "external":
					put(s, "talks", "calls "+f.Owner, where)
				case f.Kind == "screen":
					put(s, "shows", "shows "+f.Owner, where)
				}
			}
		}
	}
	if r.Reach != nil {
		for _, e := range r.Reach.Exits {
			if e.Host+e.Variable != "" && !e.Quiet() {
				put("", "talks", "talks to "+e.Name, e.Sites[0])
			}
		}
		for _, x := range r.Reach.Issues {
			put("", "issue", strings.TrimSpace("has something to look at: "+x.Title+" "+x.About), x.Site)
		}
		for _, d := range r.Reach.Doors {
			from := "this computer"
			if d.Network.Can != "no" {
				from = "other devices on the network"
			}
			put("", "door", fmt.Sprintf("opens the port %s of %s, reachable from %s", cmp.Or(d.Port, "?"), d.File, from), d.Site)
		}
	}
	for _, t := range r.Data {
		if t.Rules != nil {
			for _, v := range t.Rules.Anyone {
				put("", "open", "lets anyone without an account "+t.Rules.Say([]string{v}), t.Rules.Site)
			}
			for _, v := range t.Rules.SignedIn {
				put("", "open", "lets any account "+t.Rules.Say([]string{v}), t.Rules.Site)
			}
		}
	}
	for _, c := range canConnect(r.Containers, Hosting{}) {
		put("", "open", "lets anyone "+lower(c.Text), c.sites[0])
	}
	for _, p := range r.Packages {
		if p.Direct {
			put("", "package", "uses "+strings.TrimSpace(p.Name+" "+p.Version), p.Site)
		}
	}
	for _, v := range r.Variables {
		if len(v.WasRead) > 0 {
			put("", "variable", "reads the variable "+v.Name, v.WasRead[0])
		}
	}
	return list
}

func (h *Facts) Effects(before *Facts) []Effect {
	index := func(ds []deed) (all map[string]deed, subjects map[string]bool) {
		all, subjects = map[string]deed{}, map[string]bool{}
		for _, d := range ds {
			if _, already := all[d.key()]; !already {
				all[d.key()] = d
			}
			subjects[d.subject] = subjects[d.subject] || d.kind == "starts" || d.subject == ""
		}
		return all, subjects
	}
	now, exist := index(h.deeds)
	was, existed := index(before.deeds)
	access := func(all map[string]deed, s string) bool {
		for _, d := range all {
			if d.subject == s && d.kind == "access" {
				return true
			}
		}
		return false
	}
	r := []Effect{}
	compare := func(a, b map[string]deed, there map[string]bool, what string) {
		for k, d := range a {
			if _, same := b[k]; same || d.kind != "starts" && !there[d.subject] {
				continue
			}
			e := Effect{What: what, Kind: d.kind, Subject: d.subject, Text: d.text, Site: d.site}
			anyone := deed{d.subject, strings.Replace(d.text, "any account", "anyone without an account", 1), "", "open"}.key()
			switch {
			case d.kind == "page":
				continue
			case d.kind == "open" && what == "removed" && anyone != k && now[anyone].kind != "":
				continue
			case d.kind == "starts" && what == "new":
				e.Text = summary(now, d.subject)
				e.Look = isRequest(d.subject) && !access(now, d.subject) && now[deed{d.subject, "it only shows a page", "", "page"}.key()].kind == ""
			case d.kind == "access":
				e.Look = what == "removed" && !access(now, d.subject)
			case d.kind == "door" || d.kind == "open" || d.kind == "talks" || d.kind == "issue":
				e.Look = what == "new"
			case d.kind == "reads" && was[deed{d.subject, "writes the table " + strings.TrimPrefix(d.text, "reads the table "), "", "writes"}.key()].kind != "":
				continue
			}
			r = append(r, e)
		}
	}
	compare(now, was, existed, "new")
	compare(was, now, exist, "removed")
	r = slices.DeleteFunc(r, func(e Effect) bool { return before.lacks(e.Site) })
	slices.SortFunc(r, func(a, b Effect) int {
		look := map[bool]int{true: 0, false: 1}
		return cmp.Or(look[a.Look]-look[b.Look], cmp.Compare(b.Subject, a.Subject), cmp.Compare(a.What, b.What), cmp.Compare(a.Text, b.Text))
	})
	return r
}

func lower(s string) string { return strings.ToLower(s[:1]) + s[1:] }

func isRequest(s string) bool {
	method, _, _ := strings.Cut(s, " ")
	return strings.Contains(s, " /") || byName(method)
}

func summary(all map[string]deed, subject string) string {
	var protected, does []string
	for _, d := range all {
		if d.subject == subject && (d.kind == "access" || d.kind == "page") {
			protected = append(protected, d.text)
		} else if d.subject == subject && (d.kind == "writes" || d.kind == "talks") {
			does = append(does, d.text)
		}
	}
	slices.Sort(protected)
	slices.Sort(does)
	if len(protected) == 0 && isRequest(subject) {
		protected = []string{"no access control found"}
	}
	return firstOf(append(protected, does...), 6)
}

func (e Effect) String() string {
	verb := map[string]string{"new": "now ", "removed": "no longer "}[e.What]
	s := strings.TrimSpace(cmp.Or(e.Subject, "The application") + " " + verb + e.Text)
	if e.Kind == "starts" {
		s = strings.TrimSuffix(e.Subject+" is "+e.What+": "+e.Text, ": ")
	}
	if e.Look {
		s += " [look at this first]"
	}
	return s + " (" + e.Site + ")"
}

func (h *Facts) usedBy(changes []Change) {
	if h.program == nil {
		return
	}
	at := map[string]int{}
	for i, c := range changes {
		at[c.Name] = i
	}
	for _, id := range h.order {
		t, found := h.program.startups[id]
		if !found {
			continue
		}
		seen := follow(t.F)
		for _, q := range h.program.queues {
			if _, puts := seen[q.From]; puts {
				for f := range follow(q.To) {
					seen[f] = visit{}
				}
			}
		}
		name := cmp.Or(map[string]string{"request": t.Text, "command": t.Text}[t.Kind], title(t))
		done := map[int]bool{}
		for f := range seen {
			if i, changed := at[f.Title()]; changed && !done[i] {
				done[i] = true
				changes[i].UsedBy = append(changes[i].UsedBy, name)
			}
		}
	}
}

func ChangesText(since string, effects []Effect, changes []Change) string {
	var b strings.Builder
	fmt.Fprintf(&b, "WHAT THE APPLICATION DOES DIFFERENTLY since %s\n", since)
	if len(effects) == 0 {
		b.WriteString("- Nothing that shows in requests, access, tables, screens, ports, calls outside, packages or variables.\n")
	}
	for _, e := range effects {
		fmt.Fprintf(&b, "- %s\n", e)
	}
	b.WriteString("\nCODE THAT HAS CHANGED\n")
	if len(changes) == 0 {
		b.WriteString("- None.\n")
	}
	for i, c := range changes {
		if i == 80 {
			fmt.Fprintf(&b, "- and %d more\n", len(changes)-i)
			break
		}
		fmt.Fprintf(&b, "- %s: %s", c.What, c.Name)
		if c.Site != c.Name {
			fmt.Fprintf(&b, " (%s)", c.Site)
		}
		if len(c.UsedBy) > 0 {
			fmt.Fprintf(&b, ". Used by: %s", firstOf(c.UsedBy, 8))
		}
		b.WriteString("\n")
	}
	return b.String()
}
