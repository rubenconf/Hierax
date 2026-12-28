package calls

import (
	"os"
	"strings"
	"testing"
)

func reads(t *testing.T) *Program {
	t.Helper()
	var as []File
	for _, n := range []string{"clock.cpp", "clock.h"} {
		b, err := os.ReadFile("testdata/" + n)
		if err != nil {
			t.Fatal(err)
		}
		as = append(as, File{Path: "src/" + n, Text: string(b)})
	}
	return Read(as)
}

func callsTo(f *Function) (r []string) {
	for _, l := range f.CallsTo {
		s := l.To.Owner + "." + l.To.Name
		if l.Sometimes {
			s += "?"
		}
		if l.Spawns {
			s += "~"
		}
		if l.SetsUp {
			s += "+"
		}
		r = append(r, s)
	}
	return r
}

func TestRead(t *testing.T) {
	p := reads(t)
	expected := map[string]string{
		"clock.main":        "Window.Window Control.check",
		"Control.save":      "Disk.full Disk.write?",
		"Control.check":     "Control.save",
		"Disk.Disk":         "Disk.thread~",
		"Window.onClick":    "Control.save",
		"Window.Window":     "Window.onClick+",
		"clock.greet":       "Control.check",
		"Control.repeats":   "Control.check",
		"Window.keyPressed": "Control.save",
	}
	for _, f := range p.Functions {
		n := f.Owner + "." + f.Name
		if s, found := expected[n]; found {
			if g := strings.Join(callsTo(f), " "); g != s {
				t.Errorf("%s calls %q, and should call %q", n, g, s)
			}
			delete(expected, n)
		}
	}
	if len(expected) > 0 {
		t.Errorf("not found: %v", expected)
	}
}

func TestRead_triggers(t *testing.T) {
	r := map[string]string{}
	for _, d := range reads(t).Triggers {
		r[d.Kind] = d.Text + "|" + d.F.Site
	}
	for kind, s := range map[string]string{
		"startup": "|src/clock.cpp:31", "click": "Save|src/clock.cpp:27", "repeats": "|src/clock.cpp:15",
		"thread": "|src/clock.cpp:10", "request": "GET /greet|src/clock.cpp:4", "system": "keyPressed|src/clock.cpp:29",
	} {
		if r[kind] != s {
			t.Errorf("%s = %q, and should be %q", kind, r[kind], s)
		}
	}
}

func FuzzRead(f *testing.F) {
	b, _ := os.ReadFile("testdata/clock.cpp")
	f.Add(string(b))
	for _, s := range []string{"class {", "void f() { a.b(", "x = [", "int main() { if (", "struct A : A { void f(); }; void A::f() { f(); }", "template <", "a::", "R\"(", "f(){[](", "a<b", "A a{[]{}};"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { Read([]File{{"a.cpp", s}}) })
}
