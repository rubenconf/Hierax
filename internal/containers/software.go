package containers

import (
	"regexp"
	"strings"
)

type Software struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Written   string `json:"written"`
}

var known = map[string]struct {
	name  string
	parts int
}{
	"postgres": {"postgresql", 3}, "postgresql": {"postgresql", 3}, "pgautoupgrade": {"postgresql", 3}, "nginx": {"nginx", 3}, "redis": {"redis", 3}, "mongo": {"mongodb", 3},
	"mariadb": {"mariadb", 3}, "node": {"node", 3}, "php": {"php", 3}, "python": {"python", 3}, "ruby": {"ruby", 3}, "golang": {"golang", 3}, "java": {"java", 3}, "openjdk": {"java", 3},
	"eclipse-temurin": {"java", 3}, "rabbitmq": {"rabbitmq", 3}, "elasticsearch": {"elasticsearch", 3}, "memcached": {"memcached", 3}, "keycloak": {"keycloak", 3}, "wordpress": {"wordpress", 3},
	"haproxy": {"haproxy", 3}, "grafana": {"grafana", 3}, "tomcat": {"tomcat", 3}, "httpd": {"apache", 3}, "kafka": {"kafka", 3},
}

var tagNumbers = regexp.MustCompile(`^v?(\d+(?:\.\d+)*)(?:-|$)`)

func SoftwareOf(image string) Software {
	image, _, _ = strings.Cut(image, "@")
	name := image[strings.LastIndexByte(image, '/')+1:]
	name, tag, _ := strings.Cut(name, ":")
	s, k := Software{Written: tag}, known[strings.ToLower(name)]
	m := tagNumbers.FindStringSubmatch(tag)
	parts := 0
	if m != nil {
		parts = 1 + strings.Count(m[1], ".")
	}
	if name == "traefik" {
		s.Ecosystem, s.Name, k.parts = "Go", "github.com/traefik/traefik", 3
		if m != nil && m[1][0] != '1' {
			s.Name += "/v" + m[1][:1]
		}
	} else if k.name != "" {
		s.Ecosystem, s.Name = "Bitnami", k.name
	}
	if k.name == "postgresql" && m != nil && len(strings.SplitN(m[1], ".", 2)[0]) > 1 {
		k.parts = 2
	}
	if m != nil && k.parts > 0 && parts >= k.parts {
		s.Version = m[1]
	}
	return s
}
