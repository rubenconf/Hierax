package containers

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEstimated(t *testing.T) {
	s := Read(fstest.MapFS{"compose.yml": {Data: []byte(`services:
  web:
    image: nginx
    networks: [front, back]
  db:
    image: postgres
    networks:
      back: { ipv4_address: 10.5.0.2 }
  cache:
    image: redis
    networks: [back]
networks:
  front:
  back:
    ipam: { config: [{ subnet: 10.5.0.0/24 }] }
  taken:
    ipam: { config: [{ subnet: 172.18.0.0/16, gateway: 172.18.9.9 }] }
  street: { driver: macvlan }
`)}})
	e := s.Estimated()
	nets := map[string]Network{}
	for _, n := range e.Networks {
		nets[n.Name] = n
	}
	if n := nets["front"]; !n.Guess || n.Ranges[0] != "172.19.0.0/16" || n.Mask != "255.255.0.0" || n.Room != 65534 || n.Gateway != "172.19.0.1" {
		t.Errorf("the next free one = %+v", n)
	}
	if n := nets["back"]; n.Guess || n.Mask != "255.255.255.0" || n.Room != 254 || n.Gateway != "10.5.0.1" {
		t.Errorf("what is written stays = %+v", n)
	}
	if nets["taken"].Gateway != "172.18.9.9" || len(nets["street"].Ranges) != 0 {
		t.Errorf("networks = %+v", nets)
	}
	for name, want := range map[string]string{"web": "≈ 172.19.0.2 ≈ 10.5.0.3", "db": "10.5.0.2", "cache": "≈ 10.5.0.4"} {
		if got := strings.Join(e.find("", name).Addresses(), " "); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	for _, c := range s.Containers {
		for _, f := range c.Fixed {
			if f.Guess {
				t.Error("what was read does not change")
			}
		}
	}
}

func TestEstimatedWithoutRoom(t *testing.T) {
	s := &System{Networks: []Network{{Name: "small", Ranges: []string{"10.0.0.0/30"}}, {Name: "odd", Ranges: []string{"${RANGE}"}}}, Containers: []Container{
		{ID: "a", Networks: []string{"small", "odd"}}, {ID: "b", Networks: []string{"small"}}, {ID: "c", Networks: []string{"small"}},
	}}
	e := s.Estimated()
	if len(e.Containers[0].Fixed) != 1 || len(e.Containers[1].Fixed) != 0 {
		t.Errorf("containers = %+v", e.Containers)
	}
}
