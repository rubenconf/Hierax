package webserver

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/folders"
	"hierax/internal/secret"
)

const (
	Closes = "closes"
	Asks   = "asks"
	Sends  = "sends"
	Serves = "serves"

	largest = 1 << 20
)

type Rule struct {
	Does  string
	Where string
	What  string
	Site  string
	Maybe bool
}

type Config struct {
	Server  string
	File    string
	Example bool
	Rules   []Rule
	places  []place
}

type place struct {
	covers func(string) bool
	files  bool
	rank   int
	rules  []Rule
}

type Set struct {
	Configs []*Config
	Unread  []string
}

var (
	isExample = regexp.MustCompile(`(?i)example|sample|\.dist$|(^|/)(docs?|tests?|scripts|spec|fixtures|examples)/`)
	isNginx   = regexp.MustCompile(`(?m)^\s*(server\s*\{|location\s+[^;{]+\{|upstream\s+\S+\s*\{)`)
	isApache  = regexp.MustCompile(`(?mi)^\s*(<VirtualHost|<Directory|<Location|DocumentRoot\s)`)
	isConf    = regexp.MustCompile(`(?i)\.conf(\.\w+)*$|(^|/)sites-(available|enabled)/|(^|/)nginx[^/]*$`)
	isCaddy   = regexp.MustCompile(`(?i)(^|/)Caddyfile[^/]*$`)
	notRead   = regexp.MustCompile(`(?i)(^|/)(haproxy[^/]*\.cfg|lighttpd[^/]*\.conf|envoy[^/]*\.ya?ml|[^/]+\.vcl|traefik[^/]*\.(toml|ya?ml)|vercel\.json|netlify\.toml|_redirects|firebase\.json)$`)
)

func Read(root fs.FS) *Set {
	s := &Set{}
	fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && folders.Skip(name) {
			return fs.SkipDir
		}
		if d.Type().IsRegular() {
			s.file(root, name, d)
		}
		return nil
	})
	return s
}

func IsFile(name string) bool {
	base := strings.ToLower(path.Base(name))
	return base == ".htaccess" || base == "web.config" || isCaddy.MatchString(name) || isConf.MatchString(name)
}

func (s *Set) file(root fs.FS, name string, d fs.DirEntry) {
	base := strings.ToLower(path.Base(name))
	if notRead.MatchString(name) {
		s.Unread = append(s.Unread, name)
		return
	}
	if info, err := d.Info(); !IsFile(name) || err != nil || info.Size() > largest {
		return
	}
	b, err := fs.ReadFile(root, name)
	if err != nil {
		return
	}
	text, c := strings.ReplaceAll(string(b), "\r", ""), &Config{File: name, Example: isExample.MatchString(name)}
	switch {
	case base == ".htaccess":
		c.Server = "Apache"
		c.apache(text, path.Dir(name), true)
	case base == "web.config":
		c.Server = "IIS"
		c.iis(text)
	case isCaddy.MatchString(name):
		c.Server = "Caddy"
		c.caddy(text)
	case isNginx.MatchString(text):
		c.Server = "nginx"
		c.nginx(text)
	case isApache.MatchString(text):
		c.Server = "Apache"
		c.apache(text, "", false)
	}
	if len(c.Rules) > 0 {
		s.Configs = append(s.Configs, c)
	}
}

func (c *Config) add(p place) {
	for i := range p.rules {
		p.rules[i].What = secret.Mask(p.rules[i].What)
	}
	c.places = append(c.places, p)
	c.Rules = append(c.Rules, p.rules...)
}

func (c *Config) site(line int) string { return fmt.Sprintf("%s:%d", c.File, line) }

func (s *Set) File(name string) *Rule {
	if s == nil {
		return nil
	}
	for _, c := range s.Configs {
		for _, p := range c.places {
			if p.files && p.covers(name) {
				if i := slices.IndexFunc(p.rules, func(r Rule) bool { return r.Does == Closes && !r.Maybe }); i >= 0 {
					return &p.rules[i]
				}
			}
		}
	}
	return nil
}

func (s *Set) Before(address string) (string, *Rule) {
	if s == nil {
		return "", nil
	}
	var only *Config
	for _, c := range s.Configs {
		if c.Example || !slices.ContainsFunc(c.places, func(p place) bool { return !p.files }) {
			continue
		}
		if only != nil {
			return "", nil
		}
		only = c
	}
	if only == nil {
		return "", nil
	}
	best := -1
	for i, p := range only.places {
		if !p.files && p.covers(address) && (best < 0 || p.rank > only.places[best].rank) {
			best = i
		}
	}
	if best < 0 {
		return "", nil
	}
	for i, r := range only.places[best].rules {
		if (r.Does == Closes || r.Does == Asks) && !r.Maybe {
			return only.Server, &only.places[best].rules[i]
		}
	}
	return "", nil
}

func (s *Set) Text() string {
	if s == nil || len(s.Configs)+len(s.Unread) == 0 {
		return ""
	}
	const most = 12
	var b strings.Builder
	b.WriteString("\nRULES OF THE WEB SERVER, according to its files. They only count if that server is the one in front and uses that file\n")
	for _, c := range s.Configs {
		example := ""
		if c.Example {
			example = ", an example or a test"
		}
		fmt.Fprintf(&b, "- %s (%s%s)\n", c.File, c.Server, example)
		for _, r := range c.Rules[:min(most, len(c.Rules))] {
			what, maybe := "", ""
			if r.What != "" {
				what = ": " + r.What
			}
			if r.Maybe {
				maybe = " [only in some cases]"
			}
			fmt.Fprintf(&b, "  - %s %s%s%s (%s)\n", r.Does, r.Where, what, maybe, r.Site)
		}
		if more := len(c.Rules) - most; more > 0 {
			fmt.Fprintf(&b, "  - and %d more\n", more)
		}
	}
	for _, name := range s.Unread {
		fmt.Fprintf(&b, "- %s: Hierax does not read this kind of file. Open it\n", name)
	}
	return b.String()
}

func anywhere(string) bool { return true }

func matches(pattern string, fold bool) func(string) bool {
	if fold {
		pattern = "(?i)" + pattern
	}
	x, err := regexp.Compile(pattern)
	if err != nil {
		return func(string) bool { return false }
	}
	return x.MatchString
}

func startsWith(prefix string) func(string) bool {
	prefix = strings.TrimSuffix(prefix, "*")
	return func(s string) bool { return strings.HasPrefix(s, prefix) }
}

func within(folder string) func(string) bool {
	folder = strings.TrimSuffix(folder, "/")
	return func(s string) bool { return s == folder || strings.HasPrefix(s, folder+"/") }
}
