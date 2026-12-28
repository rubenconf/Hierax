package containers

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/folders"
	"hierax/internal/yaml"
)

type System struct {
	File       string      `json:"file"`
	Apps       []string    `json:"apps"`
	Networks   []Network   `json:"networks"`
	Stores     []Store     `json:"stores"`
	Containers []Container `json:"containers"`
	Others     []string    `json:"others"`
	Borrowed   []string    `json:"borrowed"`

	Alternatives []*System `json:"-"`
	Hidden       []string  `json:"hidden"`

	files []file
}

type file struct {
	app, path string
	doc       *yaml.Entry
}

type Note struct {
	Text string `json:"text"`
	Site string `json:"site"`
}

type Container struct {
	ID    string `json:"id"`
	App   string `json:"app"`
	Name  string `json:"name"`
	Image string `json:"image"`
	Base  string `json:"base"`
	Built string `json:"built"`
	Data  bool   `json:"data"`
	Site  string `json:"site"`
	Ports []Port `json:"ports"`
	Links []Link `json:"links"`

	Networks []string `json:"networks"`
	Mode     string   `json:"mode"`
	Powers   []Note   `json:"powers"`
	Limits   []Note   `json:"limits"`
	Keys     []Note   `json:"keys"`
	User     string   `json:"user"`
	Fixed    []Fixed  `json:"fixed"`
	Mounts   []Mount  `json:"mounts"`
	Reach    Reach    `json:"reach"`
	Routes   []Route  `json:"routes"`
	Files    []string `json:"-"`

	names []string
	homes []string
}

type Port struct {
	Outside  string `json:"outside"`
	Inside   string `json:"inside"`
	Computer bool   `json:"computer"`
	One      bool   `json:"one"`
	Site     string `json:"site"`
}

type Link struct {
	To    string `json:"to"`
	Via   string `json:"via"`
	Port  string `json:"port"`
	Waits bool   `json:"waits"`
	Apart bool   `json:"apart"`
	Site  string `json:"site"`
}

const (
	maxFile  = 256 << 10
	maxDepth = 3
)

var (
	isCompose  = regexp.MustCompile(`(?i)^((docker-|podman-)?compose|(docker-)?stack)([.-][\w-]+)*\.ya?ml$`)
	isMain     = regexp.MustCompile(`(?i)^(docker-|podman-)?compose\.ya?ml$`)
	isOverride = regexp.MustCompile(`(?i)^(docker-)?compose\.override\.ya?ml$`)
	isDocker   = regexp.MustCompile(`(?i)^((docker|container)file([.-][\w.-]+)?|[\w-]+\.dockerfile)$`)
	noInterest = regexp.MustCompile(`^(tests?|\..+)$`)
	isDatabase = regexp.MustCompile(`(?i)(^|[/-])(pg|postg|mysql|mariadb|percona|mongo|redis|valkey|keydb|memcached|elasticsearch|opensearch|clickhouse|cassandra|scylla|mssql|cockroach|influxdb|couchdb|neo4j|timescale|meilisearch|typesense|qdrant|azure-sql)[\w-]*(:|@|$)`)
	byDefault  = regexp.MustCompile(`\$\{\w+:?-([^{}]*)\}`)
	givesHost  = regexp.MustCompile(`(?i)(host|server|url|uri|addr\w*|endpoint|backend|upstream|broker)\W*$`)
	aComment   = regexp.MustCompile(`^\s*(#|//|;|--)`)
)

func IsFile(name string) bool { return isCompose.MatchString(name) || isDocker.MatchString(name) }

func IsCompose(file string) bool { return isCompose.MatchString(path.Base(file)) }

