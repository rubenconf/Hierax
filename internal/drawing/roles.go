package drawing

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/containers"
)

type role struct{ name, kind string }

var (
	entrance = role{"Entrance", "start"}

	byImage = []struct {
		image *regexp.Regexp
		role  role
	}{
		{named(`redis|valkey|keydb|memcached`), role{"Cache", "data"}},
		{named(`rabbitmq|kafka|redpanda|nats|activemq|mosquitto`), role{"Queue", "background"}},
		{named(`elasticsearch|opensearch|meilisearch|typesense|solr`), role{"Search", "data"}},
		{named(`minio`), role{"Files", "data"}},
		{named(`mailhog|mailpit|mailcatcher|postfix|maildev`), role{"Mail", "external"}},
		{named(`adminer|phpmyadmin|pgadmin|mongo-express|visualizer|portainer|grafana|prometheus|kibana|jaeger`), role{"Tool", "external"}},
	}
	sendsOn = named(`nginx|openresty|traefik|caddy|haproxy|envoy|kong|httpd|swag`)
	screens = regexp.MustCompile(`(?i)\.(tsx|jsx|vue|svelte)$`)
)

func named(images string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(^|[/_-])(` + images + `)`)
}

func (b *system) roleOf(c containers.Container, answers bool) role {
	calls := slices.ContainsFunc(c.Links, func(l containers.Link) bool { return !l.Waits })
	called := slices.ContainsFunc(b.in.Containers, func(o containers.Container) bool {
		return slices.ContainsFunc(o.Links, func(l containers.Link) bool { return l.To == c.ID && !l.Waits })
	})
	for _, x := range byImage {
		if x.image.MatchString(c.Made()) {
			return x.role
		}
	}
	shows := b.shows(c)
	switch {
	case c.Data:
		return role{"Database", "data"}
	case sendsOn.MatchString(c.Made()) && calls:
		return entrance
	case answers && shows:
		return role{"Frontend and backend", "backend"}
	case answers:
		return role{"Backend", "backend"}
	case shows:
		return role{"Frontend", "screen"}
	case len(c.Files) > 0 && calls && !called && !published(c):
		return role{"Worker", "background"}
	case len(c.Files) > 0:
		return role{"Service", "backend"}
	}
	return role{"Service", "external"}
}

func (b *system) shows(c containers.Container) bool {
	return slices.ContainsFunc(c.Files, func(f string) bool {
		if screens.MatchString(f) {
			return true
		}
		if s := b.facts.structure; s != nil {
			for _, l := range s.Layers {
				if l.ID == "view" && slices.Contains(l.Files, f) {
					return true
				}
			}
		}
		return false
	})
}

func published(c containers.Container) bool {
	return slices.ContainsFunc(c.Ports, func(p containers.Port) bool { return p.Outside != "" })
}

func mainDoors(s *containers.System, roles map[string]role) map[string]bool {
	r := map[string]bool{}
	for _, only := range []func(role) bool{
		func(x role) bool { return x == entrance },
		func(x role) bool {
			return x.kind != "data" && x.name != "Tool" && x.name != "Mail" && x.name != "Queue"
		},
		func(role) bool { return true },
	} {
		for _, c := range s.Containers {
			if published(c) && only(roles[c.ID]) {
				r[c.ID] = true
			}
		}
		if len(r) > 0 {
			break
		}
	}
	return r
}

func (d *Drawing) kinds() {
	is := func(id, what string) bool { return strings.HasPrefix(id, what) }
	for i := range d.Flows {
		f := &d.Flows[i]
		address := func(id string) bool {
			return strings.Contains(id, " address ") || strings.Contains(id, " under ") || strings.HasSuffix(id, " rest")
		}
		switch {
		case f.Kind != "" || f.Wire:
		case is(f.From, "container-") && is(f.To, "container-"):
			f.Kind = "between"
		case is(f.To, "table-"):
			f.Kind = "data"
		case is(f.To, "exit-"):
			f.Kind = "internet"
		case f.From == "outside":
			f.Kind = "enter"
		case address(f.To):
			f.Kind = "request"
		case address(f.From):
			f.Kind = "answer"
		default:
			f.Kind = "code"
		}
	}
}
