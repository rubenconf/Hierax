package drawing

import (
	"cmp"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/containers"
	"hierax/internal/hosting"
	"hierax/internal/network"
	"hierax/internal/schema"
)

const (
	addressesInRoom = 6
	servedInRoom    = 4
	servicesShown   = 8
)

const (
	atDoor = iota
	atScreens
	atAddresses
	atLayers
	atTables = atLayers + 4
)

var keepsTables = regexp.MustCompile(`(?i)(^|[/-])(pg|postg|mysql|mariadb|percona|mongo|mssql|cockroach|timescale|azure-sql)`)

type room struct {
	name, kind string
	role       string
	nets       []string
	doors      []containers.Container
	columns    [atTables + 1][]string
	says       []string
}

type system struct {
	*Drawing
	facts *Facts
	in    *containers.System
	rooms []*room
	home  map[string]int

	groups map[string][]Request
	serves map[string][]Request
	files  map[string][]string
	page   map[string]string
	front  string
}

func (h *Facts) OfSystem(name string, s *containers.System, reach *network.Reach, tables []schema.Table, o Hosting) *Drawing {
	b := &system{Drawing: &Drawing{Title: name, Journeys: []Journey{}, Missing: []Fact{}}, facts: h, in: s, home: map[string]int{}, groups: map[string][]Request{}, serves: map[string][]Request{}, files: map[string][]string{}, page: map[string]string{}, front: h.frontFolder()}
	if s != nil {
		for _, c := range s.Containers {
			b.roomOf([]containers.Container{c})
		}
	}
	shown, used, left := b.addresses()
	b.layers()
	b.code()
	b.tables(openFirst(used, tables), tables)
	b.uses(shown)
	b.doors()
	b.exposed(tables)
	b.fill(tables)
	plugs, away := b.exits(reach, o.Hosts)
	plugs = slices.Concat(b.mcpServers(), plugs)
	if o.Web != "" {
		plugs, away = b.others(o)
	}
	if s != nil {
		stores, own := stores(s)
		plugs = slices.Concat(stores, plugs)
		if own > 0 {
			away += " Not drawn: " + plural(own, "file") + " of the project that only one container uses."
		}
	}
	b.Flows = oneEach(b.Flows)
	b.arrange(plugs)
	b.hosted(o)
	b.kinds()
	b.Note = strings.TrimSpace(saidBy(s) + left + away)
	if o.Web != "" {
		b.Note = "What it answers from outside, without an account." + away
	}
	b.noNulls()
	return b.Drawing
}

func saidBy(s *containers.System) string {
	if s == nil {
		return "What the code says, not what is running now. "
	}
	r := "From " + s.File + ", not from what is running now. "
	if also := slices.DeleteFunc(slices.Clone(s.Others), func(o string) bool { return !containers.IsCompose(o) }); len(also) > 0 {
		r += "There is also " + firstOf(also, 4) + ". "
	}
	return r
}

func (b *system) roomOf(cs []containers.Container) int {
	for i, r := range b.rooms {
		if slices.ContainsFunc(r.doors, func(d containers.Container) bool {
			return slices.ContainsFunc(cs, func(c containers.Container) bool { return c.ID == d.ID })
		}) {
			for _, c := range cs {
				if !slices.ContainsFunc(r.doors, func(d containers.Container) bool { return d.ID == c.ID }) {
					r.doors = append(r.doors, c)
				}
			}
			return i
		}
	}
	b.rooms = append(b.rooms, &room{doors: cs})
	return len(b.rooms) - 1
}

func (b *system) roomFor(name, kind string) int {
	i := slices.IndexFunc(b.rooms, func(r *room) bool { return r.name == name && r.doors == nil })
	if i < 0 {
		i = len(b.rooms)
		b.rooms = append(b.rooms, &room{name: name, kind: kind})
	}
	return i
}

func (b *system) where(site string) int {
	if b.in != nil {
		if cs := b.in.Runs(fileOf(site)); len(cs) > 0 {
			i := b.roomOf(cs)
			b.merge(i)
			return i
		}
		if folder, _, inside := strings.Cut(fileOf(site), "/"); inside && !containers.IsCompose(b.in.File) {
			return b.roomFor(folder, "backend")
		}
		return b.roomFor("Code, container not known", "backend")
	}
	return b.roomFor(b.Title, "backend")
}