func Read(root fs.FS) *System {
	composes, dockers := look(root)
	first := func(a, b string) int {
		plain := func(p string) int {
			if n := path.Base(p); isMain.MatchString(n) || strings.EqualFold(n, "Dockerfile") {
				return 0
			}
			return 1
		}
		return cmp.Or(plain(a)-plain(b), strings.Count(a, "/")-strings.Count(b, "/"), strings.Compare(a, b))
	}
	slices.SortFunc(composes, first)
	slices.SortFunc(dockers, first)
	mains := onePerApp(root, composes)
	for i := range mains {
		s := newSystem(mains[i])
		if isMain.MatchString(path.Base(mains[i])) && len(mains) > 1 {
			s.File, s.Apps = path.Dir(mains[0]), []string{}
			for _, p := range mains {
				for !strings.HasPrefix(p, s.File+"/") && s.File != "." {
					s.File = path.Dir(s.File)
				}
				s.Apps = append(s.Apps, path.Dir(p))
			}
		}
		for _, o := range composes {
			app := map[bool]string{true: path.Dir(o)}[len(s.Apps) > 0]
			main := slices.ContainsFunc(mains, func(p string) bool { return path.Dir(p) == path.Dir(o) && (len(s.Apps) > 0 || p == s.File) })
			if o == s.File || len(s.Apps) > 0 && slices.Contains(mains, o) || main && isOverride.MatchString(path.Base(o)) {
				s.compose(root, app, o)
			} else {
				s.Others = append(s.Others, o)
			}
		}
		if len(s.Containers) > 0 {
			s.finish(root)
			s.Others = slices.DeleteFunc(s.Others, func(o string) bool { return slices.ContainsFunc(s.files, func(f file) bool { return f.path == o }) })
			if len(s.Apps) == 0 {
				s.alternatives(root, dockers)
			}
			return s
		}
	}
	if k := readCluster(root, dockers); k != nil {
		k.finish(root)
		return k
	}
	for i, p := range dockers {
		c := newContainer("", "", p+":1")
		c.homes = []string{path.Dir(p)}
		if c.built(root, p, ""); c.Image != "" {
			return &System{File: p, Apps: []string{}, Networks: []Network{}, Stores: []Store{}, Containers: []Container{c}, Others: append([]string{}, slices.Delete(dockers, i, i+1)...), Hidden: []string{}}
		}
	}
	return nil
}

func look(root fs.FS) (composes, dockers []string) {
	fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && p != "." && (folders.Skip(p) || noInterest.MatchString(d.Name()) || strings.Count(p, "/") >= maxDepth):
			return fs.SkipDir
		case d.Type().IsRegular() && isCompose.MatchString(d.Name()):
			composes = append(composes, p)
		case d.Type().IsRegular() && isDocker.MatchString(d.Name()):
			dockers = append(dockers, p)
		}
		return nil
	})
	return composes, dockers
}

func newSystem(file string) *System {
	return &System{File: file, Apps: []string{}, Networks: []Network{}, Stores: []Store{}, Others: []string{}, Hidden: []string{}, Borrowed: []string{}}
}

func (s *System) finish(root fs.FS) {
	s.connect()
	s.link(root)
	s.enter()
	s.reaches()
}

func onePerApp(root fs.FS, composes []string) (r []string) {
	for _, p := range composes {
		under := func(o string) bool {
			d := path.Dir(o)
			return d == "." || d == path.Dir(p) || strings.HasPrefix(p, d+"/")
		}
		if isMain.MatchString(path.Base(p)) && !slices.ContainsFunc(r, under) && hasServices(yaml.Read(read(root, p))) {
			r = append(r, p)
		}
	}
	if len(r) == 0 {
		return mostShared(root, composes)
	}
	return r
}

func mostShared(root fs.FS, composes []string) []string {
	names, times := map[string][]string{}, map[string]int{}
	for _, p := range composes {
		for _, e := range yaml.Read(read(root, p)).At("services").Inside {
			names[p] = append(names[p], e.Key)
			times[path.Dir(p)+"/"+e.Key]++
		}
	}
	shared := func(p string) (n int) {
		for _, name := range names[p] {
			n += times[path.Dir(p)+"/"+name] - 1
		}
		return n
	}
	r := slices.Clone(composes)
	slices.SortStableFunc(r, func(a, b string) int {
		return cmp.Or(strings.Count(a, "/")-strings.Count(b, "/"), shared(b)-shared(a))
	})
	return r
}

func hasServices(doc *yaml.Entry) bool {
	return len(doc.At("services").Inside)+len(doc.At("include").Inside) > 0
}

func (s *System) find(app, name string) *Container {
	for i := range s.Containers {
		if c := &s.Containers[i]; c.App == app && c.Name == name {
			return c
		}
	}
	return nil
}

func read(root fs.FS, p string) string {
	if i, err := fs.Stat(root, p); !fs.ValidPath(p) || err != nil || !i.Mode().IsRegular() || i.Size() > maxFile {
		return ""
	}
	b, _ := fs.ReadFile(root, p)
	return string(b)
}

func (s *System) compose(root fs.FS, app, from string) {
	if slices.ContainsFunc(s.files, func(f file) bool { return f.path == from }) {
		return
	}
	s.include(root, app, from, yaml.Read(read(root, from)))
}

