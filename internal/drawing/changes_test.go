package drawing

import (
	"slices"
	"testing"

	"hierax/internal/calls"
	"hierax/internal/code"
)

func reading(text string) *Facts {
	r := &code.Result{Program: calls.Read([]calls.File{{Path: "a.cpp", Text: text}}), Prints: map[string]uint64{"a.cpp": uint64(len(text))}}
	return FromCode(r, "x")
}

const lamp = `
struct Bulb { void on() { fopen("a"); } void off() { fclose(1); } };
struct Lamp { Bulb bulb_; void press() { bulb_.on(); } };
int main() { Lamp lamp; lamp.press(); }`

func TestSince(t *testing.T) {
	before := reading(lamp)
	for name, x := range map[string]struct {
		code     string
		expected []string
	}{
		"nothing": {lamp, nil},
		"comment": {lamp + "// hello", []string{"changed a.cpp"}},
		"body": {`
struct Bulb { void on() { fopen("b"); } };
struct Timer { void wait() { sleep(1); } };
struct Lamp { Bulb bulb_; Timer timer_; void press() { bulb_.on(); timer_.wait(); } };
int main() { Lamp lamp; lamp.press(); }`, []string{"changed Bulb.on()", "changed Lamp.press()", "new Timer.wait()", "removed Bulb.off()"}},
	} {
		now := reading(x.code)
		cs := now.Since(before)
		var r []string
		for _, c := range cs {
			r = append(r, c.What+" "+c.Name)
		}
		slices.Sort(r)
		if !slices.Equal(r, x.expected) {
			t.Errorf("%s: %q", name, r)
		}
		if name != "body" {
			continue
		}
		d := before.Sketch()
		for i := range d.Nodes {
			d.Nodes[i].Place = &Place{Column: i}
		}
		f := now.Follow(d, before)
		now.Locate(f, cs)
		for _, n := range f.Nodes {
			if was, known := d.Places()[n.ID]; known == (n.ID == "Timer") || known && *n.Place != was {
				t.Errorf("%s is at %v and was at %v", n.ID, n.Place, was)
			}
		}
		if len(f.Nodes) != len(d.Nodes)+1 || !slices.ContainsFunc(cs, func(c Change) bool { return c.Node == "Timer" }) {
			t.Errorf("nodes = %v, changes = %v", f.Nodes, cs)
		}
	}
}
