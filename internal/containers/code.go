package containers

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/folders"
)

const maxLine = 2000

var (
	isCode     = regexp.MustCompile(`(?i)\.(php|[mc]?[jt]s|[jt]sx|vue|py|rb|go|java|kt|cs|rs|exs?|scala)$`)
	isSettings = regexp.MustCompile(`(?i)(\.(sh|conf|properties|toml|begin)|^application[\w-]*\.ya?ml|^appsettings[\w.-]*\.json)$`)
	isTest     = regexp.MustCompile(`(?i)([._-](test|spec)\.\w+|\.min\.js)$`)

	hostIs   = regexp.MustCompile(`(?i)(host|hostname|server|broker|data source)[^\w(){}\[\]]{1,3}$|(?i)(host|hostname|server|broker)["'][^\w({}\[\]]{1,7}$|(?i)host[^\w({}\[\]]{1,7}["']$`)
	connects = regexp.MustCompile("(?i)(connect\\w*|client|dial)\\([\"'`]$")
	hasQuote = regexp.MustCompile("[\"'`]")
	endsHost = regexp.MustCompile("^([\"'`;,:/?]|\\s*$)")
	before   = regexp.MustCompile("[\"'`@,=]$")
	comment  = regexp.MustCompile(`^\s*(#|//|/?\*|;|--)`)
)

func (s *System) code(root fs.FS) {
	homes := s.homes()
	if len(homes) == 0 {
		return
	}
	fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		name := path.Base(p)
		switch {
		case err != nil:
			return nil
		case d.IsDir() && p != "." && (folders.Skip(p) || noInterest.MatchString(name)):
			return fs.SkipDir
		case !d.Type().IsRegular() || isTest.MatchString(name) || !isCode.MatchString(name) && !isSettings.MatchString(name):
			return nil
		}
		owners := closest(homes, p)
		for _, i := range owners {
			if isCode.MatchString(name) {
				s.Containers[i].Files = append(s.Containers[i].Files, p)
			}
		}
		if len(owners) == 1 {
			s.calls(owners[0], p, read(root, p))
		}
		return nil
	})
}

func closest(homes map[string][]int, file string) []int {
	for p := file; ; p = path.Dir(p) {
		if o := homes[p]; o != nil || p == "." {
			return o
		}
	}
}

func (s *System) calls(i int, file, text string) {
	quoted := isCode.MatchString(file)
	points := func(to Container, left, right string) bool {
		known := slices.ContainsFunc(s.Containers[i].Links, func(l Link) bool { return l.To == to.ID && !l.Waits })
		return !known && isHost(to, left, right, quoted)
	}
	for n, l := range strings.Split(text, "\n") {
		if len(l) <= maxLine && !comment.MatchString(l) {
			s.Containers[i].serves(l, site(file, n+1))
			s.named(i, "", l, path.Base(file), site(file, n+1), points)
		}
	}
}

func isHost(to Container, left, right string, quoted bool) bool {
	switch {
	case !endsHost.MatchString(right):
		return false
	case strings.HasSuffix(left, "://"), strings.HasSuffix(left, "@") && strings.Contains(left, "://"):
		return true
	case quoted && !hasQuote.MatchString(left):
		return false
	case portAfter(right) != "" && (before.MatchString(left) || !quoted):
		return true
	}
	return hostIs.MatchString(left) || to.Data && connects.MatchString(left)
}

func (s *System) Runs(file string) (r []Container) {
	for _, i := range closest(s.homes(), file) {
		r = append(r, s.Containers[i])
	}
	return r
}

func (s *System) homes() map[string][]int {
	r := map[string][]int{}
	for i, c := range s.Containers {
		if c.Data && c.Built == "" {
			continue
		}
		folders := slices.Clone(c.homes)
		for _, m := range c.Mounts {
			if m.Kind == "project" {
				folders = append(folders, m.From)
			}
		}
		for _, h := range folders {
			if !slices.Contains(r[h], i) {
				r[h] = append(r[h], i)
			}
		}
	}
	return r
}
