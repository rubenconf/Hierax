package panel

import (
	"strings"
	"testing"
	"time"
)

func TestShow(t *testing.T) {
	l, _, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := New(l, "")
	if _, err := p.Show("api"); err == nil {
		t.Error("there is nothing to show yet")
	}
	p.Analyze("../code/testdata/shop")
	for range 200 {
		p.mu.Lock()
		ready := p.status.Phase == "ready"
		p.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	last := 0
	for asked, want := range map[string]string{"api": "api ", "/orders": "api /orders", "api /orders": "api /orders", "api orders": "api orders", "map": "map ", "Payments": "code Payments", "POST_/orders Payments": "code POST /orders|Payments"} {
		what := strings.Fields(asked)
		for i := range what {
			what[i] = strings.ReplaceAll(what[i], "_", " ")
		}
		if _, err := p.Show(what...); err != nil {
			t.Errorf("%s: %v", asked, err)
			continue
		}
		if s := p.status.Show; s.View+" "+strings.Join(s.Places, "|") != want || s.N <= last {
			t.Errorf("%s: %+v", asked, s)
		}
		last = p.status.Show.N
	}
	for _, bad := range []string{"containers", "nothing", "/nothing"} {
		if _, err := p.Show(bad); err == nil {
			t.Errorf("%s cannot be shown", bad)
		}
	}
	if _, err := p.Highlight("OrderController", ""); err != nil || p.status.Show != nil {
		t.Errorf("what is painted replaces what was shown: %v", err)
	}
	if _, err := p.Simulate([]string{"nobody", "OrderController"}); err == nil || p.trip != nil {
		t.Error("a place that is not on the map cannot be simulated")
	}
	from, to := p.status.Drawing.Flows[0].From, p.status.Drawing.Flows[0].To
	named := map[string]string{}
	for _, n := range p.status.Drawing.Nodes {
		named[n.ID] = n.Name
	}
	if text, err := p.Simulate([]string{named[from], named[to]}); err != nil || !p.status.Painted.Path.Trip || !strings.Contains(text, "nothing was sent") {
		t.Errorf("simulate = %q, %v", text, err)
	}
	p.Show("map")
	if p.trip != nil || p.status.Painted != nil {
		t.Error("showing something else ends the simulation")
	}
	if text, err := p.Tree("Payments"); err != nil || !strings.Contains(text, "Payments") {
		t.Errorf("tree = %q, %v", text, err)
	}
	p.Erase()
}
