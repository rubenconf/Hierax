package drawing

import (
	"strings"
	"testing"

	"hierax/internal/network"
)

func TestReachText(t *testing.T) {
	files := []network.File{{Path: "a.js", Text: "app.listen(3000);\nif (isPrivate(req.ip, remote)) {}\nfetch('https://api.example.com/x');"}}
	r := network.ReadReach(files, network.Read(files, ""))
	text := ReachText(r)
	for _, x := range []string{"from the internet, through the router: no.", "api.example.com [internet]", "https://api.example.com/x (a.js:3)"} {
		if !strings.Contains(text, x) {
			t.Errorf("%q is missing in\n%s", x, text)
		}
	}
}