func (b *system) merge(into int) {
	for i, r := range b.rooms {
		if i != into && r.doors != nil && slices.ContainsFunc(b.rooms[into].doors, func(d containers.Container) bool { return d.ID == r.doors[0].ID }) {
			r.doors = nil
		}
	}
}

func (b *system) put(room, column int, n Node) {
	if _, drawn := b.home[n.ID]; drawn {
		return
	}
	b.home[n.ID] = room
	b.rooms[room].columns[column] = append(b.rooms[room].columns[column], n.ID)
	b.Nodes = append(b.Nodes, n)
}

func (b *system) join(from, to, carries string, seen bool, site string) {
	b.Flows = append(b.Flows, Flow{From: from, To: to, Carries: carries, Seen: seen, Evidence: []string{carries}, Sites: []string{site}, Code: []Chunk{}})
}

func (b *system) addresses() (shown map[int][]Area, tables ranking, left string) {
	shown, all := map[int][]Area{}, []Area{}
	byRoom, order := map[int][]Request{}, []int{}
	for _, q := range b.facts.requests() {
		i := b.where(q.Site)
		if byRoom[i] == nil {
			order = append(order, i)
		}
		byRoom[i] = append(byRoom[i], q)
	}
	for _, i := range order {
		var api, served []Request
		for _, q := range byRoom[i] {
			if q.screen {
				served = append(served, q)
			} else {
				api = append(api, q)
			}
		}
		shown[i] = append(b.share(i, atAddresses, api, addressesInRoom), b.share(i, atScreens, served, servedInRoom)...)
		b.rooms[i].says = append(b.rooms[i].says, plural(len(byRoom[i]), "request"))
		all = append(all, shown[i]...)
	}
	b.pages(all)
	tables = mostUsed(all, tablesShown, func(q Request) []string { return append(slices.Clone(q.Writes), q.Reads...) })
	return shown, tables, leftOut(0, tables.left, 0)
}

func (b *system) share(room, column int, rs []Request, most int) (r []Area) {
	if len(rs) == 0 {
		return nil
	}
	pieces, rest := shareOut(rs), []Request(nil)
	slices.SortStableFunc(pieces, func(x, y []Request) int { return b.facts.written(y) - b.facts.written(x) })
	if len(pieces) > most {
		pieces, rest = pieces[:most-1], slices.Concat(pieces[most-1:]...)
	}
	for _, p := range pieces {
		r = append(r, areaOf(p))
	}
	slices.SortFunc(r, func(x, y Area) int { return cmp.Compare(x.Name, y.Name) })
	kind, others := "", "the other addresses"
	if column == atScreens {
		kind, others = "page ", "the other pages"
	}
	if rest != nil {
		r = append(r, Area{ID: "rest", Name: others, Requests: rest, Group: true})
	}
	for i := range r {
		r[i].ID = fmt.Sprint("room-", room, " ", kind, r[i].ID)
		n := b.facts.pieceOf(r[i])
		for _, q := range r[i].Requests {
			n.Evidence = append(n.Evidence, Fact{Text: q.Text, Site: q.Site})
		}
		if column == atScreens {
			n.Kind = "screen"
		}
		if r[i].Group {
			b.groups[n.ID] = r[i].Requests
		}
		b.serves[n.ID] = r[i].Requests
		b.put(room, column, n)
	}
	return r
}

func (b *system) layers() {
	s := b.facts.structure
	if s == nil || len(s.Layers) < 2 {
		return
	}
	for _, l := range s.Layers {
		files := map[int][]string{}
		for _, f := range l.Files {
			if i := b.where(f); l.ID != "view" && !b.isFront(f) && b.rooms[i].columns[atAddresses] != nil {
				files[i] = append(files[i], f)
			}
		}
		for i := range b.rooms {
			n := files[i]
			if n == nil {
				continue
			}
			b.files[layerID(i, l.ID)] = n
			b.put(i, atLayers+layerPlace[l.ID].Column, Node{ID: layerID(i, l.ID), Kind: cmp.Or(layerKind[l.ID], "backend"), Name: l.Name, Parts: []string{plural(len(n), "file")}, Refs: []string{}, Evidence: []Fact{}, Weight: 1})
		}
	}
	for _, l := range s.Links {
		i := b.where(l.Site)
		if from, to := layerID(i, l.From), layerID(i, l.To); b.drawn(from) && b.drawn(to) {
			b.join(from, to, plural(l.Times, "use"), true, l.Site)
			b.Flows[len(b.Flows)-1].Against = l.Against
		}
	}
}

