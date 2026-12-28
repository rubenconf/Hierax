package code

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"hierax/internal/calls"
)

func tree(f *calls.Function, deep int, b *strings.Builder) {
	for _, l := range f.CallsTo {
		marks := ""
		for _, m := range []struct {
			on   bool
			sign string
		}{{l.Sometimes, "?"}, {l.Spawns, "~"}, {l.Unsure, "!"}} {
			if m.on {
				marks += m.sign
			}
		}
		table := ""
		if l.To.Table != "" {
			table = " → " + l.To.Table
		}
		fmt.Fprintf(b, "%s%s%s%s %s\n", strings.Repeat("  ", deep), l.To.Title(), marks, table, l.Site)
		if !l.Asks && deep < 6 {
			tree(l.To, deep+1, b)
		}
	}
}

func TestRequestStepByStep(t *testing.T) {
	r, err := Analyze(context.Background(), "testdata/clinic")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, d := range r.Program.Triggers {
		fmt.Fprintf(&b, "%s %s\n", d.Kind, d.Text)
		tree(d.F, 1, &b)
	}
	c := "app/Http/Controllers/VisitController.php"
	expected := `request GET /visits
  VisitController.index() routes/web.php:5
    visits/index.show() ` + c + `:9
      POST /visits resources/views/visits/index.blade.php:1
    Visit.get() → visits ` + c + `:9
request POST /visits
  ClinicIsOpen.handle() routes/web.php:6
  VisitRequest.rules() ` + c + `:10
  VisitController.store() routes/web.php:6
    SharedAgenda.book() ` + c + `:11
      Visit.create() → visits app/Services/SharedAgenda.php:8
        VisitObserver.created() app/Observers/VisitObserver.php:4
          audits.insert() → audits app/Observers/VisitObserver.php:4
      TellTheDoctor.handle()~ app/Services/SharedAgenda.php:9
        NewVisit.send() app/Listeners/TellTheDoctor.php:7
      calendar.example.org.post() app/Services/SharedAgenda.php:10
    Doctor.update()? → staff ` + c + `:13
command visits:remind
  Visit.get() → visits app/Console/Commands/Remind.php:6
  Visit.save() → visits app/Console/Commands/Remind.php:6
    VisitObserver.created()? app/Observers/VisitObserver.php:4
      audits.insert() → audits app/Observers/VisitObserver.php:4
repeats dailyAt
  Visit.get() → visits app/Console/Commands/Remind.php:6
  Visit.save() → visits app/Console/Commands/Remind.php:6
    VisitObserver.created()? app/Observers/VisitObserver.php:4
      audits.insert() → audits app/Observers/VisitObserver.php:4
`
	if b.String() != expected {
		t.Errorf("got\n%s\nwant\n%s", b.String(), expected)
	}
	for _, x := range r.Routes {
		if x.Method == "GET" && x.View != "resources/views/visits/index.blade.php" {
			t.Errorf("view = %q", x.View)
		}
	}
}
