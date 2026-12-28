package panel

import (
	"maps"
	"path/filepath"
	"reflect"
	"time"

	"hierax/internal/code"
	"hierax/internal/drawing"
	"hierax/internal/report"
)

const lookEvery = 500 * time.Millisecond

func (a *analysis) watch(seen map[string]string, ignored []string) {
	last := seen
	for {
		started := time.Now()
		now := code.Stamps(a.destination, ignored)
		pause := max(lookEvery, 10*time.Since(started))
		a.mu.Lock()
		busy := a.status.IsDrawing
		a.mu.Unlock()
		if !busy && len(now) > 0 && !maps.Equal(now, seen) && maps.Equal(now, last) {
			if r, err := code.Analyze(a.ctx, a.destination); err == nil {
				a.know(r)
				a.refresh(r)
				seen = now
			}
		}
		last = now
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

func (a *analysis) sinceCommit() {
	commit, err := code.LastCommit(a.ctx, a.destination)
	if err != nil {
		return
	}
	r, err := code.AnalyzeFS(a.ctx, commit.Files)
	if err != nil {
		return
	}
	a.know(r)
	before := drawing.FromCode(r, filepath.Base(a.destination))
	before.Leaves = commit.Leaves
	p := a.Panel
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn != a.turn || p.last == nil {
		return
	}
	e := &p.status
	p.base, e.Since = before, "the last commit ("+commit.ID+")"
	e.Changes, e.Effects = p.last.Since(before), p.last.Effects(before)
	p.last.Locate(e.Drawing, e.Changes)
	e.Version++
}

func (a *analysis) refresh(r *code.Result) {
	p := a.Panel
	h := drawing.FromCode(r, filepath.Base(a.destination))
	r.Unread()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn != a.turn || p.status.Drawing == nil {
		return
	}
	e := &p.status
	fresh := map[string]bool{}
	for _, c := range h.Since(p.last) {
		fresh[c.Name] = true
	}
	if !reflect.DeepEqual(p.docker, r.Containers) {
		p.docker, p.containers = r.Containers, r.Containers.Pick(p.dockerFile)
		e.Whole = r.Desktop && r.Containers == nil
		e.offer(p)
		p.repeatTrip()
		e.Reading++
		e.Version++
	}
	if !reflect.DeepEqual(p.data, r.Data) {
		p.data, e.Data = r.Data, len(r.Data) > 0
		e.Reading++
		e.Version++
	}
	if e.putPackages(r.Packages) {
		e.Reading++
		e.Version++
		if p.outside {
			go a.CheckSoftware(a.ctx)
		}
	}
	if len(fresh) == 0 {
		if effects := h.Effects(p.base); !reflect.DeepEqual(effects, e.Effects) {
			e.Effects = effects
			e.Version++
		}
		return
	}
	p.remember()
	p.reach, p.server, p.source = r.Reach, r.Server, r
	p.restore(p.kept, r, h)
	e.Unread = newUnread(r, e.Unread)
	e.Changes, e.Effects = h.Since(p.base), h.Effects(p.base)
	for i := range e.Changes {
		e.Changes[i].Fresh = fresh[e.Changes[i].Name]
	}
	if e.Drawing.Author == "" {
		e.Drawing, e.Report, e.Painted = h.Follow(e.Drawing, p.last), report.FromCode(r).WithPorts(e.Scans), nil
		p.facts = h
		if p.painted[0] != "" {
			if base, d, err := h.Paint(e.Drawing, p.painted[0], p.painted[1]); err == nil {
				e.Drawing, e.Painted = base, d
			}
		}
	}
	p.last = h
	p.remember()
	p.repeatTrip()
	e.organized(h)
	p.facts.Locate(e.Drawing, e.Changes)
	e.Reading++
	e.Version++
}

func (p *Panel) Seen() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.base, p.status.Changes, p.status.Effects, p.status.Since = p.last, nil, nil, "they were marked as seen"
	p.status.Version++
}
