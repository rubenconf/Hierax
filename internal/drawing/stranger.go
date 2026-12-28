package drawing

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/containers"
	"hierax/internal/schema"
)

type Reached struct {
	Nodes []string `json:"nodes"`
	Lines []int    `json:"lines"`
	Can   []Can    `json:"can"`
	Draw  *Drawing `json:"drawing"`
}

type Can struct {
	Text     string   `json:"text"`
	Kind     string   `json:"kind"`
	Requests []string `json:"requests"`
	Nodes    []string `json:"nodes"`
	Ask      string   `json:"ask"`
	Gives    []string `json:"gives"`

	sites []string
	fix   string
	rank  int
}

type Strangers struct {
	Anyone  Reached `json:"anyone"`
	Account Reached `json:"account"`
	Note    string  `json:"note"`
}

var moreThanAccount = regexp.MustCompile(`(?i)admin|signature|hash_equals|webhook|constructEvent|timingSafe|compare_digest|role|permission|authority|authorities|staff|super|owner|scope|policy|polic|ability|can:|manage|stdio|\b(403)\b|closed by`)

var anyAccount = regexp.MustCompile(`\bROLE_USER\b`)

func (h *Facts) Strangers(d *Drawing, in *containers.System, tables []schema.Table, o Hosting) Strangers {
	r := Strangers{}
	var open, account []Request
	more := 0
	if h.followed || len(h.seen) > 0 {
		for _, q := range h.requests() {
			switch {
			case q.Untried:
			case len(q.Access) == 0:
				open = append(open, q)
			case !moreThanAccount.MatchString(anyAccount.ReplaceAllString(strings.Join(q.Access, " "), "")):
				account = append(account, q)
			default:
				more++
			}
		}
		if more > 0 {
			r.Note = "Not listed here: " + plural(more, "request") + " asking for more than an account, such as a role, a permission or a signature."
		}
	} else if len(h.routes) > 0 {
		r.Note = "Its checks could not be read: what each one reaches of its API is not known."
	}
	anyone := func(t *schema.Table) []string { return t.Rules.Anyone }
	signedIn := func(t *schema.Table) []string { return slices.Concat(t.Rules.Anyone, t.Rules.SignedIn) }
	can := slices.Concat(h.given, h.canAsk(open, false), canTables("sure", tables, anyone), canConnect(in, o))
	r.Anyone = d.reached(open, tables, anyone, in)
	r.Anyone.Can = d.finish(can, h.name)
	r.Account = d.reached(slices.Concat(open, account), tables, signedIn, in)
	r.Account.Can = d.finish(slices.Concat(h.canAsk(account, true), canTables("account", tables, func(t *schema.Table) []string { return t.Rules.SignedIn })), h.name)
	for _, x := range []*Reached{&r.Anyone, &r.Account} {
		x.Draw = h.drawReach(x.Can, h.requests(), d, x == &r.Account)
		for i := range x.Can {
			x.Can[i].Gives = gives(x.Can[i], h.requests())
		}
	}
	return r
}

func gives(c Can, rs []Request) []string {
	r := []string{}
	for _, q := range rs {
		if !slices.Contains(c.Requests, q.Text) {
			continue
		}
		for _, t := range q.Reads {
			said := t
			if columns := q.Columns[t]; len(columns) > 0 {
				said += ": " + strings.Join(columns, ", ")
			}
			if !slices.Contains(r, said) {
				r = append(r, said)
			}
		}
	}
	return r
}

func (h *Facts) canAsk(rs []Request, account bool) (r []Can) {
	pages := Can{Kind: "usual", rank: 9}
	for _, q := range rs {
		if !byName(q.Method) && !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "ANY"}, q.Method) {
			continue
		}
		if (q.Page || q.screen) && q.Method == "GET" {
			pages.Requests, pages.sites = append(pages.Requests, q.Text), append(pages.sites, q.Site)
			continue
		}
		c := Can{Text: inPlain(q) + withServers(q), Kind: "unchecked", rank: slices.Index([]string{"DELETE", "PUT", "PATCH", "POST", "ANY", "GET"}, methodOf(q))}
		switch {
		case account:
			c.Kind = "account"
		case isUsual(q):
			c.Kind = "usual"
		case q.Open != "" || len(h.seen) > 0:
			c.Kind = "sure"
		}
		i := slices.IndexFunc(r, func(x Can) bool { return x.Text == c.Text && x.Kind == c.Kind })
		if i < 0 {
			i, r = len(r), append(r, c)
		}
		if !slices.Contains(r[i].Requests, q.Text) {
			r[i].Requests, r[i].sites = append(r[i].Requests, q.Text), append(r[i].sites, q.Site)
		}
	}
	if n := len(pages.Requests); n > 0 {
		pages.Text = "See " + plural(n, "page")
		if account {
			pages.Kind = "account"
		}
		r = append(r, pages)
	}
	return r
}

