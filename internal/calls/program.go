package calls

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

type Trigger struct {
	Kind string
	Text string
	F    *Function
}

type Program struct {
	Functions []*Function
	Triggers  []Trigger
	Sites     map[string]string
	Comments  map[string]string
	Queues    []Queue
}

type File struct{ Path, Text string }

func Read(files []File) *Program {
	l := &reader{namespaces: map[string]bool{}, classes: map[string][]*Class{}, functions: map[string][]*Function{}}
	slices.SortStableFunc(files, func(a, b File) int { return cmp.Compare(header(b), header(a)) })
	tokens := map[string][]token{}
	for _, a := range files {
		l.file = a.Path
		tokens[a.Path] = balance(tokenize(a.Text))
		l.declarations(tokens[a.Path], nil)
	}
	for _, name := range slices.Sorted(maps.Keys(l.classes)) {
		for _, c := range l.classes[name] {
			for _, p := range c.parents {
				if k := l.route(p, c.inside).cls; k != nil && k != c {
					k.inner = append(k.inner, c)
				}
			}
		}
	}
	for _, f := range l.allOf {
		if f.code == nil && f.replaces {
			for _, g := range l.functions[f.Name] {
				g.replaces = g.replaces || g.cls == f.cls
			}
		}
	}
	for _, f := range slices.Clone(l.allOf) {
		if f.code != nil {
			l.traverse(f)
		}
	}
	p := l.program(tokens)
	l.annotate(p, files)
	return p
}

func header(a File) int {
	if strings.HasPrefix(a.Path[strings.LastIndex(a.Path, "."):], ".h") {
		return 1
	}
	return 0
}

func (l *reader) program(tokens map[string][]token) *Program {
	p := &Program{Sites: map[string]string{}}
	for _, f := range l.allOf {
		if f.code == nil {
			continue
		}
		f.Owner = base(f.file)
		if f.cls != nil {
			d := f.cls.owner()
			f.Owner = d.Name
			p.Sites[f.Owner] = d.Site
		} else if p.Sites[f.Owner] == "" {
			p.Sites[f.Owner] = f.file + ":1"
		}
		f.Print = f.print()
		p.Functions = append(p.Functions, f)
	}
	for _, f := range p.Functions {
		switch {
		case f.cls == nil && f.Name == "main":
			p.Triggers = append(p.Triggers, Trigger{"startup", "", f})
		case f.cls != nil && f.Name == "initialise" && slices.Contains(l.boots, f.cls.Name):
			p.Triggers = append(p.Triggers, Trigger{"startup", "", f})
		case f.replaces && f.cls != nil && len(f.CallsTo) > 0 && l.fromOutside(f.cls, f.Name):
			p.Triggers = append(p.Triggers, Trigger{"system", f.Name, f})
		}
	}
	for _, d := range l.triggers {
		if d.Kind == "click" {
			d.Text = caption(tokens[d.F.file], d.Text)
		}
		if len(d.F.CallsTo) > 0 {
			p.Triggers = append(p.Triggers, d)
		}
	}
	for _, d := range p.Triggers {
		d.F.Starts = true
	}
	p.Queues = l.joinQueues()
	return p
}

func (l *reader) fromOutside(c *Class, n string) bool {
	for _, p := range c.parents {
		if _, declared := l.method(l.route(p, c).cls, n, 0); declared != nil {
			return false
		}
	}
	return true
}

func caption(f []token, variable string) string {
	for _, puts := range []string{"setButtonText", "setTitle", "setTooltip"} {
		for i := range f {
			if !is(f, i, variable) || !is(f, i+1, ".") || !is(f, i+2, puts) {
				continue
			}
			for _, t := range f[i+3 : endOf(f, i+3)] {
				if t.cls == text && t.t != "" {
					return t.t
				}
			}
		}
	}
	return strings.Trim(variable, "_")
}

func (f *Function) InClass() bool { return f.cls != nil || f.Method }

func (f *Function) Creates() bool {
	return f.cls != nil && f.Name == f.cls.Name || f.Name == "__construct"
}

func (f *Function) Short() string {
	if strings.Contains(f.Name, " ") {
		return f.Name
	}
	return f.Name + "()"
}

func (f *Function) Title() string {
	if strings.Contains(f.Name, " ") {
		return f.Name
	}
	return f.Owner + "." + f.Short()
}
