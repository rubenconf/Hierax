package containers

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

const guarded = `include: [more/extra.yml]
services:
  front:
    image: nginx
    ports: ["80:80", "192.0.2.7:81:81"]
    networks: [a]
    user: "1000:1000"
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true", "seccomp=unconfined"]
  api:
    image: x
    networks: { a: , b: { ipv4_address: 10.1.0.5 } }
    environment: { API_KEY: invented-key, OTHER_TOKEN: "${T}", PASS_FILE: /x, DB_PASSWORD_FILE: /run/x, URL: "db://me:invented-pass@db/x" }
    secrets: [signing]
    volumes:
      - "${DATA:?say where}:/data"
      - files:/files
      - type: bind
        source: ./conf
        target: /conf
        read_only: true
      - /anonymous
  db:
    image: postgres
    networks: [b]
    cap_add: [SYS_ADMIN]
    devices: ["/dev/kvm:/dev/kvm"]
    pid: host
    volumes: ["files:/f:z,ro", "/etc:/e", "/var/run/docker.sock:/s:ro", 'C:\data:/win']
  alone:
    image: y
    networks: [shut]
  alone2:
    image: y
    networks: [shut]
  all:
    image: z
    network_mode: host
    tmpfs: /tmp
networks:
  a: { ipam: { config: [ { subnet: 10.1.0.0/16 } ] } }
  b: { internal: true, ipam: { config: [ { subnet: 10.1.0.0/24 } ] } }
  shut: { driver_opts: { com.docker.network.bridge.enable_icc: "false" } }
  lan: { driver: macvlan }
volumes:
  files: { external: true, name: shared }
`

func TestAccess(t *testing.T) {
	s := Read(fstest.MapFS{"compose.yml": {Data: []byte(guarded)}, "more/extra.yml": {Data: []byte("services:\n  extra:\n    image: e\n    network_mode: none\n    volumes: [ '.:/here' ]\n")}})
	texts := func(all []Note) string {
		var r []string
		for _, n := range all {
			r = append(r, n.Text)
		}
		return strings.Join(r, "; ")
	}
	for name, want := range map[string][5]string{
		"front": {"without seccomp", "gives up the permission ALL; its own disk is read only; cannot gain permissions", "", "", "[api] yes [front]"},
		"api":   {"", "", "secret signing; API_KEY, with its value written in the file; URL, with its value written in the file", "folder ${DATA} /data false, volume shared /files false, project conf /conf true, unnamed  /anonymous false", "[front db] yes [front api]"},
		"db": {`extra permission SYS_ADMIN; uses the device /dev/kvm; sees the processes of the computer; writes in /etc of the computer; can talk to Docker`, "", "",
			`volume shared /f true, folder /etc /e false, folder /var/run/docker.sock /s true, folder C:\data /win false`, "[api] no [front api db]"},
		"alone": {"", "", "", "", "[] yes []"},
		"all":   {"uses the network of the computer", "", "", "memory  /tmp false", "[extra front api db alone alone2] yes []"},
		"extra": {"", "", "", "project more /here false", "[] no []"},
	} {
		c := s.find("", name)
		if c == nil {
			t.Errorf("there is no %s", name)
			continue
		}
		var mounts []string
		for _, m := range c.Mounts {
			mounts = append(mounts, fmt.Sprint(m.Kind, " ", m.From, " ", m.To, " ", m.ReadOnly))
		}
		got := [5]string{texts(c.Powers), texts(c.Limits), texts(c.Keys), strings.Join(mounts, ", "), fmt.Sprint(c.Reach.Containers, " ", c.Reach.Internet, " ", c.Reach.Path)}
		if got != want && !(name == "db" && sameParts(got[0], want[0]) && got[3] == want[3] && got[4] == want[4]) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	if s.find("", "front").User != "1000:1000" || s.find("", "api").Fixed[0].Address != "10.1.0.5" {
		t.Error("the user or the fixed address are missing")
	}
	if p := s.find("", "front").Ports; p[0].One || !p[1].One {
		t.Errorf("ports = %+v", p)
	}
	if o := s.Overlap(); len(o) != 1 || o[0] != [2]string{"a", "b"} {
		t.Error("overlap:", o)
	}
	if !s.Networks[3].Physical {
		t.Error("macvlan is on the network of the computer")
	}
	if len(s.Stores) != 7 {
		t.Errorf("stores = %+v", s.Stores)
	}
	for _, x := range s.Stores {
		if x.Name == "shared" && (!x.External || len(x.Users) != 2) {
			t.Errorf("%+v", x)
		}
	}
	if x := fmt.Sprintf("%+v", s.Containers); strings.Contains(x, "invented-") {
		t.Error("a value has been kept")
	}
	if in := (&System{Stores: []Store{{Kind: "folder", Name: "/srv/x"}, {Kind: "folder", Name: "/srvx"}, {Kind: "volume", Name: "x"}}}).Inside(Store{Kind: "folder", Name: "/srv"}); fmt.Sprint(in) != "[/srv/x]" {
		t.Error("inside:", in)
	}
}

func sameParts(a, b string) bool {
	for _, x := range strings.Split(b, "; ") {
		if !strings.Contains(a, x) {
			return false
		}
	}
	return len(a) == len(b)
}
