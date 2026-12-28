package advisories

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"hierax/internal/code"
)

const Service = "https://api.osv.dev"

type Finding struct {
	ID       string   `json:"id"`
	Summary  string   `json:"summary"`
	Severity string   `json:"severity"`
	Package  string   `json:"package"`
	Version  string   `json:"version"`
	Fixed    []string `json:"fixed"`
	Site     string   `json:"site"`
	Link     string   `json:"link"`

	Development bool `json:"development"`
}

const atOnce = 500

type query struct {
	Commit  string   `json:"commit,omitempty"`
	Version string   `json:"version,omitempty"`
	Package *subject `json:"package,omitempty"`
	Page    string   `json:"page_token,omitempty"`
}

type subject struct {
	Name      string `json:"name"`
	Ecosystem string `json:"ecosystem"`
}

var isCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func ask(p code.Package) query {
	if isCommit.MatchString(p.Version) {
		return query{Commit: p.Version}
	}
	return query{Version: p.Version, Package: &subject{p.Name, p.Ecosystem}}
}

func Checkable(packages []code.Package) []code.Package {
	seen := map[[3]string]bool{}
	return slices.DeleteFunc(slices.Clone(packages), func(p code.Package) bool {
		k := [3]string{p.Ecosystem, p.Name, p.Version}
		again := seen[k]
		seen[k] = true
		return again || p.Version == "" || p.Ecosystem == ""
	})
}

func Check(ctx context.Context, service string, packages []code.Package) ([]Finding, error) {
	packages = Checkable(packages)
	affected := map[string][]code.Package{}
	for part := range slices.Chunk(packages, atOnce) {
		if err := batch(ctx, service, part, affected); err != nil {
			return nil, err
		}
	}
	var (
		wait  sync.WaitGroup
		mu    sync.Mutex
		first error
		r     = []Finding{}
		turns = make(chan struct{}, 8)
	)
	for id, ps := range affected {
		wait.Add(1)
		go func() {
			defer wait.Done()
			turns <- struct{}{}
			defer func() { <-turns }()
			var a advisory
			err := talk(ctx, "GET", service+"/v1/vulns/"+url.PathEscape(id), nil, &a)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				first = cmp.Or(first, err)
				return
			}
			if a.Withdrawn == "" {
				for _, p := range ps {
					r = append(r, a.finding(p))
				}
			}
		}()
	}
	wait.Wait()
	if first != nil {
		return nil, first
	}
	slices.SortFunc(r, func(a, b Finding) int {
		return cmp.Or(slices.Index(severities, a.Severity)-slices.Index(severities, b.Severity), cmp.Compare(a.Package+a.Version, b.Package+b.Version), cmp.Compare(a.ID, b.ID))
	})
	seen := map[[3]string]bool{}
	return slices.DeleteFunc(r, func(f Finding) bool {
		k := [3]string{f.ID, f.Package, f.Version}
		again := seen[k]
		seen[k] = true
		return again
	}), nil
}

func batch(ctx context.Context, service string, packages []code.Package, affected map[string][]code.Package) error {
	queries := make([]query, len(packages))
	for i, p := range packages {
		queries[i] = ask(p)
	}
	for len(queries) > 0 {
		var answer struct {
			Results []struct {
				Vulns []struct{ ID string }
				Next  string `json:"next_page_token"`
			}
		}
		if err := talk(ctx, "POST", service+"/v1/querybatch", map[string]any{"queries": queries}, &answer); err != nil {
			return err
		}
		if len(answer.Results) != len(queries) {
			return fmt.Errorf("the vulnerability database did not answer for all the packages")
		}
		var more []query
		var theirs []code.Package
		for i, x := range answer.Results {
			for _, v := range x.Vulns {
				affected[v.ID] = append(affected[v.ID], packages[i])
			}
			if x.Next != "" {
				q := queries[i]
				q.Page = x.Next
				more, theirs = append(more, q), append(theirs, packages[i])
			}
		}
		queries, packages = more, theirs
	}
	return nil
}

func talk(ctx context.Context, method, address string, payload, answer any) error {
	ctx, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	var body io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("the vulnerability database cannot be reached: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the vulnerability database answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 20<<20)).Decode(answer)
}

type event struct{ Introduced, Fixed string }

type advisory struct {
	ID, Summary, Details, Withdrawn string
	Aliases                         []string
	Severity                        []struct{ Type, Score string }
	Database                        struct{ Severity string } `json:"database_specific"`
	Affected                        []struct {
		Package struct{ Name string }
		Ranges  []struct {
			Repo     string
			Events   []event
			Database struct {
				Extracted []struct{ Range []event } `json:"extracted_events"`
			} `json:"database_specific"`
		}
	}
}

func (a *advisory) finding(p code.Package) Finding {
	f := Finding{ID: a.ID, Summary: a.Summary, Severity: a.severity(), Package: p.Name, Version: p.Version, Site: p.Site, Development: p.Development, Link: "https://osv.dev/vulnerability/" + a.ID, Fixed: []string{}}
	names := append([]string{a.ID}, a.Aliases...)
	for _, kind := range []string{"CVE-", "GHSA-"} {
		if i := slices.IndexFunc(names, func(x string) bool { return strings.HasPrefix(x, kind) }); i >= 0 {
			f.ID = names[i]
			break
		}
	}
	if f.Summary == "" {
		f.Summary, _, _ = strings.Cut(strings.TrimSpace(a.Details), "\n")
	}
	if s := []rune(f.Summary); len(s) > 160 {
		f.Summary = string(s[:160]) + "…"
	}
	for _, x := range a.Affected {
		for _, g := range x.Ranges {
			if x.Package.Name != p.Name && !sameRepo(g.Repo, p.Name) {
				continue
			}
			f.fixes(g.Events)
			for _, e := range g.Database.Extracted {
				f.fixes(e.Range)
			}
		}
	}
	slices.SortFunc(f.Fixed, compare)
	return f
}

func sameRepo(a, b string) bool {
	clean := func(s string) string { return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")) }
	return a != "" && clean(a) == clean(b)
}

func (f *Finding) fixes(events []event) {
	for _, e := range events {
		if e.Fixed != "" && !isCommit.MatchString(e.Fixed) && !slices.Contains(f.Fixed, e.Fixed) && (isCommit.MatchString(f.Version) || compare(e.Fixed, f.Version) > 0) {
			f.Fixed = append(f.Fixed, e.Fixed)
		}
	}
}
