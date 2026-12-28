package drawing

import (
	"context"
	"slices"
	"strings"
	"testing"

	"hierax/internal/code"
)

func clinic(t *testing.T) *Facts {
	t.Helper()
	r, err := code.Analyze(context.Background(), "../code/testdata/clinic")
	if err != nil {
		t.Fatal(err)
	}
	return FromCode(r, "clinic")
}

func TestRequests(t *testing.T) {
	h := clinic(t)
	d := h.Sketch()
	kinds := map[string]string{}
	for _, n := range d.Nodes {
		kinds[n.Name] = n.Kind
	}
	for name, kind := range map[string]string{"web.php": "start", "visits/index": "screen", "Visit": "data", "SharedAgenda": "backend", "NewVisit": "external"} {
		if kinds[name] != kind {
			t.Errorf("%s is %q, not %q", name, kinds[name], kind)
		}
	}
	_, painted, err := h.Paint(d, "POST /visits", "audits")
	if err != nil {
		t.Fatal(err)
	}
	text := painted.Path.AsText(painted)
	if !strings.Contains(text, "1. POST /visits (routes/web.php:6)") || !strings.Contains(text, "audits.insert() (app/Observers/VisitObserver.php:4) [writes the table audits]") {
		t.Errorf("path:\n%s", text)
	}
	if _, painted, err = h.Paint(d, "visits/index", "staff"); err != nil || painted.Path.Steps[1].Function != "POST /visits" {
		t.Errorf("from the screen to the table: %v", err)
	}
	if _, _, err = h.Paint(d, "VisitController.index", "staff"); err == nil {
		t.Error("showing a screen is not doing what the screen can ask for")
	}
	if s := h.AsText(d); !strings.Contains(s, "POST /visits → VisitController@store, writes audits, writes staff, writes visits [no access control found] (routes/web.php:6)") {
		t.Errorf("text:\n%s", s)
	}
	if i := slices.IndexFunc(d.Journeys, func(j Journey) bool { return j.Name == "Remind: dailyAt" }); i < 0 {
		t.Errorf("the scheduled task is missing: %+v", d.Journeys)
	}
}
