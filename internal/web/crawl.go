package web

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/secret"
)

const maxPages = 15

var (
	ofAnAPI     = regexp.MustCompile(`(?i)^/(api|graphql|rest|v\d+)(/|$)`)
	onlyGuessed = []string{"list"}
	madeUpForms = []string{"/%s", "/%s", "/api/%s", "/%s.php", "/.%s", "/admin/%s"}
	methods     = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
)

type crawl struct {
	*probe
	res     *Result
	start   string
	routes  map[string]*Route
	order   []string
	pages   []string
	scripts []string
}

func (c *crawl) say(format string, a ...any) {
	if c.op.Progress != nil {
		c.op.Progress(fmt.Sprintf(format, a...))
	}
}

func (c *crawl) notice(format string, a ...any) {
	c.res.Notices = append(c.res.Notices, fmt.Sprintf(format, a...))
}

func (c *crawl) run() error {
	c.say("Opening the page")
	cover, err := c.send("GET", c.start)
	if err != nil {
		if c.ctx.Err() != nil {
			return c.ctx.Err()
		}
		return fmt.Errorf("cannot connect to %s", c.base.Host)
	}
	if c.published {
		c.res.Lacks = lacks(cover, c.base.Hostname())
	}
	c.say("Looking at how it is served")
	c.res.Entrances = c.entrances()
	if c.op.Stealth {
		c.lightly(cover)
		return c.ctx.Err()
	}
	c.say("Checking what it answers to made-up routes")
	c.learnMadeUp()

	c.record(c.start, "GET", "front", "")
	c.say("Reading the frontend code")
	c.readPages(cover)
	c.readScripts()
	c.readLists()
	c.readDocs()
	for _, r := range common {
		c.record("/"+r, "", "list", "")
	}
	for i, route := range c.order {
		if i%10 == 0 {
			c.say("Testing routes: %d of %d", i+1, len(c.order))
		}
		c.try(route)
	}
	c.say("Looking for files that should not be visible")
	c.tryFiles()
	c.finish()
	return c.ctx.Err()
}

func (c *crawl) lightly(cover *response) {
	c.say("Reading the page and its scripts")
	c.record(c.start, "GET", "front", "")
	c.readPage(cover, c.start)
	c.readScripts()
	for _, x := range c.routes {
		x.Reading, x.Group = "written in the page; not requested", "untested"
	}
	x := c.routes[clean(c.start)]
	x.State, x.Format, x.Reading, x.Destination, x.Group = cover.state, cover.kind, reading(cover.state), cover.destination, "used"
	c.notice("Stealth: only the page and its scripts were asked for. The addresses written in them were not tried, and nothing else was looked for.")
	c.finish()
}

func (c *crawl) learnMadeUp() {
	for _, form := range madeUpForms {
		route := fmt.Sprintf(form, random())
		if r, err := c.send("GET", route); err == nil {
			c.invents = append(c.invents, fingerprintOf(r, route))
			clear(r.payload)
		}
	}
}

func (c *crawl) record(route, method, origin, cameFrom string) {
	if route = clean(route); route == "" {
		return
	}
	x := c.routes[route]
	if x == nil {
		x = &Route{Route: route}
		c.routes[route] = x
		c.order = append(c.order, route)
	}
	x.Methods = addNew(x.Methods, method)
	x.Origin = addNew(x.Origin, origin)
	x.SeenIn = addNew(x.SeenIn, cameFrom)
}

