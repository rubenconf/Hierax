package report

import (
	"testing"

	"hierax/internal/hosting"
)

func TestWithPorts(t *testing.T) {
	s := hosting.Scan{Server: "mine", Done: true, Open: []hosting.Open{{Port: 443, Usual: "HTTPS"}, {Port: 22, Is: "SSH"}, {Port: 3399, Is: "MySQL"}, {Port: 6379, Usual: "Redis"}, {Port: 7000}}}
	r := (&Report{Problems: []Problem{{Title: "other", Site: "web, port 80"}}}).WithPorts([]hosting.Scan{s})
	r = r.WithPorts([]hosting.Scan{s})
	if len(r.Problems) != 4 {
		t.Fatalf("%+v", r.Problems)
	}
	for i, want := range []string{"", "low", "high", "medium"} {
		if want != "" && r.Problems[i].Severity != want {
			t.Errorf("%+v", r.Problems[i])
		}
	}
	redis := hosting.Scan{Server: "mine", Done: true, Open: []hosting.Open{{Port: 7001, Is: "Redis", NoPassword: true}}}
	if p := (&Report{}).WithPorts([]hosting.Scan{redis}).Problems; len(p) != 1 || p[0].Severity != "high" || p[0].Title != "Redis on port 7001 of mine asks for no password" {
		t.Errorf("%+v", p)
	}
	s.Private = true
	if r = r.WithPorts([]hosting.Scan{s}); len(r.Problems) != 1 {
		t.Error("in a private network it is not said to be on the internet")
	}
}
