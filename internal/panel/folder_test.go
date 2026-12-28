package panel

import (
	"net"
	"testing"
)

func TestChooseFolder(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p, started := New(l, t.TempDir()), ""
	p.pick = func(start string) (string, error) { started = start; return "chosen", nil }
	project := t.TempDir()
	p.status.Destination = project
	if got, err := p.chooseFolder(); got != "chosen" || err != nil || started != project {
		t.Errorf("it starts where the project is: %q %v %q", got, err, started)
	}
	p.status.Destination = "https://shop.example"
	if p.chooseFolder(); started == "" || started == project || started == "https://shop.example" {
		t.Errorf("with a web, it starts in the folder of the program: %q", started)
	}
}