func canTables(kind string, tables []schema.Table, who func(*schema.Table) []string) (r []Can) {
	for _, t := range tables {
		if t.Rules == nil || len(who(&t)) == 0 {
			continue
		}
		verbs := strings.Join(who(&t), ", ")
		rank := 2
		if verbs == "read" {
			rank = 3
		} else if strings.Contains(verbs, "delete") {
			rank = 0
		}
		r = append(r, Can{Text: strings.ToUpper(verbs[:1]) + t.Rules.Say(who(&t))[1:], Kind: kind, Nodes: []string{"table-" + t.Name}, sites: []string{t.Rules.Site}, rank: rank})
	}
	return r
}

func canTake(of, site string) Can {
	return Can{Text: "Take a secret key: " + of, Kind: "sure", sites: []string{site}, rank: -1,
		fix: "It has already been given, so it has to be changed: remind me of that. Take it out of what the browser receives, and leave its use in the backend, read from an environment variable. Never write the value of a key in your answer.\n"}
}

func canConnect(in *containers.System, o Hosting) (r []Can) {
	if in != nil {
		for _, c := range in.Containers {
			for _, p := range c.Ports {
				if c.Data && p.Outside != "" && !p.Computer {
					r = append(r, Can{Text: "Connect to " + cmp.Or(c.Name, c.ID) + ", port " + strings.Trim(p.Outside, "?"), Kind: "sure", Nodes: []string{containerID(c.ID)}, sites: []string{p.Site}})
				}
			}
		}
	}
	for _, s := range o.Scans {
		from := map[bool]string{true: ", from your network"}[s.Private]
		for _, p := range s.Open {
			name, _ := p.Service()
			c := Can{Text: fmt.Sprintf("Connect to %s, port %d%s", name, p.Port, from), Kind: "sure", Nodes: []string{fmt.Sprintf("port-%s-%d", s.Server, p.Port)}, rank: 1}
			if p.NoPassword {
				c.Text, c.rank = fmt.Sprintf("Use %s without a password, port %d%s", name, p.Port, from), 0
			}
			if looksOf[name] == aBase {
				r = append(r, c)
			}
		}
	}
	return r
}

func (d *Drawing) finish(can []Can, project string) []Can {
	for i := range can {
		c := &can[i]
		for _, n := range d.Nodes {
			if slices.ContainsFunc(n.Evidence, func(e Fact) bool { return slices.Contains(c.Requests, e.Text) }) {
				c.Nodes = append(c.Nodes, n.ID)
			}
		}
		c.Nodes = slices.DeleteFunc(c.Nodes, func(id string) bool { return !slices.ContainsFunc(d.Nodes, func(n Node) bool { return n.ID == id }) })
		c.Ask = c.ask(project)
		c.Requests, c.Nodes = append([]string{}, c.Requests...), append([]string{}, c.Nodes...)
	}
	slices.SortStableFunc(can, func(x, y Can) int {
		kinds := []string{"sure", "unchecked", "account", "usual"}
		return cmp.Or(slices.Index(kinds, x.Kind)-slices.Index(kinds, y.Kind), x.rank-y.rank)
	})
	return append([]Can{}, can...)
}

func (c Can) ask(project string) string {
	who := map[bool]string{true: "someone with any account", false: "someone without an account"}[c.Kind == "account"]
	b := strings.Builder{}
	fmt.Fprintf(&b, "In the project %s, Hierax says that %s can: %s.\n", project, who, strings.ToLower(c.Text[:1])+c.Text[1:])
	for i, s := range c.sites {
		if i < len(c.Requests) {
			fmt.Fprintf(&b, "- %s", c.Requests[i])
		} else {
			b.WriteString("- It is written")
		}
		if s != "" {
			fmt.Fprintf(&b, " at %s", s)
		}
		b.WriteString("\n")
	}
	if c.fix != "" {
		return b.String() + c.fix
	}
	if c.Kind == "unchecked" {
		b.WriteString("It found no check before it answers, but there can be one that it does not see.\n")
	}
	b.WriteString("First read that code and tell me whether it is true and whether it looks on purpose. If it has to be closed, use the same check that the rest of the project already uses, ")
	b.WriteString("make sure that each person only reaches what is theirs, add a test that shows that it is refused, and change nothing else.\n")
	return b.String()
}

