package panel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"hierax/internal/advisories"
	"hierax/internal/code"
	"hierax/internal/containers"
	"hierax/internal/drawing"
)

const foldersDrawn = 8

type checked struct {
	Packages int                  `json:"packages"`
	Findings []advisories.Finding `json:"findings"`
}

type runs struct {
	Image    containers.Software `json:"image"`
	Packages []int               `json:"packages"`
}

func (p *Panel) software() map[string]runs {
	r := map[string]runs{}
	if p.containers == nil {
		return r
	}
	for _, c := range p.containers.Containers {
		r[c.ID] = runs{Image: containers.SoftwareOf(c.Made()), Packages: []int{}}
	}
	for i, x := range p.status.Packages {
		file := fileOf(x)
		if containers.IsFile(path.Base(file)) {
			continue
		}
		for _, c := range p.containers.Runs(file) {
			one := r[c.ID]
			one.Packages = append(one.Packages, i)
			r[c.ID] = one
		}
	}
	return r
}

func fileOf(x code.Package) string { return x.Site[:strings.LastIndexByte(x.Site, ':')] }

func (p *Panel) versionsView(*http.Request) (any, error) {
	if len(p.status.Packages) == 0 {
		return nil, errors.New("no package was found")
	}
	software := p.software()
	folders, apart := p.loosePackages()
	maps.Copy(software, apart)
	now := p.withAddresses()
	return map[string]any{"system": now, "drawing": drawing.OfSoftware(p.projectName(), now, folders), "software": software}, nil
}

func (p *Panel) loosePackages() (folders []drawing.Folder, software map[string]runs) {
	in, software := map[string][]int{}, map[string]runs{}
	for i, x := range p.status.Packages {
		file := fileOf(x)
		if !containers.IsFile(path.Base(file)) && (p.containers == nil || len(p.containers.Runs(file)) == 0) {
			in[path.Dir(file)] = append(in[path.Dir(file)], i)
		}
	}
	names := slices.SortedFunc(maps.Keys(in), func(a, b string) int {
		return cmp.Or(len(in[b])-len(in[a]), strings.Compare(a, b))
	})
	for i, name := range names {
		if i == foldersDrawn && len(names) > i+1 {
			rest := []int{}
			for _, n := range names[i:] {
				rest = append(rest, in[n]...)
			}
			folders = append(folders, drawing.Folder{ID: "packages more", Name: fmt.Sprintf("%d more folders", len(names)-i), File: name, Packages: len(rest)})
			software["packages more"] = runs{Packages: rest}
			break
		}
		id, says := "packages "+name, name
		if name == "." {
			says = p.projectName()
		}
		folders = append(folders, drawing.Folder{ID: id, Name: says, File: fileOf(p.status.Packages[in[name][0]]), Packages: len(in[name])})
		software[id] = runs{Packages: in[name]}
	}
	return folders, software
}

func (p *Panel) CheckSoftware(ctx context.Context) (string, error) {
	p.mu.Lock()
	turn, packages := p.turn, p.status.Packages
	p.mu.Unlock()
	n := len(advisories.Checkable(packages))
	if n == 0 {
		return "", errors.New("no package with an exact version was found: there is nothing to check")
	}
	ctx, done := context.WithTimeout(ctx, time.Minute)
	defer done()
	fs, err := advisories.Check(ctx, p.advisories, packages)
	if err != nil {
		return "", err
	}
	p.change(turn, func(e *status) {
		if slices.Equal(e.Packages, packages) {
			e.Checked = &checked{n, fs}
		}
	})
	return softwareText(packages, &checked{n, fs}), nil
}

func (e *status) putPackages(ps []code.Package) bool {
	if slices.Equal(e.Packages, ps) {
		return false
	}
	e.Packages, e.Checked = ps, nil
	return true
}

func softwareText(packages []code.Package, c *checked) string {
	var b strings.Builder
	b.WriteString("SOFTWARE\n")
	others := 0
	for _, x := range packages {
		if !x.Direct {
			others++
			continue
		}
		version := cmp.Or(x.Version, "(version not fixed in the project: it cannot be checked)")
		if x.Range != "" && x.Version != "" {
			version += " or later, written " + x.Range
		} else if x.Range != "" {
			version = x.Range + " " + version
		}
		fmt.Fprintf(&b, "- %s %s (%s)\n", x.Name, version, x.Site)
	}
	if others > 0 {
		fmt.Fprintf(&b, "- and %d more, brought by others\n", others)
	}
	if c == nil {
		b.WriteString("Known vulnerabilities: not checked\n")
		return b.String()
	}
	fmt.Fprintf(&b, "\nKNOWN VULNERABILITIES, according to osv.dev: %d in %d packages. That one does not appear does not prove that there are none.\n", len(c.Findings), c.Packages)
	for _, f := range c.Findings {
		fmt.Fprintf(&b, "- %s [%s] %s %s: %s", f.ID, cmp.Or(f.Severity, "severity not given"), f.Package, f.Version, f.Summary)
		if len(f.Fixed) > 0 {
			fmt.Fprintf(&b, ". Fixed in %s", strings.Join(f.Fixed, ", "))
		}
		if f.Development {
			b.WriteString(". Only for development")
		}
		fmt.Fprintf(&b, " (%s) %s\n", f.Site, f.Link)
	}
	return b.String()
}