func (b *system) code() {
	for i, r := range b.rooms {
		var files []string
		for _, c := range r.doors {
			files = append(files, c.Files...)
		}
		if r.doors == nil && r.name != "" && b.facts.program != nil {
			for _, o := range b.facts.inventory() {
				if f := fileOf(o.site); b.in == nil || len(b.in.Runs(f)) == 0 {
					files = append(files, f)
				}
			}
		}
		slices.Sort(files)
		name := "Code"
		files = slices.DeleteFunc(slices.Compact(files), func(f string) bool {
			for id, in := range b.files {
				if b.home[id] == i && slices.Contains(in, f) {
					name = "Other code"
					return true
				}
			}
			return false
		})
		var front, back []string
		for _, f := range files {
			if b.isFront(f) {
				front = append(front, f)
			} else {
				back = append(back, f)
			}
		}
		b.putFiles(i, atScreens, frontCode, "Frontend code", front)
		b.putFiles(i, atLayers, otherCode, name, back)
	}
}

const (
	otherCode = "code"
	frontCode = "front"
)

func (b *system) putFiles(room, column int, layer, name string, files []string) {
	if len(files) > 0 {
		id := layerID(room, layer)
		b.files[id] = files
		b.put(room, column, Node{ID: id, Kind: "backend", Name: name, Parts: []string{plural(len(files), "file")}, Refs: []string{}, Evidence: []Fact{}, Weight: 1})
	}
}

func layerID(room int, layer string) string { return fmt.Sprint("room-", room, " layer-", layer) }

func (b *system) drawn(id string) bool { _, ok := b.home[id]; return ok }

func (b *system) layerOf(site string) string {
	if s := b.facts.structure; s != nil && site != "" {
		for _, l := range s.Layers {
			if id := layerID(b.where(site), l.ID); slices.Contains(l.Files, fileOf(site)) && b.drawn(id) {
				return id
			}
		}
	}
	for _, layer := range []string{otherCode, frontCode} {
		if id := layerID(b.where(site), layer); site != "" && slices.Contains(b.files[id], fileOf(site)) {
			return id
		}
	}
	return ""
}

func (b *system) tables(r ranking, declared []schema.Table) {
	var touches []touch
	if len(r.names) == 0 {
		touches = b.facts.touchesOfCode()
		for _, t := range touches {
			r.names = append(r.names, t.table)
		}
		for _, t := range declared {
			r.names = append(r.names, t.Name)
		}
		slices.Sort(r.names)
		r.names = slices.Compact(r.names)
		r.left = max(0, len(r.names)-tablesShown)
		r.names = r.names[:len(r.names)-r.left]
	}
	if len(r.names) == 0 {
		return
	}
	i, n := -1, 0
	for j, r := range b.rooms {
		if len(r.doors) == 1 && r.doors[0].Data && keepsTables.MatchString(r.doors[0].Made()) {
			i, n = j, n+1
		}
	}
	if n != 1 {
		i = b.roomFor("Tables", "data")
		if b.in != nil {
			b.rooms[i].says = append(b.rooms[i].says, "container not known")
		}
	}
	for _, t := range r.names {
		b.put(i, atTables, Node{ID: "table-" + t, Kind: "data", Name: limit(t, 30), Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1})
	}
	b.rooms[i].says = append(b.rooms[i].says, plural(len(r.names)+r.left, "table"))
	for _, t := range touches {
		if from := b.layerOf(t.site); from != "" && b.drawn("table-"+t.table) {
			b.join(from, "table-"+t.table, map[bool]string{true: "writes", false: "reads"}[t.writes], true, t.site)
		}
	}
}

