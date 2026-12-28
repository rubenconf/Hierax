package containers

import (
	"testing"
	"testing/fstest"
)

func TestTheFileThatSharesMore(t *testing.T) {
	s := Read(fstest.MapFS{
		"docker/docker-compose.a.yml": {Data: []byte("services:\n  mail:\n    image: mail\n")},
		"docker/docker-compose.b.yml": {Data: []byte("services:\n  web:\n    image: shop\n  db:\n    image: postgres\n")},
		"docker/docker-compose.c.yml": {Data: []byte("services:\n  web:\n    image: shop\n  db:\n    image: mariadb\n")},
	})
	if s == nil || s.File != "docker/docker-compose.b.yml" {
		t.Fatalf("%+v", s)
	}
}
