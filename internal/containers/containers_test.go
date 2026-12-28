package containers

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

const compose = `x-env: &shared
  DB_HOST: db
services:
  web: # the program
    build:
      context: .
      dockerfile: docker/Dockerfile
      target: run
    environment:
      <<: *shared
      POSTGRES_USER: mail
      DATABASE_URL: "postgres://me:invented-secret@db:5432/shop"
    ports:
    - "${PORT:-8080}:80"
    - target: 443
      published: 8443
      host_ip: 127.0.0.1
    volumes: [ "./app.conf:/etc/app.conf", "./.env:/env" ]
    depends_on:
      db: { condition: service_healthy }
      mail:
        condition: service_started
  db:
    image: postgres:${VERSION:-16}
    ports: ["127.0.0.1:5433:5432"]
    command: |
      connects to web:80
  mail: &mail
    image: axllent/mailpit
    env_file: .env
  cache:
    hostname: fast
    image: redis:7
  copy:
    <<: *mail
    env_file: []
    ports: []
`

func TestRead(t *testing.T) {
	s := Read(fstest.MapFS{
		"docker-compose.yml":          {Data: []byte(compose)},
		"docker-compose.override.yml": {Data: []byte("services:\n  mail:\n    ports:\n      - 1025\n")},
		"docker-compose.test.yml":     {Data: []byte("services:\n  other:\n    image: x\n")},
		"docker/Dockerfile":           {Data: []byte("ARG GO=golang:1\nFROM --platform=x ${GO} AS base\nEXPOSE 1\nFROM base AS run\nEXPOSE 80/tcp\nFROM scratch\nEXPOSE 9\n")},
		"app.conf":                    {Data: []byte("# cache at redis://mail\nstore = redis://fast:6379\npath = /srv/db/x\nmailbox = a@mail.org\n")},
		".env":                        {Data: []byte("X=http://cache:1\n")},
	})
	got := []string{}
	for _, c := range s.Containers {
		x := fmt.Sprintf("%s %s %s %v", c.Name, c.Image, c.Built, c.Data)
		for _, p := range c.Ports {
			x += fmt.Sprintf(" [%s>%s %v]", p.Outside, p.Inside, p.Computer)
		}
		for _, l := range c.Links {
			x += fmt.Sprintf(" (%s %s:%s %v)", l.Via, l.To, l.Port, l.Waits)
		}
		got = append(got, x)
	}
	want := `web golang:1 docker/Dockerfile false [>80 false] [8080>80 false] [8443>443 true] (DB_HOST db: false) (DATABASE_URL db:5432 false) (app.conf cache:6379 false) (waits for it to start mail: true)
db postgres:16  true [5433>5432 true]
mail axllent/mailpit  false [?>1025 false]
cache redis:7  true
copy axllent/mailpit  false`
	if g := strings.Join(got, "\n"); g != want {
		t.Errorf("got\n%s\nwant\n%s", g, want)
	}
	if fmt.Sprint(s.Others, s.Hidden) != "[docker-compose.test.yml] [mail]" {
		t.Error("others and hidden:", s.Others, s.Hidden)
	}
	if strings.Contains(fmt.Sprintf("%+v", s), "invented-secret") {
		t.Error("a value has been kept")
	}
}

func TestOnlyDockerfile(t *testing.T) {
	s := Read(fstest.MapFS{"Dockerfile": {Data: []byte("FROM alpine:3\nEXPOSE 22 3000\n")}})
	if s == nil || s.Containers[0].Image != "alpine:3" || len(s.Containers[0].Ports) != 2 || s.Containers[0].Ports[1].Outside != "" {
		t.Errorf("%+v", s)
	}
	s = Read(fstest.MapFS{"api/Dockerfile": {Data: []byte("FROM alpine:3\n")}})
	if len(s.Runs("api/src/main.rs")) != 1 || len(s.Runs("page/app.js")) != 0 {
		t.Error("a Dockerfile holds the code of its folder, and not the one next to it")
	}
	if Read(fstest.MapFS{"main.go": {}}) != nil {
		t.Error("there is no Docker here")
	}
}

func TestHalfWritten(t *testing.T) {
	for i := range compose {
		Read(fstest.MapFS{"compose.yml": {Data: []byte(compose[:i])}})
	}
}

func TestDatabaseWithItsOwnDockerfile(t *testing.T) {
	s := Read(fstest.MapFS{
		"compose.yml":   {Data: []byte("services:\n  store:\n    build: ./db\n    image: shop_db\n  web:\n    build: ./web\n")},
		"db/Dockerfile": {Data: []byte("FROM postgres:16 AS base\nFROM base\nCOPY init.sql /docker-entrypoint-initdb.d/\n")}, "web/Dockerfile": {Data: []byte("FROM node:22\n")},
	})
	if a, b := s.Containers[0], s.Containers[1]; !a.Data || a.Image != "postgres:16" || b.Data {
		t.Errorf("store = %+v, web = %+v", a, b)
	}
}
