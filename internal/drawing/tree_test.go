package drawing

import (
	"fmt"
	"strings"
	"testing"
)

func smallTree(more int) *Facts {
	h := newFacts()
	h.name = "x"
	h.program = &program{classes: map[string]string{"C1": "Disk", "C2": "Net"}, sites: map[string]string{"Disk": "src/io/disk.h:3", "Net": "src/net/net.h:1", "Old": "src/net/old.h:1"}}
	h.prints = map[string]fnPrint{"Disk.write()": {1, "src/io/disk.cpp:9", "Disk"}, "Disk.read()": {1, "src/io/disk.cpp:5", "Disk"}, "Net.send()": {1, "src/net/net.cpp:2", "Net"}, "Old.go()": {1, "src/net/old.cpp:2", "Old"}}
	for i := range more {
		c := fmt.Sprintf("K%d", i)
		h.program.sites[c] = fmt.Sprintf("lib/a%d/b/%s.h:1", i%5, c)
		h.prints[c+".x()"] = fnPrint{1, "", c}
	}
	return h
}

func TestTree(t *testing.T) {
	h := smallTree(0)
	for place, want := range map[string]string{
		"":          "x: 3 classes\nsrc/io/  (1 class)\n  disk.h: Disk (2)\nsrc/net/  (2 classes)\n  net.h: Net (1)\n  old.h: Old (1)*\n* nothing that sets it in motion was found: it is not on the map\n",
		"net/":      "net/: 2 classes\nsrc/net/  (2 classes)\n  net.h: Net (1)\n  old.h: Old (1)*\n* nothing that sets it in motion was found: it is not on the map\n",
		`src\io`:    "Disk  src/io/disk.h:3\n  read()  src/io/disk.cpp:5\n  write()  src/io/disk.cpp:9\n",
		"disk":      "Disk  src/io/disk.h:3\n  read()  src/io/disk.cpp:5\n  write()  src/io/disk.cpp:9\n",
		"src/old.h": "",
	} {
		if g, err := h.Tree(place); g != want || (err != nil) != (want == "") {
			t.Errorf("%q:\n%s%v", place, g, err)
		}
	}
	if _, err := h.Tree("dis"); err == nil || !strings.Contains(err.Error(), "Similar: Disk") {
		t.Errorf("err = %v", err)
	}
	if g, _ := smallTree(300).Tree(""); !strings.Contains(g, "lib/a0/b/  (60 classes)\n") || !strings.Contains(g, "ask for one of the folders") || strings.Contains(g, "K1") {
		t.Errorf("a long one is not opened:\n%s", g)
	}
	if _, err := h.Select("Old"); err == nil || !strings.Contains(err.Error(), "not on the map") {
		t.Errorf("err = %v", err)
	}
}