func (s *System) include(root fs.FS, app, from string, doc *yaml.Entry) {
	s.files = append(s.files, file{app, from, doc})
	for _, x := range doc.At("include").Inside {
		for _, p := range append([]*yaml.Entry{x, x.At("path")}, x.At("path").Inside...) {
			if p.Value != "" {
				s.compose(root, app, path.Join(path.Dir(from), p.Value))
			}
		}
	}
	for _, e := range doc.At("services").Inside {
		c := s.find(app, e.Key)
		if c == nil {
			s.Containers = append(s.Containers, newContainer(app, e.Key, site(from, e.Line)))
			c = &s.Containers[len(s.Containers)-1]
		}
		c.labels(e, from)
		if v := e.At("image").Value; v != "" && c.Built == "" {
			c.Image, c.Data = byDefault.ReplaceAllString(v, "$1"), isDatabase.MatchString(v)
		}
		for _, k := range []string{"hostname", "container_name"} {
			if v := e.At(k).Value; v != "" {
				c.names = append(c.names, v)
			}
		}
		if b := e.At("build"); b.Line > 0 {
			folder := path.Join(path.Dir(from), cmp.Or(b.Value, b.At("context").Value))
			c.homes = append(c.homes, folder)
			c.built(root, path.Join(folder, cmp.Or(b.At("dockerfile").Value, "Dockerfile")), b.At("target").Value)
		}
		for _, p := range e.At("ports").Inside {
			c.Ports = append(c.Ports, portOf(p, from))
		}
		if f := e.At("env_file"); (f.Value != "" || len(f.Inside) > 0) && !slices.Contains(s.Hidden, c.ID) {
			s.Hidden = append(s.Hidden, c.ID)
		}
	}
}

func newContainer(app, name, where string) Container {
	id := name
	if app != "" {
		id = path.Base(app) + "/" + name
	}
	return Container{ID: id, App: app, Name: name, Site: where, Ports: []Port{}, Links: []Link{}, Networks: []string{}, Powers: []Note{}, Limits: []Note{}, Keys: []Note{}, Fixed: []Fixed{}, Mounts: []Mount{}, Routes: []Route{}, names: []string{name}}
}

func portOf(e *yaml.Entry, file string) Port {
	p := Port{Site: site(file, e.Line)}
	if t := e.At("target"); t.Line > 0 {
		p.Inside, p.Outside = t.Value, plainPort(byDefault.ReplaceAllString(e.At("published").Value, "$1"))
		p.on(plainValue(e.At("host_ip").Value))
		return p
	}
	text, _, _ := strings.Cut(byDefault.ReplaceAllString(e.Value, "$1"), "/")
	parts := strings.Split(text, ":")
	p.Inside = parts[len(parts)-1]
	p.Outside = "?"
	if len(parts) > 1 {
		p.Outside = plainPort(parts[len(parts)-2])
		p.on(strings.Join(parts[:len(parts)-2], ":"))
	}
	return p
}

func (p *Port) on(ip string) {
	p.Computer = isLocal(ip)
	p.One = !p.Computer && ip != "" && ip != "0.0.0.0" && ip != "[::]" && ip != "::"
}

func plainPort(s string) string {
	if s == "" || strings.Trim(s, "0123456789-") != "" {
		return "?"
	}
	return s
}

func isLocal(ip string) bool {
	return strings.HasPrefix(ip, "127.") || ip == "[::1]" || ip == "localhost"
}

func (c *Container) built(root fs.FS, file, target string) {
	c.Built, c.Image = file, ""
	defer func() { c.Data = isDatabase.MatchString(c.Image) }()
	from, args, stage := map[string]string{}, map[string]string{}, ""
	ports := []Port{}
	for i, l := range strings.Split(read(root, file), "\n") {
		w := strings.Fields(l)
		if len(w) < 2 {
			continue
		}
		switch strings.ToUpper(w[0]) {
		case "FROM":
			if target != "" && stage == target {
				c.Ports = append(c.Ports, ports...)
				return
			}
			w = slices.DeleteFunc(w[1:], func(x string) bool { return strings.HasPrefix(x, "--") })
			if len(w) == 0 {
				continue
			}
			image := os.Expand(w[0], func(n string) string { return cmp.Or(args[n], "${"+n+"}") })
			c.Image, stage, ports, c.User = cmp.Or(from[strings.ToLower(image)], image), "", []Port{}, ""
			if len(w) == 3 && strings.EqualFold(w[1], "as") {
				stage = w[2]
				from[strings.ToLower(stage)] = c.Image
			}
		case "USER":
			c.User = w[1]
		case "ARG":
			if name, value, ok := strings.Cut(w[1], "="); ok {
				args[name] = yaml.Unquote(value)
			}
		case "EXPOSE":
			for _, p := range w[1:] {
				p, _, _ = strings.Cut(p, "/")
				ports = append(ports, Port{Inside: p, Site: site(file, i+1)})
			}
		}
	}
	c.Ports = append(c.Ports, ports...)
}

