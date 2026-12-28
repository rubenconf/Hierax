package code

import (
	"strings"
	"testing"
)

func TestEdges(t *testing.T) {
	text := strings.Repeat("nothing\n", 20) + "auto key_token = \"invented\";\nserver.bind_to_port(host, 8443);\n" + strings.Repeat("nothing\n", 20)
	r := edges([]generalFile{{"src/network.cpp", text}, {"src/other.cpp", "int add(int a) { return a; }"}})
	if len(r) != 1 || r[0].File != "src/network.cpp" || r[0].FirstLine != 19 || len(r[0].Lines) != 7 {
		t.Fatalf("edges = %+v", r)
	}
	if s := strings.Join(r[0].Lines, "\n"); strings.Contains(s, "invented") || !strings.Contains(s, "8443") {
		t.Errorf("the key is masked and the port is not: %s", s)
	}
}

func TestEdges_limit(t *testing.T) {
	r, n := edges([]generalFile{{"a.js", strings.Repeat("fetch('/x');\n", 9000)}}), 0
	for _, f := range r {
		n += len(strings.Join(f.Lines, "\n"))
	}
	if n == 0 || n > byFile {
		t.Errorf("letters = %d", n)
	}
}
