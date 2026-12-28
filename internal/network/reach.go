package network

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
)

type Reach struct {
	Doors  []Door   `json:"doors"`
	Exits  []Exit   `json:"exits"`
	Loose  []Target `json:"loose"`
	Issues []Issue  `json:"issues"`
}

type Door struct {
	File    string `json:"file"`
	Site    string `json:"site"`
	Port    string `json:"port"`
	Listens string `json:"listens"`
	Guessed bool   `json:"guessed"`

	Computer Answer `json:"computer"`
	Network  Answer `json:"network"`
	Internet Answer `json:"internet"`
}

type Answer struct {
	Can    string `json:"can"`
	Reason string `json:"reason"`
	Site   string `json:"site"`
}

var (
	openToAll  = regexp.MustCompile(`["'](?:https?://)?(0\.0\.0\.0|::|\[::\]|\*|\+)["':]|INADDR_ANY|in6addr_any|(?i:listen)\(\s*(\d+|port|process\.env\.\w+|\w*PORT\w*)\s*[,)]|HTTPServer\(\s*\(\s*["']["']|ListenAndServe(TLS)?\(\s*["']:|net\.Listen\(\s*["']tcp\d?["'],\s*["']:`)
	openHere   = regexp.MustCompile(`["'](127\.0\.0\.1|localhost|::1)(:\d*)?["']|INADDR_LOOPBACK`)
	hereByRule = regexp.MustCompile(`\b(app\.run|uvicorn\.run)\(`)
	startsAt   = regexp.MustCompile(`(?i)\b(bind\w*|listen\w*|ListenAndServe(TLS)?|net\.Listen|HTTPServer|app\.run|uvicorn\.run)\s*\(|\bhost\s*[=:]`)
	asksRouter = regexp.MustCompile(`(?i)\b(upnp\w*|miniupnpc?|AddPortMapping|natpmp\w*|nat-?upnp|IGD_\w+|IUPnPNAT|libpcp|ngrok|cloudflared|localtunnel)\b`)
)

func ReadReach(files []File, servers []Server) *Reach {
	r := talks(files)
	router := ""
	for _, f := range files {
		if router == "" && mentions(f.Text, "upnp portmapping natpmp igd_ libpcp ngrok cloudflared localtunnel") {
			if i := first(lines(f), asksRouter); i > 0 {
				router = site(f, i)
			}
		}
	}
	for _, s := range servers {
		i := slices.IndexFunc(files, func(f File) bool { return f.Path == s.File })
		if i < 0 {
			continue
		}
		d := Door{File: s.File, Port: cmp.Or(s.Port, portIn(files[i]))}
		d.Listens, d.Site = listensOn(files[i])
		d.answer(s, router)
		r.Doors = append(r.Doors, d)
	}
	return r
}

func listensOn(f File) (on, where string) {
	ls := lines(f)
	on, line := "unknown", firstDoor(ls)
	for i, l := range ls {
		if !startsAt.MatchString(l) {
			continue
		}
		switch {
		case openToAll.MatchString(l):
			return "all", site(f, i+1)
		case openHere.MatchString(l):
			on, line = "computer", i+1
		case on == "unknown" && hereByRule.MatchString(l):
			on, line = "computer", i+1
		}
	}
	if on == "unknown" && line > 0 && regexp.MustCompile(`bind_to_\w*port\(|\.bind\(`).MatchString(ls[line-1]) {
		on = "address"
	}
	return on, site(f, line)
}

func portIn(f File) string {
	for _, l := range lines(f) {
		at := startsAt.FindStringIndex(l)
		if at == nil {
			continue
		}
		l = l[at[0]:]
		if !isScript.MatchString(f.Path) {
			l = waiting.ReplaceAllString(l, "listen()")
		}
		if m := portNumber.FindStringSubmatch(anIP.ReplaceAllString(l, "")); m != nil {
			return m[1]
		}
	}
	return ""
}

var waiting = regexp.MustCompile(`(?i)\blisten\s*\((?:[^()"']|\([^()"']*\))*\)`)

var portNumber = regexp.MustCompile(`(?:(?i:listen|serve\w*|server|bind|run)\(|port\s*=|:|,)\s*["']?:?(\d{2,5})\b`)

var anIP = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)

func (d *Door) answer(s Server, router string) {
	yes := func(why, where string) Answer { return Answer{"yes", why, where} }
	d.Computer = yes("The program is on it.", d.Site)
	if d.Listens == "computer" {
		no := Answer{"no", "It only listens on this same computer.", d.Site}
		d.Network, d.Internet = no, no
		if router != "" {
			d.Internet = Answer{"maybe", "The code can open a way through the router or a tunnel.", router}
		}
		return
	}
	on := map[string]string{"all": "It listens on all the networks of the computer.", "address": "It listens on one address of the computer, chosen at run time.", "unknown": "It is not known on which address it listens."}[d.Listens]
	d.Network = Answer{map[bool]string{true: "maybe", false: "yes"}[d.Listens == "unknown"], on + " The firewall of the computer has the last word.", d.Site}
	filter := ""
	for _, t := range s.Traits {
		if t.Topic == "From where" && t.Found {
			filter = t.Site
		}
	}
	switch {
	case filter != "":
		d.Internet = Answer{"no", "It looks at the address of whoever calls and only serves the ones it accepts.", filter}
	case router != "":
		d.Internet = Answer{"maybe", "The code can open a way through the router or a tunnel.", router}
	default:
		d.Internet = Answer{"maybe", "Only if the router sends this port here, or the computer has a public address. The code does not ask the router to.", d.Site}
	}
}

func (r *Reach) Clone() *Reach {
	c := *r
	c.Doors, c.Exits = slices.Clone(r.Doors), slices.Clone(r.Exits)
	return &c
}

func (r *Reach) Interpreted(port, address, by, where string) {
	if port != "" && !slices.ContainsFunc(r.Doors, func(d Door) bool { return d.Port == port }) {
		maybe := Answer{"maybe", "Interpreted by " + by + ": only that the line exists was checked.", where}
		file, _, _ := strings.Cut(where, ":")
		r.Doors = append(r.Doors, Door{File: file, Site: where, Port: port, Listens: "unknown", Guessed: true, Computer: maybe, Network: maybe, Internet: maybe})
	}
	if address == "" {
		return
	}
	p := parse(address)
	if p.host == "" {
		p = parse("https://" + address)
		p.url = address
	}
	if p.host == "" || slices.ContainsFunc(r.Exits, func(e Exit) bool { return e.Host == p.host }) {
		return
	}
	e := Exit{Host: p.host, Zone: zoneOf(p.host), How: "interpreted by " + by, URLs: []Target{{p.url, where}}, Sites: []string{where}, Guessed: true}
	e.Name = e.called()
	r.Exits = append(r.Exits, e)
	r.Loose = slices.DeleteFunc(slices.Clone(r.Loose), func(u Target) bool { return parse(u.URL).host == p.host })
}

func Published(where, port string, computer bool) Door {
	file, _, _ := strings.Cut(where, ":")
	d := Door{File: path.Base(file), Site: where, Port: port, Listens: "all"}
	if computer {
		d.Listens = "computer"
	}
	d.answer(Server{}, "")
	return d
}
