package containers

import (
	"slices"
	"strings"
)

var usual = map[string]string{
	"postgres": "5432", "postgresql": "5432", "postgis": "5432", "mysql": "3306", "mariadb": "3306", "percona": "3306", "redis": "6379", "valkey": "6379", "keydb": "6379", "mongo": "27017",
	"memcached": "11211", "rabbitmq": "5672", "kafka": "9092", "elasticsearch": "9200", "opensearch": "9200", "meilisearch": "7700", "clickhouse-server": "8123", "nginx": "80", "httpd": "80",
	"minio": "9000", "mailhog": "1025", "mailpit": "1025", "nats": "4222", "cassandra": "9042", "neo4j": "7687",
}

func (c Container) Listens() (port string, written bool) {
	var all []string
	for _, r := range c.Routes {
		all = append(all, r.Port)
	}
	for _, p := range c.Ports {
		all = append(all, strings.Trim(p.Inside, "?"))
	}
	all = slices.DeleteFunc(all, func(p string) bool { return p == "" })
	slices.Sort(all)
	switch all = slices.Compact(all); len(all) {
	case 1:
		return all[0], true
	case 0:
		name, _, _ := strings.Cut(c.Made()[strings.LastIndexByte(c.Made(), '/')+1:], ":")
		return usual[strings.ToLower(name)], false
	}
	return "", false
}
