package panel

import (
	"hierax/internal/drawing"
)

func (p *Panel) Simulate(places []string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil || p.status.Drawing == nil {
		return "", errNoMap
	}
	base, d, err := p.tripOf(places)
	if err != nil {
		return "", err
	}
	p.status.Drawing, p.status.Painted, p.painted, p.trip, p.status.Show = base, d, [2]string{}, places, nil
	p.status.Version++
	return d.TripText(), nil
}

func (p *Panel) tripOf(places []string) (base, trip *drawing.Drawing, err error) {
	if p.containers != nil {
		d := drawing.OfContainers(p.projectName(), p.containers)
		trip, err := d.Trip(places)
		if err == nil || d.HasAll(places) {
			return p.status.Drawing, trip, err
		}
	}
	base, trip, err = p.last.Trip(p.status.Drawing, places)
	if err != nil && p.status.System {
		if d := p.system(); d.HasAll(places) {
			trip, err = d.Trip(places)
			return p.status.Drawing, trip, err
		}
	}
	return base, trip, err
}

func (p *Panel) repeatTrip() {
	if p.trip != nil {
		p.status.Painted = nil
		if base, d, err := p.tripOf(p.trip); err == nil {
			p.status.Drawing, p.status.Painted = base, d
		}
	}
}