func (s *System) link(root fs.FS) {
	for _, f := range s.files {
		file := f.path
		for _, e := range f.doc.At("services").Inside {
			i := slices.IndexFunc(s.Containers, func(c Container) bool { return c.App == f.app && c.Name == e.Key })
			for _, v := range e.At("environment").Inside {
				name, value := v.Key, v.Value
				if name == "" {
					name, value, _ = strings.Cut(v.Value, "=")
				}
				s.named(i, name+"=", byDefault.ReplaceAllString(value, "$1"), name, site(file, v.Line), inSettings)
			}
			for _, k := range []string{"command", "entrypoint"} {
				for _, v := range append([]*yaml.Entry{e.At(k)}, e.At(k).Inside...) {
					s.named(i, "", v.Value, "its "+k, site(file, v.Line), inSettings)
				}
			}
			for _, v := range e.At("volumes").Inside {
				from, _, _ := strings.Cut(cmp.Or(v.At("source").Value, v.Value), ":")
				if !strings.HasPrefix(from, ".") || strings.HasPrefix(path.Base(from), ".env") {
					continue
				}
				from = path.Join(path.Dir(file), from)
				for n, l := range strings.Split(read(root, from), "\n") {
					if !aComment.MatchString(l) {
						s.Containers[i].serves(l, site(from, n+1))
						s.named(i, "", l, path.Base(from), site(from, n+1), inSettings)
					}
				}
			}
		}
	}
	s.code(root)
	for _, f := range s.files {
		for _, e := range f.doc.At("services").Inside {
			for _, d := range e.At("depends_on").Inside {
				if to := s.find(f.app, cmp.Or(d.Key, d.Value)); to != nil {
					s.find(f.app, e.Key).join(Link{To: to.ID, Via: "waits for it to start", Waits: true, Site: site(f.path, d.Line)})
				}
			}
		}
	}
}

func (s *System) named(i int, before, text, via, where string, points func(to Container, left, right string) bool) {
	for j, other := range s.Containers {
		mine := s.Containers[i]
		together := s.meet(mine, other)
		if j == i || other.App != mine.App && !together {
			continue
		}
		for _, n := range other.names {
			if other.App != mine.App && s.find(mine.App, n) != nil {
				continue
			}
			for at := 0; ; {
				k := strings.Index(text[at:], n)
				if k < 0 {
					break
				}
				start, end := at+k, at+k+len(n)
				at = end
				left, right := before+text[:start], text[end:]
				if partOfName(left, right) || !points(other, left, right) {
					continue
				}
				s.Containers[i].join(Link{To: other.ID, Via: via, Port: portAfter(right), Apart: !together && mine.Mode == "" && other.Mode == "", Site: where})
			}
		}
	}
}

func inSettings(_ Container, left, right string) bool {
	return strings.HasSuffix(left, "//") || strings.HasSuffix(left, "@") && strings.Contains(left, "//") || portAfter(right) != "" || givesHost.MatchString(left)
}

func portAfter(s string) string {
	if !strings.HasPrefix(s, ":") {
		return ""
	}
	n := 1
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	if n < 3 {
		return ""
	}
	return s[1:n]
}

func partOfName(left, right string) bool {
	is := func(c byte) bool {
		return c == '_' || c == '-' || c == '.' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	folder := strings.HasSuffix(left, "/") && !strings.HasSuffix(left, "//")
	return folder || left != "" && is(left[len(left)-1]) || right != "" && is(right[0])
}

func (c *Container) join(l Link) {
	for i, x := range c.Links {
		if x.To == l.To && (l.Waits || x.Via == l.Via) {
			if x.Port == "" && l.Port != "" {
				c.Links[i].Port, c.Links[i].Site = l.Port, l.Site
			}
			return
		}
	}
	c.Links = append(c.Links, l)
}

func site(file string, line int) string { return fmt.Sprintf("%s:%d", file, line) }
