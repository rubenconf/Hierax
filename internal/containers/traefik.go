package containers

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/yaml"
)

type Route struct {
	Name   string   `json:"name"`
	Where  string   `json:"where"`
	Enter  string   `json:"enter"`
	Port   string   `json:"port"`
	Before []string `json:"before"`
	Site   string   `json:"site"`
	Own    bool     `json:"own"`
}

var (
	isNginx   = regexp.MustCompile(`(?i)(^|[/-])(nginx|openresty)`)
	nameIs    = regexp.MustCompile(`^\s*server_name\s+([^;$]+);`)
	isTraefik = regexp.MustCompile(`(?i)(^|/)traefik(:|@|$)`)
	ofRouter  = regexp.MustCompile(`(?i)^traefik\.(?:http|tcp|udp)\.routers\.([^.]+)\.(rule|entrypoints|middlewares)$`)
	ofPort    = regexp.MustCompile(`(?i)^traefik\.(?:http|tcp|udp)\.services\.[^.]+\.loadbalancer\.server\.port$`)
	inRule    = regexp.MustCompile(`(!?)(Host|HostSNI|HostRegexp|Path|PathPrefix)\(([^()]*)\)`)
)

func (c *Container) serves(line, where string) {
	m := nameIs.FindStringSubmatch(line)
	if m == nil || !isNginx.MatchString(c.Made()) {
		return
	}
	for _, n := range strings.Fields(m[1]) {
		if n != "_" && n != "localhost" && !slices.ContainsFunc(c.Routes, func(r Route) bool { return r.Where == n }) {
			c.Routes = append(c.Routes, Route{Name: n, Where: n, Before: []string{}, Site: where, Own: true})
		}
	}
}

func (c *Container) labels(e *yaml.Entry, file string) {
	port, off := "", false
	for _, l := range e.At("labels").Inside {
		name, value := l.Key, l.Value
		if name == "" {
			name, value, _ = strings.Cut(l.Value, "=")
		}
		name, value = strings.TrimSpace(name), strings.TrimSpace(plainValue(value))
		if strings.EqualFold(name, "traefik.enable") {
			off = value == "false"
		}
		if ofPort.MatchString(name) {
			port = value
		}
		if m := ofRouter.FindStringSubmatch(name); m != nil {
			r := c.route(m[1])
			switch strings.ToLower(m[2]) {
			case "rule":
				r.Where, r.Site = whereOf(value), site(file, l.Line)
			case "entrypoints":
				r.Enter = value
			case "middlewares":
				r.Before = strings.FieldsFunc(value, func(x rune) bool { return x == ',' || x == ' ' })
			}
		}
	}
	kept := []Route{}
	for _, r := range c.Routes {
		if r.Site != "" && !off {
			if port != "" {
				r.Port = port
			}
			kept = append(kept, r)
		}
	}
	c.Routes = kept
}

func (c *Container) route(name string) *Route {
	for i := range c.Routes {
		if c.Routes[i].Name == name {
			return &c.Routes[i]
		}
	}
	c.Routes = append(c.Routes, Route{Name: name, Before: []string{}})
	return &c.Routes[len(c.Routes)-1]
}

func whereOf(rule string) string {
	var hosts, paths []string
	for _, m := range inRule.FindAllStringSubmatch(rule, -1) {
		text := strings.Join(strings.Fields(strings.NewReplacer("`", "", `"`, "", "'", "").Replace(m[3])), " ")
		switch {
		case m[1] == "!":
			paths = append(paths, " except "+text)
		case strings.HasPrefix(m[2], "Host"):
			hosts = append(hosts, text)
		default:
			paths = append(paths, text)
		}
	}
	if len(hosts)+len(paths) == 0 {
		return "a rule that is not read"
	}
	return strings.Join(hosts, ", ") + strings.Join(paths, ", ")
}

func (s *System) enter() {
	for i := range s.Containers {
		if !isTraefik.MatchString(s.Containers[i].Image) {
			continue
		}
		for j, c := range s.Containers {
			for _, r := range c.Routes {
				if i != j && !r.Own {
					apart := s.Containers[i].Mode != "host" && !s.meet(s.Containers[i], c)
					s.Containers[i].join(Link{To: c.ID, Via: r.Where, Port: r.Port, Apart: apart, Site: r.Site})
				}
			}
		}
	}
}
