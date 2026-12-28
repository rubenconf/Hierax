package drawing

import (
	"maps"
	"slices"
	"testing"
)

func TestWhatEachContainerIsFor(t *testing.T) {
	d := systemOf(t, map[string]string{
		"compose.yml": `services:
  proxy:
    image: nginx:1
    ports: ["443:443"]
    volumes: ["./site.conf:/etc/nginx/conf.d/site.conf"]
  api:
    build: ./api
    ports: ["8080:8080"]
    environment:
      DB_HOST: db
  jobs:
    build: ./jobs
    environment:
      REDIS_HOST: cache
  db:
    image: postgres:16
    ports: ["5432:5432"]
  cache:
    image: redis:7
  panel:
    image: adminer
`,
		"site.conf":                    "server {\n  server_name shop.test;\n  location / { proxy_pass http://api:8080; }\n}\n",
		"jobs/run.py":                  "a = 1\n",
		"api/pom.xml":                  "<project/>",
		"api/src/OrderController.java": shopCode["api/src/OrderController.java"],
		"api/src/OrderRepository.java": shopCode["api/src/OrderRepository.java"],
	})
	is, in := map[string]string{}, map[string]string{}
	for _, n := range d.Nodes {
		if n.Shape == "door" {
			is[n.Name] = n.What
		}
	}
	for _, f := range d.Flows {
		if f.From == "outside" {
			in[f.To] = f.Kind + " " + f.Carries
		}
		if f.Kind == "" && !f.Wire {
			t.Errorf("%s > %s has no kind", f.From, f.To)
		}
	}
	if want := map[string]string{"proxy": "Entrance", "api": "Backend", "jobs": "Worker", "db": "Database", "cache": "Cache", "panel": "Tool"}; !maps.Equal(is, want) {
		t.Errorf("roles = %v", is)
	}
	if want := map[string]string{"container-proxy": "enter shop.test", "container-api": "side port 8080", "container-db": "side port 5432"}; !maps.Equal(in, want) {
		t.Errorf("people come in by the entrance, and the other open ports are said apart: %v", in)
	}
	if !slices.ContainsFunc(d.Flows, func(f Flow) bool {
		return f.From == "container-proxy" && f.To == "container-api" && f.Kind == "between"
	}) {
		t.Error("the entrance sends on to the api")
	}
}
