package panel

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"hierax/internal/code"
	"hierax/internal/drawing"
	"hierax/internal/forms"
	"hierax/internal/repo"
	"hierax/internal/report"
	"hierax/internal/saved"
	"hierax/internal/schema"
	"hierax/internal/web"
)

type analysis struct {
	*Panel
	ctx         context.Context
	turn        int
	destination string
	before      *saved.Map
}

func (p *Panel) Analyze(destination string) {
	p.Erase()
	p.mu.Lock()
	a := &analysis{Panel: p, ctx: p.ctx, turn: p.turn, destination: destination}
	p.status = status{Phase: "working", Destination: destination, Progress: "Starting", Version: p.status.Version + 1}
	if !isWeb(destination) {
		a.before = saved.Load(p.folder, destination)
	}
	if a.before != nil {
		p.status.Drawing, p.asked, p.kept, p.forms = a.before.Drawing, a.before.Asked, a.before.Kept, a.before.Kept.Forms
	}
	p.mu.Unlock()
	go func() {
		if err := a.read(); err != nil {
			a.change(func(e *status) { e.Phase, e.Error = "error", err.Error() })
		}
	}()
}

func (a *analysis) change(f func(*status)) { a.Panel.change(a.turn, f) }

func (a *analysis) progress(text string) { a.change(func(e *status) { e.Progress = text }) }

func (a *analysis) read() error {
	if isWeb(a.destination) {
		return a.readWeb()
	}
	if r, ok := repo.Of(a.destination); ok {
		return a.readRepo(r)
	}
	return a.readFolder()
}

func (a *analysis) readWeb() error {
	r, err := web.Analyze(a.ctx, a.destination, web.Options{Pause: 20 * time.Millisecond, Progress: a.progress, Stealth: a.stealth})
	if err != nil {
		return err
	}
	hosts := a.behindWeb(a.ctx, r)
	a.change(func(e *status) { e.Hosts, e.Entrances, e.Others = hosts, r.Entrances, r.Others })
	a.show(report.FromWeb(r), drawing.FromWeb(r, r.URL), nil)
	if a.outside && !a.stealth {
		go a.lookAround(a.ctx, webName(a.destination))
	}
	return nil
}

func (a *analysis) readRepo(x repo.Repo) error {
	a.progress("Downloading the repository")
	r, err := repo.Read(a.ctx, x)
	if err != nil {
		return err
	}
	a.know(r)
	a.show(report.FromCode(r), drawing.FromCode(r, x.Name), r)
	return nil
}

func (a *analysis) readFolder() error {
	a.progress("Reading the folder")
	ignored := code.Ignored(a.ctx, a.destination)
	seen := code.Stamps(a.destination, ignored)
	r, err := code.Analyze(a.ctx, a.destination)
	if a.ctx.Err() != nil {
		return a.ctx.Err()
	}
	if err != nil {
		return errors.New("the folder cannot be read; for a web, start with http://")
	}
	a.know(r)
	a.show(report.FromCode(r), drawing.FromCode(r, filepath.Base(a.destination)), r)
	go a.sinceCommit()
	a.watch(seen, ignored)
	return nil
}

func (a *analysis) know(r *code.Result) {
	a.mu.Lock()
	known := a.forms
	a.mu.Unlock()
	if len(known) > 0 {
		r.Apply(forms.Apply(r.SourcesOf(known), known))
	}
}

func (a *analysis) show(i *report.Report, h *drawing.Facts, r *code.Result) {
	models := names(a.allModels())
	use := a.inUse(models)
	d := a.sketch(h)
	a.change(func(e *status) {
		p := a.Panel
		p.facts, p.base, p.last = h, h, h
		if r != nil {
			e.putPackages(r.Packages)
			e.Whole = r.Desktop && r.Containers == nil
			p.server, p.source = r.Server, r
			p.reach, p.docker, p.containers, p.data = r.Reach, r.Containers, r.Containers.Pick(p.dockerFile), r.Data
			p.restore(p.kept, r, h)
		}
		e.offer(p)
		e.Since = "the map was opened"
		e.Phase, e.Report, e.Drawing, e.Models, e.Model, e.Chat = "ready", i, d, models, use, p.byChat
		p.save()
	})
	if r != nil {
		r.Unread()
		a.change(func(e *status) {
			e.Unread = newUnread(r, e.Unread)
			a.Panel.remember()
		})
		if r.Containers != nil && !isWeb(a.destination) && !isRepo(a.destination) {
			go a.LookAtDocker(a.ctx)
		}
		if a.outside {
			go a.LookBehind(a.ctx)
			go a.CheckSoftware(a.ctx)
		}
	}
	a.start(use)
	a.tellOpened(a.destination)
}

func (a *analysis) sketch(h *drawing.Facts) *drawing.Drawing {
	if a.before == nil {
		return h.Sketch()
	}
	for _, n := range a.before.Drawing.Nodes {
		h.Keep(n.ID)
	}
	d := h.Sketch()
	d.Put(a.before.Drawing.Places())
	return d
}

func (e *status) offer(p *Panel) {
	hasRules := slices.ContainsFunc(p.data, func(t schema.Table) bool { return t.Rules != nil })
	e.Data = len(p.data) > 0
	e.System = p.read().HasAPI() || p.containers != nil || len(e.Entrances) > 0 || hasRules
	e.Overview = overview(p.read())
	e.organized(p.last)
}
