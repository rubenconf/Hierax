package panel

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/code"
	"hierax/internal/drawing"
	"hierax/internal/interpret"
)

const (
	reviewedAtOnce = 6
	linesOfHandler = 30
	linesRead      = 160
	foundAtOnce    = 40
)

func (p *Panel) found() []interpret.Finding {
	if p.status.Unread == nil {
		return nil
	}
	return p.status.Unread.Found
}

func (p *Panel) read() *drawing.Facts { return p.last.With(p.found()) }

func (p *Panel) Review() (string, error) {
	p.mu.Lock()
	first := !p.told
	p.mu.Unlock()
	suspects := ""
	if first {
		suspects = p.Suspects()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		return "", errNoMap
	}
	if p.source == nil {
		return "", errors.New("only for projects: here a web was opened from outside")
	}
	var b strings.Builder
	if !p.told {
		p.told = true
		b.WriteString(p.sinceLastTime() + p.doubts() + suspects)
	}
	left := p.toReview()
	for _, q := range left[:min(reviewedAtOnce, len(left))] {
		p.reviewed[q.Text] = true
		fmt.Fprintf(&b, "\n%s (%s): no access control was found\n%s", q.Text, q.Site, p.handlerOf(q))
	}
	if n := len(left) - reviewedAtOnce; n > 0 {
		fmt.Fprintf(&b, "\n%d requests left after these.\n", n)
	} else {
		b.WriteString("\nNo request is left to review.\n")
	}
	p.remember()
	return b.String(), nil
}

func (p *Panel) doubts() string {
	var b strings.Builder
	requests := p.read().Requests()
	fmt.Fprintf(&b, "WHAT TO CHECK before trusting the map. It has %d requests, and %d tables declared in the code\n", len(requests), len(p.data))
	if len(requests) == 0 {
		b.WriteString("- No request was found. If this program answers any, look for where with \"find\" and teach how they are declared with \"learn\"\n")
	}
	if p.status.Report != nil {
		for _, n := range p.status.Report.Notices {
			b.WriteString("- " + n + "\n")
		}
	}
	if p.server != nil {
		for _, f := range p.server.Unread {
			fmt.Fprintf(&b, "- %s was not read\n", f)
		}
	}
	return b.String()
}

func (p *Panel) toReview() []drawing.Request {
	left := slices.DeleteFunc(slices.Clone(p.read().Requests()), func(q drawing.Request) bool {
		return p.reviewed[q.Text] || len(q.Access) > 0 || q.Open != "" || q.Page
	})
	rank := []string{"DELETE", "PUT", "PATCH", "POST", "ANY"}
	slices.SortStableFunc(left, func(a, b drawing.Request) int {
		return order(rank, a.Method) - order(rank, b.Method)
	})
	return left
}

func order(rank []string, s string) int {
	if i := slices.Index(rank, s); i >= 0 {
		return i
	}
	return len(rank)
}

func (p *Panel) handlerOf(q drawing.Request) string {
	site := p.last.HandlerOf(q)
	file, line := split(site)
	part, err := p.source.Part(file)
	if err != nil {
		return "  its code cannot be shown: " + err.Error() + "\n"
	}
	return numbered(part, line, endOf(part, line, line+linesOfHandler-1))
}

func endOf(p interpret.Part, from, most int) int {
	if from < 1 || from > len(p.Lines) {
		return most
	}
	deep := func(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }
	for i := from + 1; i <= min(most, len(p.Lines)); i++ {
		if l := p.Lines[i-1]; strings.HasPrefix(strings.TrimSpace(l), "}") && deep(l) <= deep(p.Lines[from-1])+1 {
			return i
		}
	}
	return most
}

func split(site string) (string, int) {
	i := strings.LastIndex(site, ":")
	if i < 0 {
		return site, 1
	}
	n, err := strconv.Atoi(site[i+1:])
	if err != nil {
		return site, 1
	}
	return site[:i], n
}

func numbered(p interpret.Part, from, to int) string {
	var b strings.Builder
	for i := max(1, from); i <= min(to, len(p.Lines)); i++ {
		fmt.Fprintf(&b, "  %s:%d  %s\n", path.Base(p.File), i, p.Lines[i-1])
	}
	return b.String()
}

func (p *Panel) Code(site string) (string, error) {
	p.mu.Lock()
	source := p.source
	p.mu.Unlock()
	file, line := split(site)
	part, err := source.Part(file)
	if err != nil {
		return "", err
	}
	text := part.File + "\n" + numbered(part, line, line+linesRead-1)
	if more := len(part.Lines) - (line + linesRead - 1); more > 0 {
		text += fmt.Sprintf("%d lines more: ask for %s:%d\n", more, part.File, line+linesRead)
	}
	return text, nil
}

func (p *Panel) Find(text string) (string, error) {
	if len(strings.TrimSpace(text)) < 2 {
		return "", errors.New("write at least two letters to find")
	}
	p.mu.Lock()
	source := p.source
	p.mu.Unlock()
	sites, more, err := source.Find(text, foundAtOnce)
	if err != nil {
		return "", err
	}
	if len(sites) == 0 {
		return "It is not written in the code that was read.\n", nil
	}
	var b strings.Builder
	for _, s := range sites {
		fmt.Fprintf(&b, "%s  %s\n", s.Site, s.Text)
	}
	if more > 0 {
		fmt.Fprintf(&b, "and %d lines more\n", more)
	}
	return b.String(), nil
}

func (p *Panel) Note(kind, what, site, of string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		return errNoMap
	}
	if of != "" && !slices.ContainsFunc(p.read().Requests(), func(q drawing.Request) bool { return q.Text == of }) {
		return fmt.Errorf("%q is not a request of the map: write it as the map does, or note it first", of)
	}
	u, parts := p.status.Unread, []interpret.Part{}
	if u != nil {
		parts = slices.Clone(u.parts)
	}
	file, _ := split(site)
	whole, err := p.source.Part(file)
	if err == nil {
		parts = append(parts, whole)
	}
	f, noted := interpret.Note(parts, kind, what, site)
	if noted != nil {
		return errors.Join(noted, err)
	}
	if u == nil {
		u = &unread{Languages: []string{}, Found: []interpret.Finding{}, asked: map[uint64]bool{}}
		p.status.Unread = u
	}
	f.Of = of
	u.add(f)
	p.remember()
	p.status.offer(p)
	p.status.Reading++
	p.status.Version++
	if kind == "talks" && p.outside {
		go p.LookBehind(p.ctx)
	}
	return nil
}

func stillThere(found []interpret.Finding, parts []interpret.Part, r *code.Result) []interpret.Finding {
	parts, seen := slices.Clone(parts), map[string]bool{}
	for _, f := range found {
		file, _ := split(f.Site)
		if seen[file] {
			continue
		}
		seen[file] = true
		if whole, err := r.Part(file); err == nil {
			parts = append(parts, whole)
		}
	}
	return interpret.Keep(found, parts)
}
