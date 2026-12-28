package panel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"hierax/internal/code"
	"hierax/internal/interpret"
	"hierax/internal/llm"
	"hierax/internal/network"
)

type unread struct {
	Languages []string            `json:"languages"`
	Left      int                 `json:"left"`
	Total     int                 `json:"total"`
	By        string              `json:"by"`
	Done      int                 `json:"done"`
	Turn      int                 `json:"turn"`
	Discarded int                 `json:"discarded"`
	Error     string              `json:"error"`
	Found     []interpret.Finding `json:"found"`
	parts     []interpret.Part
	asked     map[uint64]bool
}

const (
	atOnceHere    = 6
	atOnceOutside = 20
)

func newUnread(r *code.Result, before *unread) *unread {
	parts := r.Unread()
	u := &unread{Languages: append([]string{}, r.InPart...), Total: len(parts), Found: []interpret.Finding{}, parts: parts, asked: map[uint64]bool{}}
	for _, x := range parts {
		if !x.Asks() {
			u.asked[x.ID()] = true
			u.Total--
		}
	}
	if before != nil {
		maps.Copy(u.asked, before.asked)
		u.Discarded, u.By, u.Done, u.Turn = before.Discarded, before.By, before.Done, before.Turn
		u.Found = append(u.Found, stillThere(before.Found, u.parts, r)...)
	}
	u.count()
	if len(u.parts)+len(u.Found) == 0 {
		return nil
	}
	return u
}

func (u *unread) count() { u.Left = len(u.pending()) }

func (u *unread) pending() []interpret.Part {
	return slices.DeleteFunc(slices.Clone(u.parts), func(p interpret.Part) bool { return u.asked[p.ID()] })
}

func (u *unread) add(fs ...interpret.Finding) {
	for _, f := range fs {
		if !slices.ContainsFunc(u.Found, func(o interpret.Finding) bool {
			return o.Kind == f.Kind && o.What == f.What && o.Site == f.Site && o.Of == f.Of
		}) {
			u.Found = append(u.Found, f)
		}
	}
	slices.SortStableFunc(u.Found, func(a, b interpret.Finding) int { return cmp.Compare(a.Kind, b.Kind) })
}

func (p *Panel) Interpret(name string) error {
	ms := p.allModels()
	i := slices.IndexFunc(ms, func(m llm.Model) bool { return m.Name() == name })
	if i < 0 {
		return errors.New("choose one of the models: " + joinNames(names(ms)))
	}
	m := ms[i]
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.status.Unread
	switch {
	case u == nil || u.Left == 0:
		return errors.New("there is nothing left to interpret")
	case u.By != "" || p.status.IsDrawing:
		return errors.New("a model is already working")
	}
	n := atOnceOutside
	if m.Company() == "" {
		n = atOnceHere
	}
	parts, turn := u.pending(), p.turn
	parts = parts[:min(n, len(parts))]
	ctx, stop := context.WithTimeout(p.ctx, 15*time.Minute)
	u.By, u.Done, u.Turn, u.Error = name, 0, len(parts), ""
	p.status.Version++
	go func() {
		defer stop()
		for _, x := range parts {
			found, discarded, err := interpret.Ask(ctx, m, x)
			p.change(turn, func(e *status) {
				u := e.Unread
				if u == nil {
					return
				}
				if err != nil {
					u.Error = err.Error()
					return
				}
				u.asked[x.ID()] = true
				u.Done++
				u.Discarded += discarded
				u.add(interpret.Keep(found, u.parts)...)
				u.count()
			})
			if err != nil {
				break
			}
		}
		p.change(turn, func(e *status) {
			if e.Unread != nil {
				e.Unread.By = ""
				p.remember()
				e.Reading++
			}
		})
	}()
	return nil
}

func (p *Panel) Pending() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	u := p.status.Unread
	if u != nil && u.By != "" {
		return "", errors.New(u.By + " is reading them: wait for it")
	}
	if u == nil || u.Left == 0 {
		return "Nothing is left to interpret.\n", nil
	}
	var b strings.Builder
	parts := u.pending()
	for _, x := range parts[:min(atOnceHere, len(parts))] {
		u.asked[x.ID()] = true
		b.WriteString(x.Questions() + "\n")
	}
	u.count()
	p.remember()
	p.status.Version++
	fmt.Fprintf(&b, "%d left after these.\n", u.Left)
	return b.String(), nil
}

func (p *Panel) withInterpreted() *network.Reach {
	if p.reach == nil {
		return nil
	}
	r := p.reach.Clone()
	if u := p.status.Unread; u != nil {
		for _, f := range u.Found {
			switch f.Kind {
			case "port":
				r.Interpreted(f.What, "", f.By, f.Site)
			case "talks":
				r.Interpreted("", f.What, f.By, f.Site)
			}
		}
	}
	return r
}

func (p *Panel) limits() string {
	if p.status.Report == nil || len(p.status.Report.Notices) == 0 {
		return ""
	}
	return "\nLIMITS OF THIS READING\n- " + strings.Join(p.status.Report.Notices, "\n- ") + "\n"
}

const partsTold = 30

func (u *unread) text() string {
	if u == nil {
		return ""
	}
	var b strings.Builder
	if u.Total > 0 {
		b.WriteString("\nREAD ONLY IN PART. What is not on the map may still be there: do not say that it is not\n")
	}
	if len(u.Languages) > 0 {
		fmt.Fprintf(&b, "- Languages: %s\n", strings.Join(u.Languages, ", "))
	}
	left := u.pending()
	if u.Total > 0 {
		fmt.Fprintf(&b, "- %d of %d parts with something to ask have not been interpreted. The rest has nothing Hierax recognizes\n", len(left), u.Total)
	}
	for _, p := range left[:min(partsTold, len(left))] {
		fmt.Fprintf(&b, "  - %s\n", p)
	}
	if u.By != "" {
		fmt.Fprintf(&b, "- %s is working: %d of %d\n", u.By, u.Done, u.Turn)
	}
	if u.Error != "" {
		fmt.Fprintf(&b, "- It stopped: %s\n", u.Error)
	}
	if len(u.Found)+u.Discarded > 0 {
		fmt.Fprintf(&b, "\nINTERPRETED, not read. Each line exists and names it; what it means was said by a model and can be wrong. %d discarded for not being in the code\n", u.Discarded)
	}
	for _, f := range u.Found {
		who := ""
		if f.Of != "" {
			who = f.Of + " "
		}
		fmt.Fprintf(&b, "- %s%s %s (%s) [by %s]\n", who, interpret.Kinds[f.Kind], f.What, f.Site, f.By)
	}
	return b.String()
}

func joinNames(ms []model) string {
	r := []string{}
	for _, m := range ms {
		r = append(r, m.Name)
	}
	if len(r) == 0 {
		return "there is none. Open Ollama or LM Studio, or type a key on the page"
	}
	return strings.Join(r, ", ")
}
