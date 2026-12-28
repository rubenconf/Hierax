package containers

import "testing"

func TestListens(t *testing.T) {
	for _, x := range []struct {
		c       Container
		port    string
		written bool
	}{
		{Container{Image: "postgres:16"}, "5432", false},
		{Container{Image: "x/api", Ports: []Port{{Outside: "80", Inside: "8080"}, {Inside: "8080"}}}, "8080", true},
		{Container{Image: "x/api", Ports: []Port{{Inside: "8080"}, {Inside: "5005"}}}, "", false},
		{Container{Image: "x/api"}, "", false},
	} {
		if port, written := x.c.Listens(); port != x.port || written != x.written {
			t.Errorf("%s listens on %q, %v", x.c.Image, port, written)
		}
	}
}
