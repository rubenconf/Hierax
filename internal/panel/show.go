package panel

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"hierax/internal/drawing"
	"hierax/internal/repo"
	"hierax/internal/schema"
)

type shown struct {
	N      int      `json:"n"`
	View   string   `json:"view"`
	Places []string `json:"places"`
}

func (p *Panel) Tree(place string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		return "", errNoMap
	}
	return p.read().Tree(place)
}

func (p *Panel) Show(what ...string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil || p.status.Drawing == nil {
		return "", errNoMap
	}
	if len(what) == 0 {
		return "", errors.New("say what to show")
	}
	view, d, err := p.choose(what)
	if err != nil {
		return "", err
	}
	switch view {
	case "code":
	case "address":
		view = "api"
	default:
		what = what[1:]
	}
	p.status.Version++
	p.status.Painted, p.painted, p.trip = nil, [2]string{}, nil
	p.status.Show = &shown{p.status.Version, view, slices.Clone(what)}
	if view == "stranger" || view == "account" {
		return p.read().Strangers(p.system(), p.containers, p.data, p.hosting()).Text(), nil
	}
	if d == nil {
		return "The page shows: " + view + "\n", nil
	}
	var names []string
	for _, n := range d.Nodes {
		names = append(names, n.Name)
	}
	return strings.TrimSpace(fmt.Sprintf("The page shows: %s\nDrawn: %s\n%s", d.Title, strings.Join(names, ", "), d.Note)) + "\n", nil
}

func (p *Panel) choose(what []string) (view string, d *drawing.Drawing, err error) {
	first, rest := strings.ToLower(what[0]), what[1:]
	has, isView := map[string]bool{"map": true, "system": p.status.System || p.status.Whole, "stranger": p.status.System, "account": p.status.System, "api": p.read().HasAPI(), "access": p.status.System, "checks": p.read().HasAccess(), "structure": p.status.Structure, "overview": p.status.Overview != "", "data": len(p.data) > 0,
		"versions": len(p.status.Packages) > 0, "changes": len(p.status.Changes) > 0}[first]
	switch {
	case isView && !has:
		return "", nil, fmt.Errorf("this project has no %s to show", first)
	case first == "data" && len(rest) == 1:
		if !slices.ContainsFunc(p.data, func(t schema.Table) bool { return t.Name == rest[0] }) {
			return "", nil, fmt.Errorf("there is no table called %s", rest[0])
		}
		return "data", drawing.OfTables(rest[0], p.data, rest[0]), nil
	case first == "api" && len(rest) == 1:
		if d = p.address(rest[0]); d == nil {
			return "", nil, fmt.Errorf("there is no address that begins with %s", rest[0])
		}
		return "api", d, nil
	case first == "system" && len(rest) == 1 && p.docker != nil:
		if err := p.pickDocker(rest[0]); err != nil {
			return "", nil, err
		}
		return first, p.system(), nil
	case first == "system" && len(rest) == 0 && p.status.Whole:
		return first, p.status.Drawing, nil
	case first == "system" && len(rest) == 0:
		return first, p.system(), nil
	case isView && len(rest) == 0:
		return first, nil, nil
	}
	if d, err = p.last.Select(what...); err != nil && len(rest) == 0 {
		if a := p.address(what[0]); a != nil {
			return "address", a, nil
		}
	}
	return "code", d, err
}

func (p *Panel) address(begins string) *drawing.Drawing {
	d, _ := p.read().API("under /" + strings.Trim(begins, "/"))
	if d != nil {
		d.Title = begins
	}
	return d
}

func (p *Panel) pickDocker(file string) error {
	if !slices.Contains(p.docker.Files(), file) {
		return fmt.Errorf("there is no whole system in %s. There is in: %s", file, strings.Join(p.docker.Files(), ", "))
	}
	p.dockerFile, p.containers = file, p.docker.Pick(file)
	return nil
}

func (p *Panel) system() *drawing.Drawing {
	d := p.read().OfSystem(p.projectName(), p.withAddresses(), p.withInterpreted(), p.data, p.hosting())
	d.Unfold(p.connections())
	d.On(p.computer())
	return d
}

func (p *Panel) projectName() string {
	if x, ok := repo.Of(p.status.Destination); ok {
		return x.Name
	}
	name, _ := filepath.Abs(p.status.Destination)
	return filepath.Base(name)
}
