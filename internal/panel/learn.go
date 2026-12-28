package panel

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"hierax/internal/code"
	"hierax/internal/drawing"
	"hierax/internal/forms"
	"hierax/internal/report"
)

const (
	filesTold    = 20
	unclearTold  = 3
	suspectsTold = 6
	portsTold    = 12
)

func (p *Panel) Learn(kind, site string, says []string, covers string) (string, error) {
	p.mu.Lock()
	source, turn, known := p.source, p.turn, p.forms
	p.mu.Unlock()
	if source == nil {
		return "", errors.New("only for projects: here a web was opened from outside, or there is no map yet")
	}
	file, _ := forms.Split(site)
	example, err := source.Part(file)
	if err != nil {
		return "", err
	}
	files := source.Sources(func(ext string) bool { return ext == path.Ext(example.File) })
	learnt, err := forms.Learn(files, known, kind, site, says, covers)
	if err != nil {
		return "", err
	}
	return p.taught(turn, source, learnt)
}

func (p *Panel) Unlearn(what string) (string, error) {
	p.mu.Lock()
	source, turn, known := p.source, p.turn, p.forms
	p.mu.Unlock()
	left := slices.DeleteFunc(slices.Clone(known), func(f forms.Form) bool {
		return f.Word != "" && f.Word == what || f.Covers == what || f.Example == what
	})
	if len(left) == len(known) && source.Has(what) {
		left = forms.Leaving(known, strings.Trim(what, "/"))
	} else if len(left) == len(known) {
		return "", fmt.Errorf("%q was not learnt. What is known: %s", what, learntText(known))
	}
	return p.taught(turn, source, left)
}

func (p *Panel) taught(turn int, source *code.Result, learnt []forms.Form) (string, error) {
	found := forms.Apply(source.SourcesOf(learnt), learnt)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn != turn || p.source != source || p.status.Drawing == nil {
		return "", errors.New("the project has changed meanwhile: repeat it")
	}
	before := len(source.Routes)
	source.Apply(found)
	p.forms = learnt
	h, e := drawing.FromCode(source, filepath.Base(p.status.Destination)), &p.status
	if e.Drawing.Author == "" {
		e.Drawing, e.Painted, p.facts = h.Follow(e.Drawing, p.last), nil, h
	}
	e.Report = report.FromCode(source).WithPorts(e.Scans)
	p.base, p.last = h, h
	e.Changes, e.Effects, e.Since = nil, nil, "the chat completed the map"
	e.offer(p)
	p.remember()
	e.Reading++
	e.Version++
	return tellFound(found, learnt, before, len(source.Routes)), nil
}

func tellFound(found forms.Found, learnt []forms.Form, before, now int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Learnt: %s\nThe map had %d requests and now it has %d. %d are written in these ways:\n", learntText(learnt), before, now, len(found.Routes))
	var files []string
	first, times := map[string]forms.Route{}, map[string]int{}
	for _, r := range found.Routes {
		f, _ := forms.Split(r.Site)
		if times[f]++; times[f] == 1 {
			files, first[f] = append(files, f), r
		}
	}
	for _, f := range files[:min(len(files), filesTold)] {
		fmt.Fprintf(&b, "- %s: %d, as %s %s (line %d)\n", f, times[f], first[f].Method, first[f].Path, first[f].First)
	}
	if n := len(files) - filesTold; n > 0 {
		fmt.Fprintf(&b, "- and %d files more\n", n)
	}
	if n := len(found.Unclear); n > 0 {
		fmt.Fprintf(&b, "%d more are left out, because their address is not written as text: %s\n", n, strings.Join(found.Unclear[:min(n, unclearTold)], ", "))
	}
	b.WriteString("Check that each file begins as it should. If something goes before its addresses, teach it with \"group\" or \"under\".\n")
	return b.String()
}

func learntText(learnt []forms.Form) string {
	var r []string
	for _, f := range learnt {
		if f.Kind == forms.Leave {
			r = append(r, f.Covers+" is left out")
		} else if f.Kind == forms.Under || f.Kind == forms.Value {
			r = append(r, f.Covers+" is under "+f.Prefix)
		} else if f.Kind == forms.Instead {
			r = append(r, f.Key+" replaces the folder ("+strings.TrimPrefix(f.Ext, ".")+")")
		} else {
			r = append(r, f.Kind+" "+f.Word+" ("+strings.TrimPrefix(f.Ext, ".")+")")
		}
	}
	if len(r) == 0 {
		return "nothing"
	}
	return strings.Join(r, ", ")
}

func (p *Panel) Suspects() string {
	p.mu.Lock()
	source := p.source
	p.mu.Unlock()
	if source == nil {
		return ""
	}
	var b strings.Builder
	ports := source.PortsWritten()
	if len(ports) > 0 {
		b.WriteString("PORTS WRITTEN IN THE CODE that are not on the map. If the program opens one, note it: note \"<address>\" port <number> <file:line>\n")
	}
	for _, x := range ports[:min(len(ports), portsTold)] {
		fmt.Fprintf(&b, "- %s, as in %s: %s\n", x.Port, x.Site, x.Line[:min(len(x.Line), 160)])
	}
	list := source.Suspects()
	if len(list) == 0 {
		return b.String()
	}
	b.WriteString("WORDS THAT TAKE AN ADDRESS and are not on the map. If one declares requests, teach it with \"learn\"; if it only asks for them, leave it\n")
	for _, x := range list[:min(len(list), suspectsTold)] {
		fmt.Fprintf(&b, "- %s, %d times, as in %s: %s\n", x.Word, x.Times, x.Site, x.Line[:min(len(x.Line), 160)])
	}
	return b.String()
}
