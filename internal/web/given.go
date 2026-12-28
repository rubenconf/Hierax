package web

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/secret"
)

type Key struct {
	Of string `json:"of"`
	In string `json:"in"`
}

var mapOf = regexp.MustCompile(`(?m)^//[#@] sourceMappingURL=([^\s'"]+)\s*$`)

func (s *probe) keys(text []byte, in string) {
	for _, k := range secret.Keys(text) {
		if x := (Key{k.Of, in}); !slices.Contains(s.given, x) {
			s.given = append(s.given, x)
		}
	}
}

func (s *probe) original(script, in string) string {
	m := mapOf.FindStringSubmatch(script)
	if m == nil || strings.HasPrefix(m[1], "data:") {
		return ""
	}
	u, err := s.base.Parse(path.Dir(in) + "/")
	if err == nil {
		u, err = u.Parse(m[1])
	}
	if err != nil || u.Host != s.base.Host {
		return ""
	}
	if r, err := s.send("HEAD", u.Path); err != nil || r.state != 200 || r.kind == "text/html" || s.madeUp(r, u.Path) {
		return ""
	}
	return u.Path
}