type touch struct {
	table, site string
	writes      bool
}

func (h *Facts) touchesOfCode() (r []touch) {
	if h.program == nil {
		return nil
	}
	for _, f := range h.program.functions {
		for _, c := range f.CallsTo {
			if c.To.Table != "" && !c.To.Guess {
				r = append(r, touch{c.To.Table, c.Site, c.To.Writes})
			}
		}
	}
	slices.SortFunc(r, func(x, y touch) int { return cmp.Or(cmp.Compare(x.site, y.site), cmp.Compare(x.table, y.table)) })
	return r
}

func (b *system) uses(shown map[int][]Area) {
	type done struct {
		site   string
		tables [][3]string
	}
	by := map[string]done{}
	for _, x := range b.facts.routes {
		d := done{site: cmp.Or(x.ActionSite, x.Site)}
		for _, t := range x.Tables {
			d.tables = append(d.tables, [3]string{t.Table, map[bool]string{true: "writes", false: "reads"}[t.Writes], t.Site})
		}
		by[x.Method+" "+x.Path] = d
	}
	for i := range b.rooms {
		for _, a := range shown[i] {
			id := a.ID
			for _, q := range a.Requests {
				for _, f := range q.From {
					b.line(b.page[f], id, q, q.sent())
				}
				answers := b.layerOf(by[q.Text].site)
				if answers != "" {
					b.line(id, answers, q, q.Method)
				}
				for _, t := range by[q.Text].tables {
					from := cmp.Or(answers, id)
					if answers != "" {
						from = cmp.Or(b.layerOf(t[2]), from)
					}
					b.line(from, "table-"+t[0], Request{Text: q.Text, Site: t[2]}, t[1])
				}
			}
		}
	}
}

func (b *system) doors() {
	roles, main := map[string]role{}, map[string]bool{}
	if b.in != nil {
		for _, r := range b.rooms {
			for _, c := range r.doors {
				roles[c.ID] = b.roleOf(c, r.columns[atAddresses] != nil)
			}
		}
		main = mainDoors(b.in, roles)
	}
	for i, r := range b.rooms {
		counted := r.says
		r.says = nil
		for _, c := range r.doors {
			is := roles[c.ID]
			r.kind, r.role = cmp.Or(r.kind, is.kind), cmp.Or(r.role, is.name)
			for _, s := range []string{is.name, firstOf(routesOf(c), 1), wayIn(c)} {
				if s != "" && !slices.Contains(r.says, s) {
					r.says = append(r.says, s)
				}
			}
			for _, n := range c.Networks {
				if !slices.Contains(r.nets, n) {
					r.nets = append(r.nets, n)
				}
			}
			r.name = strings.TrimPrefix(r.name+", "+cmp.Or(c.Name, b.Title), ", ")
			b.put(i, atDoor, Node{ID: containerID(c.ID), Kind: is.kind, Name: cmp.Or(c.Name, b.Title), Shape: "door", What: is.name, Parts: slices.Concat([]string{is.name, limit(c.Image, 40)}, routesOf(c), portsOf(c)), Refs: []string{}, Evidence: []Fact{{Text: c.Image, Site: c.Site}}, Weight: 1, IP: firstOf(c.Addresses(), 2)})
			for _, p := range c.Ports {
				if p.Outside != "" {
					b.join("outside", containerID(c.ID), cmp.Or(firstOf(routesOf(c), 2), portSaid(p)), true, p.Site)
					f := &b.Flows[len(b.Flows)-1]
					f.Kind, f.Ports = map[bool]string{true: "enter", false: "side"}[main[c.ID]], strings.Trim(p.Outside, "?")
				}
			}
			for _, l := range c.Links {
				b.join(containerID(c.ID), containerID(l.To), l.Via, !l.Waits, l.Site)
				f := &b.Flows[len(b.Flows)-1]
				if f.Closed, f.Waits, f.Ports = l.Apart, l.Waits, l.Port; !l.Waits && !l.Apart && l.Port == "" {
					f.Ports, f.Usual = b.listens(l.To)
				}
			}
		}
		r.says = append(r.says, counted...)
		inside := slices.Concat(r.columns[atScreens], r.columns[atAddresses])
		if len(inside) == 0 {
			continue
		}
		door := "outside"
		if len(r.columns[atDoor]) > 0 {
			door = r.columns[atDoor][0]
		} else if b.in != nil {
			continue
		}
		for _, id := range inside {
			b.join(door, id, "requests", false, "")
			b.Flows[len(b.Flows)-1].Secondary = door != "outside"
		}
	}
	b.Nodes = append(b.Nodes, Node{ID: "outside", Kind: "external", Shape: "computer", Name: "Whoever connects", Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1})
}

