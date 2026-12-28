package drawing

import (
	"strings"
	"testing"

	"hierax/internal/code"
	"hierax/internal/structure"
)

func TestOfStructure(t *testing.T) {
	s := &structure.Structure{Style: "MVC", Files: 5, Placed: 4,
		Layers:  []structure.Layer{{ID: "model", Name: "Models", Files: []string{"a/models/A.php"}, Folders: []string{"a/models", "b/models"}}, {ID: "view", Name: "Views", Files: []string{"v.html"}, Folders: []string{"views"}}},
		Links:   []structure.Link{{From: "model", To: "view", Times: 1, Site: "a/models/A.php:3", Against: true}},
		Against: []structure.Break{{From: "a/models/A.php", To: "views/v.html", Site: "a/models/A.php:3"}}}
	h := FromCode(&code.Result{Structure: s}, "x")
	d := h.OfStructure()
	if parts := strings.Join(pieceNamed(t, d, "Models").Parts, ","); parts != "1 file,models/" {
		t.Errorf("parts = %s", parts)
	}
	if len(d.Flows) != 1 || !d.Flows[0].Against || d.Note != "1 of 5 files are in no known layer." {
		t.Errorf("drawing = %+v", d)
	}
	text := h.StructureText()
	for _, want := range []string{"Style: MVC", "Models → Views: 1 use (first in a/models/A.php:3) [against the style]", "A.php uses v.html"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing in:\n%s", want, text)
		}
	}
	if s.Style = ""; !strings.Contains(h.StructureText(), "Style: not clear") {
		t.Error("it has to say that it is not clear")
	}
}
