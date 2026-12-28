package interpret

import (
	"strings"
	"testing"
)

func TestPrepare(t *testing.T) {
	files := map[string]string{
		"conf.kt": "import io.ktor.server\nval PORT = 8080\nval oldPort = 9090\nval table = Table(\"notes\")\nval db = File(\"/var/x.db\")\n",
		"main.kt": "import x.PORT\nfun main() {\n  embeddedServer(Netty, port = PORT)\n  // PORT = 1\n}\n",
	}
	parts := Split(map[string]string{"conf.kt": files["conf.kt"]})
	Prepare(parts, files, Known{Settled: map[string]bool{"table conf.kt:4": true}, About: func(string, int) string { return "In start()" }})
	asked := []string{}
	for i, c := range parts[0].candidates() {
		asked = append(asked, c.question(i+1, parts[0].hints[c.line]))
	}
	got := strings.Join(asked, "")
	if len(asked) != 2 || !strings.Contains(got, "PORT is used in: main.kt:3 embeddedServer(Netty, port = PORT)") || !strings.Contains(got, "In start()") {
		t.Errorf("what is known or nobody uses is not asked, and the rest says where it ends up:\n%s", got)
	}
	if strings.Contains(got, "main.kt:1") || strings.Contains(got, "main.kt:4") {
		t.Error("an import or a comment is not a use:", got)
	}
}
