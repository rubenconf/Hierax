package containers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

const inspected = `[
 {"Name":"shop_default","IPAM":{"Config":[{"Subnet":"172.20.0.0/16","Gateway":"172.20.0.1"}]},"Labels":{"com.docker.compose.network":"default"},
  "Containers":{"1":{"Name":"shop-web-1","IPv4Address":"172.20.0.3/16"},"2":{"Name":"shop-db-1","IPv4Address":"172.20.0.2/16"}}},
 {"Name":"other_default","IPAM":{"Config":[{"Subnet":"172.21.0.0/16"}]},"Labels":{"com.docker.compose.network":"default"},
  "Containers":{"3":{"Name":"other-web-1","IPv4Address":"172.21.0.9/16"}}}]`

func pretended(ctx context.Context, args ...string) ([]byte, error) {
	switch args[0] + " " + args[1] {
	case "ps --no-trunc":
		return []byte("shop-web-1|web|shop|C:\\work\\shop\nshop-db-1|db|shop|/mnt/c/work/shop\nother-web-1|web|other|C:\\work\\other\n"), nil
	case "network ls":
		return []byte("aa\nbb\n"), nil
	case "network inspect":
		return []byte(inspected), nil
	}
	return nil, errors.New("only what lists is asked")
}

func TestRunning(t *testing.T) {
	s := Read(fstest.MapFS{"compose.yml": {Data: []byte("services:\n  web:\n    image: nginx\n  db:\n    image: postgres\n")}})
	l, err := LookAtDocker(t.Context(), pretended)
	if err != nil {
		t.Fatal(err)
	}
	now, err := s.Running(l, `c:\work\shop`)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"web": "172.20.0.3", "db": "172.20.0.2"} {
		if got := strings.Join(now.find("", name).Addresses(), " "); got != want {
			t.Errorf("%s = %q", name, got)
		}
		if len(s.find("", name).Fixed) != 0 {
			t.Error("what the files say does not change")
		}
	}
	if n := now.Networks[0]; n.Gateway != "172.20.0.1" || n.Ranges[0] != "172.20.0.0/16" {
		t.Errorf("network = %+v", n)
	}
	if _, err := s.Running(l, `c:\work\none`); err != errNotRunning {
		t.Errorf("another project = %v", err)
	}
}
