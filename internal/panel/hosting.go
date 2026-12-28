package panel

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"hierax/internal/drawing"
	"hierax/internal/hosting"
	"hierax/internal/web"
)

func (p *Panel) LookBehind(ctx context.Context) (string, error) {
	p.mu.Lock()
	turn, names := p.turn, drawing.NamesOf(p.withInterpreted(), p.containers)
	if w := webName(p.status.Destination); w != "" {
		names = append(names, w)
		for _, o := range p.status.Others {
			if o.How != web.Links {
				names = append(names, o.Host)
			}
		}
	}
	p.mu.Unlock()
	if len(names) == 0 {
		return "", errors.New("no name to look for was found in this project")
	}
	hosts := hosting.Look(ctx, p.names, names)
	p.change(turn, func(e *status) {
		for name, old := range e.Hosts {
			if len(old.Parties) > len(hosts[name].Parties) {
				hosts[name] = old
			}
		}
		e.Hosts = hosts
		e.Reading++
	})
	return drawing.HostingText(drawing.Hosting{Hosts: hosts}), nil
}

func (p *Panel) behindWeb(ctx context.Context, r *web.Result) map[string]hosting.Host {
	name := webName(r.URL)
	names := []string{name}
	for _, o := range r.Others {
		if o.How != web.Links {
			names = append(names, o.Host)
		}
	}
	hosts := map[string]hosting.Host{name: {Name: name}}
	if p.outside {
		hosts = hosting.Look(ctx, p.names, names)
	}
	hosts[name] = hosts[name].Through(r.Marks)
	return hosts
}

func webName(destination string) string {
	if !isWeb(destination) {
		return ""
	}
	if !strings.Contains(destination, "://") {
		destination = "http://" + destination
	}
	u, err := url.Parse(destination)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func (p *Panel) hosting() drawing.Hosting {
	return drawing.Hosting{Web: webName(p.status.Destination), Hosts: p.status.Hosts, Scans: p.status.Scans, Entrances: p.status.Entrances, Others: p.status.Others}
}

func (p *Panel) Knock(ctx context.Context, server string) error {
	s, err := hosting.Prepare(ctx, p.names, strings.TrimSpace(server))
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.Phase != "ready" {
		return errNoMap
	}
	if i := slices.IndexFunc(p.status.Scans, func(x hosting.Scan) bool { return !x.Done }); i >= 0 {
		if p.status.Scans[i].Server == s.Server {
			return nil
		}
		return errors.New("the ports of a server are already being looked at")
	}
	ctx, stop := context.WithCancel(p.ctx)
	turn := p.turn
	p.status.putScan(*s)
	p.status.Reading++
	p.status.Version++
	go func() {
		defer stop()
		drawn, when := 0, time.Time{}
		end := s.Knock(ctx, func(x hosting.Scan) {
			p.change(turn, func(e *status) {
				e.putScan(x)
				if len(x.Open) != drawn && time.Since(when) > time.Second {
					drawn, when = len(x.Open), time.Now()
					e.Reading++
				}
			})
		})
		p.change(turn, func(e *status) {
			e.putScan(end)
			e.Report = e.Report.WithPorts(e.Scans)
			e.Reading++
		})
	}()
	return nil
}

func (a *analysis) lookAround(ctx context.Context, server string) {
	if hosting.Family(server) != "" {
		_, err := a.FindSubdomains(ctx, server)
		a.told("Subdomains not found: ", err)
	}
	if ctx.Err() == nil {
		a.told("Ports not tried: ", a.Knock(ctx, server))
	}
}

func (a *analysis) told(what string, err error) {
	if err == nil {
		return
	}
	a.change(func(e *status) {
		r := *e.Report
		r.Notices = append(slices.Clone(r.Notices), what+err.Error())
		e.Report = &r
	})
}

func (e *status) putScan(s hosting.Scan) {
	e.Scans = slices.Clone(e.Scans)
	if i := slices.IndexFunc(e.Scans, func(x hosting.Scan) bool { return x.Server == s.Server }); i >= 0 {
		e.Scans[i] = s
		return
	}
	e.Scans = append(e.Scans, s)
}

func (p *Panel) knocking() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.status.Scans {
		if !s.Done {
			return fmt.Sprintf("%s: %s", s.Server, drawing.PortsSaid(s))
		}
	}
	return ""
}