func (b *system) listens(id string) (string, bool) {
	i := slices.IndexFunc(b.in.Containers, func(c containers.Container) bool { return c.ID == id })
	if i < 0 {
		return "", false
	}
	port, written := b.in.Containers[i].Listens()
	return port, port != "" && !written
}

func wayIn(c containers.Container) string {
	open, own := []string{}, []string{}
	for _, p := range c.Ports {
		if p.Computer {
			own = append(own, p.Outside)
		} else if p.Outside != "" {
			open = append(open, strings.Replace(p.Outside, "?", "not written", 1))
		}
	}
	path := c.Reach.Path
	switch {
	case len(open) > 0:
		return "open: port " + firstOf(open, 3)
	case len(own) > 0:
		return "only this computer: port " + firstOf(own, 3)
	case len(path) > 1:
		return "reachable from " + path[len(path)-2]
	}
	return "not open"
}

func (b *system) exits(reach *network.Reach, hosts map[string]hosting.Host) (r []plug, left string) {
	if reach == nil {
		return nil, ""
	}
	more := 0
	for _, e := range reach.Exits {
		if !isOutside(e) || b.facts.isMCP(e.Host) {
			continue
		}
		if slices.ContainsFunc(r, func(p plug) bool { return p.node.ID == "exit-"+e.Name }) {
			continue
		}
		if len(r) == servicesShown {
			more++
			continue
		}
		name := e.Name
		if net.ParseIP(e.Host) != nil {
			name = "An address by its number"
		}
		p := plug{node: Node{ID: "exit-" + e.Name, Kind: "external", Name: limit(name, 28), Parts: []string{"on the internet"}, Evidence: []Fact{}}}
		if e.Host == "" {
			p.node.Parts = []string{"address in a setting"}
		}
		if h, looked := hosts[e.Host]; looked {
			p.node.tell(h)
		}
		p.wires = b.wires(Flow{To: p.node.ID, Carries: "calls", Seen: !e.Guessed, Evidence: []string{e.How}}, e.Host, e.Sites)
		r = append(r, p)
	}
	if more > 0 {
		left = " " + plural(more, "more service") + " only in Network."
	}
	return r, left
}

func (r *room) address() string {
	var all []string
	for _, c := range r.doors {
		all = append(all, c.Addresses()...)
	}
	return firstOf(all, 2)
}

func (b *system) arrange(plugs []plug) {
	next, nets := make([][]int, len(b.rooms)), make([][]string, len(b.rooms))
	for _, f := range b.Flows {
		if from, ok := b.home[f.From]; ok && !f.Closed && from != b.home[f.To] {
			next[from] = append(next[from], b.home[f.To])
		}
	}
	level, inside := deepen(len(b.rooms), func(i int) []int { return next[i] }), map[string]*Place{}
	zones := make([]Zone, len(b.rooms))
	for i, r := range b.rooms {
		nets[i] = r.nets
		zones[i] = Zone{ID: fmt.Sprint("room-", i), Name: r.name, Role: r.role, IP: r.address(), Kind: r.kind, Says: append([]string{}, r.says...), Grounds: r.grounds()}
		x := 0
		for _, c := range r.columns {
			for y, id := range c {
				inside[id] = &Place{x, (float64(y) - float64(len(c)-1)/2) * rowGap}
			}
			if len(c) > 0 {
				x, zones[i].Nodes = x+1, append(zones[i].Nodes, c...)
			}
		}
	}

	var all []Zone
	docker, row := Zone{Name: b.in.Runner()}, 0.0
	for _, band := range b.bands(lanes(b.in, nets), level, zones) {
		for _, l := range band.lanes {
			ground, count, howMany := Zone{}, map[int]int{}, 0
			for _, i := range l.rooms {
				if zones[i].Nodes == nil {
					continue
				}
				at := (band.tall-l.tall[level[i]])/2 + float64(count[level[i]])
				count[level[i]]++
				zones[i].Place = &Place{1 + level[i], (row + at) * rowGap}
				ground.Nodes = append(ground.Nodes, zones[i].Nodes...)
				howMany += len(b.rooms[i].doors)
			}
			if len(l.nets) > 0 {
				z := groundOf(b.in, l.nets, howMany)
				z.Kind, z.Nodes = "network", ground.Nodes
				all, docker.Nodes = append(all, z), append(docker.Nodes, ground.Nodes...)
			}
		}
		row += band.tall + betweenGrounds - 0.3
	}
	if docker.Nodes != nil {
		all = append([]Zone{docker}, all...)
	}
	for i := range b.Nodes {
		b.Nodes[i].Place = inside[b.Nodes[i].ID]
	}
	b.around(plugs, zones, &all)
	b.Zones = append(all, slices.DeleteFunc(zones, func(z Zone) bool { return z.Place == nil })...)
}

