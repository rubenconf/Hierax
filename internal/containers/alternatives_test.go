package containers

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestTheFileToDeploy(t *testing.T) {
	s := Read(fstest.MapFS{
		"docker-compose.yml":      {Data: []byte("services:\n  proxy:\n    build: ./proxy\n  app:\n    build: ./app\n    ports: ['8080:8080']\n  db:\n    build: ./db\n")},
		"docker-compose.prod.yml": {Data: []byte("services:\n  app:\n    restart: always\n")},
		"docker-stack.yml":        {Data: []byte("services:\n  proxy:\n    image: me/proxy\n    ports: ['443:443']\n  app:\n    image: me/app\n  db:\n    image: me/db\n")},
		"proxy/Dockerfile":        {Data: []byte("FROM nginx:alpine\n")},
		"proxy/nginx.conf":        {Data: []byte("server {\n  server_name shop.test _;\n  location / { proxy_pass http://app:8080; }\n}\n")},
		"app/Dockerfile":          {Data: []byte("FROM node:22\n")},
		"app/server.js":           {Data: []byte("const a = 1\n")},
		"db/Dockerfile":           {Data: []byte("FROM postgres:16\n")},
	})
	if f := s.Files(); !slices.Equal(f, []string{"docker-compose.yml", "docker-stack.yml"}) {
		t.Fatalf("files = %v", f)
	}
	if s.Pick("other.yml") != s {
		t.Error("without one with that name, the main one")
	}
	d := s.Pick("docker-stack.yml")
	proxy, app, db := d.Containers[0], d.Containers[1], d.Containers[2]
	if len(proxy.Links) != 1 || proxy.Links[0].To != "app" || proxy.Links[0].Site != "proxy/nginx.conf:3" || len(proxy.Routes) != 1 || proxy.Routes[0].Where != "shop.test" {
		t.Errorf("proxy = %+v", proxy)
	}
	if len(app.Ports) != 0 || !slices.Equal(app.Files, []string{"app/server.js"}) || !db.Data || db.Made() != "postgres:16" || len(d.Borrowed) != 3 {
		t.Errorf("app = %+v, db = %+v, borrowed = %v", app, db, d.Borrowed)
	}
}
