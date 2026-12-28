package panel

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAddressesAreOnlyOnThePage(t *testing.T) {
	project := t.TempDir()
	os.WriteFile(filepath.Join(project, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n    ports: ['80:80']\n"), 0o600)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	saved := t.TempDir()
	p := New(l, saved)
	p.runDocker = func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "ps" {
			return []byte("shop-web-1|web|shop|" + project), nil
		}
		if args[1] == "ls" {
			return []byte("aa"), nil
		}
		return []byte(`[{"Name":"shop_default","IPAM":{"Config":[{"Subnet":"172.20.0.0/16"}]},"Labels":{"com.docker.compose.network":"default"},"Containers":{"1":{"Name":"shop-web-1","IPv4Address":"172.20.0.3/16"}}}]`), nil
	}
	p.Analyze(project)
	for i := 0; i < 200 && p.phase() != "ready"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	asked := func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.status.Addresses }
	for i := 0; i < 200 && !asked(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !asked() {
		t.Error("a project whose containers are running shows it by itself")
	}
	said, err := p.LookAtDocker(t.Context())
	if err != nil || strings.Contains(said, "172.") || !strings.Contains(said, "1 of 1") {
		t.Fatalf("%q %v", said, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	page, _ := json.Marshal(p.system())
	if !strings.Contains(string(page), "172.20.0.3") || !strings.Contains(string(page), "172.20.0.0/16") {
		t.Error("the page draws the addresses")
	}
	text, _ := p.text(nil)
	if strings.Contains(text.(string), "172.20") {
		t.Error("the text for the chat has no address")
	}
	filepath.WalkDir(saved, func(name string, d os.DirEntry, _ error) error {
		if b, _ := os.ReadFile(name); strings.Contains(string(b), "172.20") {
			t.Errorf("%s keeps an address", name)
		}
		return nil
	})
}

func (p *Panel) phase() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status.Phase
}