func (d *Drawing) reached(rs []Request, tables []schema.Table, who func(*schema.Table) []string, in *containers.System) Reached {
	asked, lit, lines := map[string]bool{}, map[string]bool{"outside": true}, map[int]bool{}
	for _, q := range rs {
		asked[q.Text] = true
	}
	light := func(i int) { lit[d.Flows[i].From], lit[d.Flows[i].To], lines[i] = true, true, true }
	for _, n := range d.Nodes {
		if slices.ContainsFunc(n.Evidence, func(e Fact) bool { return asked[e.Text] }) {
			lit[n.ID] = true
		}
	}
	for i, f := range d.Flows {
		if slices.ContainsFunc(f.Evidence, func(e string) bool { return asked[e] }) {
			light(i)
		}
	}
	for _, t := range tables {
		if t.Rules != nil && len(who(&t)) > 0 {
			for i, f := range d.Flows {
				if f.From == "outside" && f.To == "table-"+t.Name {
					light(i)
				}
			}
		}
	}
	for _, z := range d.Zones {
		if z.Place != nil && slices.ContainsFunc(z.Nodes, func(id string) bool { return lit[id] }) {
			for _, n := range d.Nodes {
				if n.Shape == "door" && slices.Contains(z.Nodes, n.ID) {
					lit[n.ID] = true
				}
			}
		}
	}
	own := onlyHere(in)
	for more := true; more; {
		more = false
		for i, f := range d.Flows {
			if lines[i] || !lit[f.From] {
				continue
			}
			comesIn := f.From == "outside" && f.Kind != kindOpen && !own[f.To] || strings.HasPrefix(f.From, "front-") || strings.HasPrefix(f.From, "server-")
			if comesIn && f.Carries != "requests" || lit[f.To] && f.Kind != kindOpen && (f.Carries == "requests" || isDoor(f.From) && isDoor(f.To)) {
				light(i)
				more = true
			}
		}
	}
	r := Reached{Nodes: []string{}, Lines: []int{}}
	for _, n := range d.Nodes {
		if lit[n.ID] || strings.HasPrefix(n.ID, "port-") {
			r.Nodes = append(r.Nodes, n.ID)
		}
	}
	for i := range d.Flows {
		if lines[i] {
			r.Lines = append(r.Lines, i)
		}
	}
	return r
}

func isDoor(id string) bool { return strings.HasPrefix(id, containerID("")) }

func onlyHere(in *containers.System) map[string]bool {
	r := map[string]bool{}
	if in == nil {
		return r
	}
	for _, c := range in.Containers {
		open := slices.DeleteFunc(slices.Clone(c.Ports), func(p containers.Port) bool { return p.Outside == "" })
		r[containerID(c.ID)] = len(open) > 0 && !slices.ContainsFunc(open, func(p containers.Port) bool { return !p.Computer })
	}
	return r
}

func (s Strangers) Text() string {
	b := strings.Builder{}
	b.WriteString("WHAT A STRANGER CAN DO, according to the code and to what was looked at. What is not here is not closed: it is that it was not found\n")
	titles := map[string]string{"sure": "Anyone, without an account, can", "unchecked": "No check was found: perhaps anyone can. Read the code before saying it", "usual": "Open too, and it is usual", "account": "With any account, besides. Whether each one only reaches what is theirs is not known"}
	last := ""
	for _, c := range slices.Concat(s.Anyone.Can, s.Account.Can) {
		if c.Kind != last {
			fmt.Fprintf(&b, "%s:\n", titles[c.Kind])
			last = c.Kind
		}
		fmt.Fprintf(&b, "- %s", c.Text)
		var where []string
		for i, site := range c.sites {
			said := ""
			if i < len(c.Requests) {
				said = c.Requests[i]
			}
			if site != "" {
				said = strings.TrimSpace(said + " " + site)
			}
			if said != "" {
				where = append(where, said)
			}
		}
		if where != nil {
			fmt.Fprintf(&b, " (%s)", firstOf(where, 4))
		}
		b.WriteString("\n")
		if len(c.Gives) > 0 && (c.Kind == "sure" || c.Kind == "unchecked") {
			fmt.Fprintf(&b, "  the code behind it reads %s\n", firstOf(c.Gives, 8))
		}
	}
	if last == "" {
		b.WriteString("No request, rule or port was recognized. It says nothing in favor of the application: perhaps it is made with something that Hierax does not read. Read the code.\n")
	}
	if s.Note != "" {
		b.WriteString(s.Note + "\n")
	}
	return b.String()
}
