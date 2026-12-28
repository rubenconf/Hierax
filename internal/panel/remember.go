package panel

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/code"
	"hierax/internal/drawing"
	"hierax/internal/interpret"
	"hierax/internal/saved"
)

const changedTold = 8

var hasIP = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)

func (p *Panel) restore(old saved.Kept, r *code.Result, h *drawing.Facts) {
	p.changed = changedFiles(old.Prints, r.Prints)
	again := func(of string) bool {
		return slices.ContainsFunc(h.FilesOf(of), func(f string) bool { return slices.Contains(p.changed, f) })
	}
	p.reviewed = map[string]bool{}
	for _, q := range old.Reviewed {
		if !again(q) {
			p.reviewed[q] = true
		}
	}
	var found []interpret.Finding
	for _, f := range old.Found {
		file, _ := split(f.Site)
		if f.Of != "" && (again(f.Of) || slices.Contains(p.changed, file)) {
			delete(p.reviewed, f.Of)
			continue
		}
		if whole, err := r.Part(file); err == nil {
			found = append(found, interpret.Again(whole, f)...)
		}
	}
	p.restored = len(old.Prints) > 0
	if len(found)+len(old.Read) == 0 {
		return
	}
	u := &unread{Languages: []string{}, Found: []interpret.Finding{}, asked: map[uint64]bool{}}
	for _, id := range old.Read {
		u.asked[id] = true
	}
	u.add(found...)
	p.status.Unread = u
}

func changedFiles(old, now map[string]uint64) (r []string) {
	if len(old) == 0 {
		return nil
	}
	for f, print := range now {
		if old[f] != print {
			r = append(r, f)
		}
	}
	for f := range old {
		if _, still := now[f]; !still {
			r = append(r, f)
		}
	}
	slices.Sort(r)
	return r
}

func (p *Panel) remember() {
	if p.source == nil {
		return
	}
	k := saved.Kept{Prints: p.source.Prints, Reviewed: slices.Sorted(maps.Keys(p.reviewed)), Forms: p.forms}
	if u := p.status.Unread; u != nil {
		k.Read = slices.Sorted(maps.Keys(u.asked))
		for _, f := range u.Found {
			if !hasIP.MatchString(f.What) {
				k.Found = append(k.Found, f)
			}
		}
	}
	p.kept = k
	p.save()
}

func (p *Panel) sinceLastTime() string {
	if !p.restored {
		return ""
	}
	var b strings.Builder
	b.WriteString("SINCE THE LAST TIME: ")
	if n := len(p.changed); n == 0 {
		b.WriteString("no file has changed\n")
	} else {
		fmt.Fprintf(&b, "%d files have changed: %s", n, strings.Join(p.changed[:min(n, changedTold)], ", "))
		if n > changedTold {
			fmt.Fprintf(&b, " and %d more", n-changedTold)
		}
		b.WriteString("\n")
	}
	var open []string
	for _, q := range p.read().Requests() {
		if p.reviewed[q.Text] && len(q.Access) == 0 {
			open = append(open, q.Text)
		}
	}
	fmt.Fprintf(&b, "Kept from before: %d notes, and %d requests already reviewed without finding what stops a stranger", len(p.found()), len(open))
	if len(open) > 0 {
		b.WriteString(": " + strings.Join(open, ", "))
	}
	return b.String() + "\n"
}
