package web

import (
	"regexp"
	"slices"
	"strings"

	"hierax/internal/hosting"
	"hierax/internal/network"
	"hierax/internal/scripts"
)

type Other struct {
	Host   string        `json:"host"`
	How    How           `json:"how"`
	SeenIn string        `json:"seenIn"`
	Asks   []network.Ask `json:"asks"`
}

type How int

const (
	Asks How = iota
	Loads
	Allowed
	Kin
	Links
)

func (h How) String() string {
	return [...]string{"its scripts ask it for data", "the page loads things from it", "the rules of the page let it be asked for data", "a link to the same domain", "a link"}[h]
}

var (
	domain    = regexp.MustCompile(`^(?i)[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	elsewhere = regexp.MustCompile(`(?is)<(a|link|script|img|iframe|source|video|audio)\b[^>]*?\b(?:href|src)\s*=\s*["']?(?:https?:)?//([a-z0-9-]+(?:\.[a-z0-9-]+)+)[^>]*>`)
	anyHost   = regexp.MustCompile(`(?i)(?:https?|wss?):\\?/\\?/([a-z0-9-]+(?:\.[a-z0-9-]+)+)`)
	askedTo   = regexp.MustCompile("(?i)(?:\\bfetch|\\.(?:get|post|put|patch|delete)|\\bWebSocket)\\(\\s*[\"'`](?:https?|wss?)://([a-z0-9-]+(?:\\.[a-z0-9-]+)+)")
	aBackend  = regexp.MustCompile(`(?i)\b([a-z0-9-]+\.(?:supabase\.co|firebaseio\.com|firebaseapp\.com|convex\.cloud|appwrite\.global))\b`)
)

func (s *probe) name(host string, how How, from string) *Other {
	host = strings.ToLower(host)
	if host == strings.ToLower(s.base.Hostname()) {
		return nil
	}
	i := slices.IndexFunc(s.named, func(o Other) bool { return o.Host == host })
	if i < 0 {
		s.named = append(s.named, Other{Host: host, How: how, SeenIn: from})
		return &s.named[len(s.named)-1]
	}
	s.named[i].How = min(s.named[i].How, how)
	return &s.named[i]
}

func (s *probe) asks(js, from string) {
	for _, a := range scripts.Asks([]scripts.File{{Path: "script.js", Text: js}}) {
		if !domain.MatchString(a.Host) {
			continue
		}
		ask := network.Ask{Method: a.Method, Path: a.Path, Site: from, Sends: a.Sends, Keys: a.Keys}
		if o := s.name(a.Host, Asks, from); o != nil && !slices.Contains(o.Asks, ask) {
			o.Asks = append(o.Asks, ask)
		}
	}
}

func (s *probe) allowed(policy, from string) {
	for rule := range strings.SplitSeq(policy, ";") {
		places := strings.Fields(rule)
		if len(places) == 0 || !strings.EqualFold(places[0], "connect-src") {
			continue
		}
		for _, place := range places[1:] {
			if _, rest, has := strings.Cut(place, "://"); has {
				place = rest
			}
			place, _, _ = strings.Cut(place, "/")
			place = strings.TrimPrefix(place, "*.")
			if domain.MatchString(place) {
				s.name(place, Allowed, from)
			}
		}
	}
}

func (s *probe) others(text, from string) {
	own := strings.ToLower(s.base.Hostname())
	put := func(host string, how How) { s.name(host, how, from) }
	for _, find := range []*regexp.Regexp{askedTo, aBackend} {
		for _, m := range find.FindAllStringSubmatch(text, -1) {
			put(m[1], Asks)
		}
	}
	for _, m := range elsewhere.FindAllStringSubmatch(text, -1) {
		if strings.EqualFold(m[1], "a") {
			put(m[2], Links)
		} else if !strings.Contains(m[0], "canonical") && !strings.Contains(m[0], "alternate") {
			put(m[2], Loads)
		}
	}
	for _, m := range anyHost.FindAllStringSubmatch(text, -1) {
		if hosting.Family(strings.ToLower(m[1])) == hosting.Family(own) {
			put(m[1], Kin)
		}
	}
}