type band struct {
	lanes []tallLane
	tall  float64
}

type tallLane struct {
	lane
	tall        map[int]float64
	first, last int
}

func (b *system) bands(all []lane, level []int, zones []Zone) (r []band) {
	for _, l := range all {
		t, first, last, most := tallLane{lane: l, tall: map[int]float64{}}, len(level), -1, 0.0
		for _, i := range l.rooms {
			if zones[i].Nodes != nil {
				t.tall[level[i]]++
				first, last, most = min(first, level[i]), max(last, level[i]), max(most, t.tall[level[i]])
			}
		}
		if last < 0 {
			continue
		}
		free := func(x band) bool {
			return !slices.ContainsFunc(x.lanes, func(o tallLane) bool { return o.first <= last && first <= o.last })
		}
		t.first, t.last = first, last
		i := slices.IndexFunc(r, free)
		if i < 0 {
			i, r = len(r), append(r, band{})
		}
		r[i].lanes, r[i].tall = append(r[i].lanes, t), max(r[i].tall, most)
	}
	return r
}

func (b *system) around(plugs []plug, rooms []Zone, zones *[]Zone) {
	last, low, high, place := 0, 1e9, -1e9, map[string]*Place{}
	for _, z := range rooms {
		if z.Place != nil {
			last, low, high = max(last, z.Place.Column), min(low, z.Place.Row), max(high, z.Place.Row)
			for _, id := range z.Nodes {
				place[id] = z.Place
			}
		}
	}
	outside, joined := &Place{0, (low + high) / 2}, false
	for _, f := range b.Flows {
		if f.From == "outside" && place[f.To] != nil && (!joined || f.Kind == "enter") {
			if outside.Row, joined = place[f.To].Row, true; f.Kind == "enter" {
				break
			}
		}
	}
	b.Nodes = slices.DeleteFunc(b.Nodes, func(n Node) bool { return n.ID == "outside" && !joined })
	for i := range b.Nodes {
		if b.Nodes[i].ID == "outside" {
			b.Nodes[i].Place = outside
		}
	}
	row := (low+high)/2 - (float64(len(plugs))-1)/2*plugGap
	for _, ground := range []struct{ name, begins string }{{"MCP SERVERS", "mcp-"}, {"INTERNET", "exit-"}, {"VOLUMES", "store-"}} {
		z := Zone{Name: ground.name}
		for _, p := range plugs {
			if strings.HasPrefix(p.node.ID, ground.begins) {
				p.node.Shape, p.node.Weight, p.node.Refs, p.node.Place = "plate", 1, []string{}, &Place{last + 1, row}
				row += plugGap
				z.Nodes = append(z.Nodes, p.node.ID)
				b.Nodes, b.Flows = append(b.Nodes, p.node), append(b.Flows, p.wires...)
			}
		}
		if z.Nodes != nil {
			row += 1.6
			*zones = append(*zones, z)
		}
	}
}

const plugGap = 2.2