func addNew(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

func (c *crawl) readPages(cover *response) {
	c.readPage(cover, c.start)
	seen := map[string]bool{c.start: true}
	for i := 0; i < len(c.pages) && i < maxPages; i++ {
		page := c.pages[i]
		if seen[page] || risky.MatchString(page) {
			continue
		}
		seen[page] = true
		if r, err := c.send("GET", page); err == nil {
			c.readPage(r, page)
		}
	}
}

func (c *crawl) readPage(r *response, route string) {
	if r.kind != "text/html" {
		return
	}
	defer clear(r.payload)
	c.others(string(r.payload), route)
	c.allowed(r.headers.Get("Content-Security-Policy"), route)
	for _, m := range inline.FindAllStringSubmatch(string(r.payload), -1) {
		c.asks(m[1], route)
	}
	c.keys(r.payload, route)
	h := extractHTML(string(r.payload), c.base, route)
	for _, m := range h.routes {
		c.record(m.route, m.method, "front", route)
	}
	c.pages, c.scripts = append(c.pages, h.pages...), append(c.scripts, h.scripts...)
}

func (c *crawl) readScripts() {
	slices.Sort(c.scripts)
	c.scripts = slices.Compact(c.scripts)
	most := maxScripts
	if c.op.Stealth {
		most = fewScripts
	}
	for i := 0; i < len(c.scripts); i++ {
		if i == most {
			c.notice("There are more than %d JavaScript files; only the first ones were read.", most)
			return
		}
		if r, err := c.send("GET", c.scripts[i]); err == nil && r.state == 200 {
			c.readScript(r, c.scripts[i])
		}
	}
}

func (c *crawl) readScript(r *response, route string) {
	defer clear(r.payload)
	if len(r.payload) == maxBody {
		c.notice("%s is very large and was only read in part.", route)
	}
	js := strings.ReplaceAll(string(r.payload), c.base.Scheme+"://"+c.base.Host+"/", "/")
	c.others(js, route)
	c.asks(js, route)
	c.keys(r.payload, route)
	if !c.op.Stealth {
		if m := c.original(js, route); m != "" {
			c.res.Maps = append(c.res.Maps, m)
		}
	}
	for _, m := range extractJS(js) {
		c.record(m.route, m.method, "front", route)
	}
	for _, s := range scriptsOf(js, route) {
		c.scripts = addNew(c.scripts, s)
	}
}

func (c *crawl) readLists() {
	for _, list := range []string{"/robots.txt", "/sitemap.xml"} {
		r, err := c.send("GET", list)
		if err != nil || r.state != 200 || r.kind == "text/html" {
			continue
		}
		for i, m := range listed.FindAllStringSubmatch(string(r.payload), -1) {
			if i == maxListed {
				c.notice("%s has more than %d addresses; only the first ones were looked at.", list, maxListed)
				break
			}
			u, err := c.base.Parse(m[1] + m[2])
			if err == nil && u.Host == c.base.Host && !strings.Contains(u.Path, "*") {
				c.record(u.Path, "GET", "documented", list)
			}
		}
		clear(r.payload)
	}
}

var namesDocs = regexp.MustCompile(`(?i)(openapi|swagger|api-docs?)[^/]*(\.json)?$`)

func (c *crawl) readDocs() {
	places := slices.Clone(docs)
	for _, route := range c.order {
		if namesDocs.MatchString(route) && !strings.ContainsAny(route, "{}") && !risky.MatchString(route) {
			places = addNew(places, route)
		}
	}
	for _, at := range places {
		r, err := c.send("GET", at)
		if err != nil || r.state != 200 {
			continue
		}
		var doc struct {
			Paths    map[string]map[string]json.RawMessage
			BasePath string
			Servers  []struct{ URL string }
		}
		if json.Unmarshal(r.payload, &doc) == nil && len(doc.Paths) > 0 {
			c.record(at, "GET", "documented", "")
		}
		before := strings.TrimRight(doc.BasePath, "/")
		if len(doc.Servers) > 0 {
			if u, err := c.base.Parse(at); err == nil {
				if u, err = u.Parse(doc.Servers[0].URL); err == nil && u.Host == c.base.Host {
					before = strings.TrimRight(u.Path, "/")
				}
			}
		}
		for route, answers := range doc.Paths {
			route = before + route
			for m := range answers {
				if m = strings.ToUpper(m); slices.Contains(methods, m) {
					c.record(route, m, "documented", at)
				}
			}
		}
		clear(r.payload)
	}
}

func (c *crawl) try(route string) {
	x := c.routes[route]
	x.Reading, x.Group = reading(0), "untested"
	switch {
	case strings.ContainsAny(route, "{}"):
		x.Reading = "needs a value; not requested"
		return
	case risky.MatchString(route):
		x.Reading = "could change something; not requested"
		return
	}
	r, err := c.send("GET", route)
	if err != nil {
		return
	}
	defer clear(r.payload)
	x.State, x.Format, x.Reading, x.Destination, x.Allows = r.state, r.kind, reading(r.state), r.destination, r.allows
	guessed := slices.Equal(x.Origin, onlyGuessed)
	switch {
	case route != c.start && c.madeUp(r, route):
		x.Group, x.Reading = "no-signs", "same as a made-up route"
		if guessed {
			return
		}
	case r.state == 401 || r.state == 403:
		x.Group = "permission"
	case guessed:
		x.Group = "unused"
	default:
		x.Group = "used"
	}
	if len(x.Allows) > 0 {
		return
	}
	if o, err := c.send("OPTIONS", route); err == nil && o.state < 500 {
		x.Allows = o.allows
	}
}

func (c *crawl) tryFiles() {
	method, reading := "GET", "visible file"
	if c.published {
		method, reading = "HEAD", Unread
	}
	for _, f := range slices.Sorted(maps.Keys(files)) {
		r, err := c.send(method, f)
		if err != nil {
			continue
		}
		if r.state == 200 && c.isExposed(r, f) {
			x := &Route{Route: f, State: 200, Format: r.kind, Reading: reading, Origin: onlyGuessed, Group: "file"}
			if strings.Contains(f, ".env") {
				x.Names = secret.Names(r.payload)
			}
			c.order = addNew(c.order, f)
			c.routes[f] = x
		}
		clear(r.payload)
	}
}

func (c *crawl) isExposed(r *response, file string) bool {
	if c.published {
		return c.isThere(r, file)
	}
	return files[file](r.payload)
}

func (c *crawl) finish() {
	if c.failures >= maxFailures {
		c.notice("The server failed several times in a row and the test stopped before finishing.")
	} else if c.n >= maxRequests {
		c.notice("The maximum number of requests was reached; the result is incomplete.")
	}
	for _, k := range c.order {
		x := c.routes[k]
		nothingFound := x.Group == "no-signs" || x.Group == "untested"
		written := c.op.Stealth && ofAnAPI.MatchString(x.Route)
		if foreign(x, c.routes) && !written || nothingFound && slices.Equal(x.Origin, onlyGuessed) {
			continue
		}
		c.res.Routes = append(c.res.Routes, *x)
	}
	slices.SortFunc(c.res.Routes, func(a, b Route) int { return strings.Compare(a.Route, b.Route) })
	slices.SortStableFunc(c.named, func(a, b Other) int { return int(a.How - b.How) })
	c.res.Requests, c.res.Marks, c.res.Others, c.res.Keys = c.n, c.marks, c.named, c.given
}
