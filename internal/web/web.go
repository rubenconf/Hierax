package web

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Route struct {
	Route       string   `json:"route"`
	Methods     []string `json:"methods"`
	Allows      []string `json:"allows"`
	State       int      `json:"state"`
	Format      string   `json:"format"`
	Reading     string   `json:"reading"`
	Origin      []string `json:"origin"`
	Group       string   `json:"group"`
	Names       []string `json:"names"`
	Destination string   `json:"destination"`
	SeenIn      []string `json:"seenIn"`
}

type Result struct {
	URL       string          `json:"url"`
	Routes    []Route         `json:"routes"`
	Requests  int             `json:"requests"`
	Notices   []string        `json:"notices"`
	Entrances []Entrance      `json:"entrances"`
	Others    []Other         `json:"others"`
	Marks     map[string]bool `json:"-"`
	Keys      []Key           `json:"keys"`
	Maps      []string        `json:"maps"`
	Lacks     []string        `json:"lacks"`
}

type Options struct {
	Pause    time.Duration
	Stealth  bool
	Progress func(string)
}

const (
	maxRequests = 600
	maxBody     = 3 << 20
	maxFailures = 8
	maxScripts  = 60
	fewScripts  = 20
	maxListed   = 60

	publishedPause = 200 * time.Millisecond
)

var risky = regexp.MustCompile(`(?i)(delete|destroy|remove|drop|logout|salir|signout|reset|truncate|purge|clear|flush|borra|elimina|vacia|cancel|run|exec|cron|migrate|seed|install|deploy|restart|shutdown|enviar|send|pay|pagar)`)

var (
	common = strings.Fields(`api api/v1 api/v2 api/users api/user api/usuarios api/v1/users api/orders api/pedidos api/products api/productos
		api/export api/v1/export api/test api/debug api/admin api/config api/status api/health api/login api/me admin administrator panel dashboard login register
		users user usuarios export exports import test tests debug status health healthz metrics info old backup backups tmp temp dev staging
		config settings upload uploads files documentos docs swagger graphql phpmyadmin adminer telescope horizon log-viewer pulse _debugbar/open
		index.php test.php admin.php login.php config.php db.php upload.php old.php prueba.php export.php api.php server-status`)
	docs  = []string{"/openapi.json", "/swagger.json", "/api-docs", "/api/documentation", "/docs/api.json"}
	files = map[string]func([]byte) bool{
		"/.env": isEnv, "/.env.backup": isEnv, "/.env.old": isEnv, "/.env.local": isEnv, "/.env.production": isEnv, "/public/.env": isEnv,
		"/.git/HEAD":                func(b []byte) bool { return strings.HasPrefix(string(b[:min(len(b), 5)]), "ref: ") },
		"/composer.json":            holds(`"require"`),
		"/composer.lock":            holds(`"packages"`),
		"/storage/logs/laravel.log": holds("local.", "production.", "Stack trace"),
		"/phpinfo.php":              holds("phpinfo()", "PHP Version"),
		"/info.php":                 holds("phpinfo()", "PHP Version"),
		"/backup.sql":               holds("CREATE TABLE", "INSERT INTO"),
		"/dump.sql":                 holds("CREATE TABLE", "INSERT INTO"),
		"/database.sql":             holds("CREATE TABLE", "INSERT INTO"),
	}
	envLine = regexp.MustCompile(`(?m)^\s*(?:export\s+)?[A-Z][A-Z0-9_]*\s*=`)
	listed  = regexp.MustCompile(`(?im)^\s*(?:dis)?allow:\s*(/[^\s$]+)|<loc>\s*([^<\s]+)\s*</loc>`)
	tokens  = regexp.MustCompile(`[A-Za-z0-9+/=_-]{16,}`)
)

func isEnv(b []byte) bool {
	return envLine.Match(b) && !strings.Contains(strings.ToLower(string(b[:min(len(b), 300)])), "<html")
}

func holds(texts ...string) func([]byte) bool {
	return func(b []byte) bool {
		return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(string(b), t) })
	}
}

type response struct {
	state       int
	kind        string
	payload     []byte
	allows      []string
	headers     http.Header
	destination string
}

type probe struct {
	ctx      context.Context
	cli      *http.Client
	base     *url.URL
	op       Options
	n        int
	failures int
	invents  []fingerprint
	marks    map[string]bool
	named    []Other
	given    []Key

	published bool
}

type fingerprint struct {
	cls   string
	state int
	kind  string
	rest  [32]byte
	span  int
}

func Local(ip net.IP) bool { return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() }

func newProbe(ctx context.Context, destination string, op Options) (*probe, error) {
	if !strings.Contains(destination, "://") {
		destination = "http://" + destination
	}
	u, err := url.Parse(destination)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("the address is not valid; example: http://localhost:8000")
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil {
		return nil, fmt.Errorf("server %s was not found", u.Hostname())
	}
	local := !slices.ContainsFunc(ips, func(a net.IPAddr) bool { return !Local(a.IP) })
	tr := &http.Transport{
		Proxy:           nil,
		DialContext:     (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: local},
	}
	if !local || op.Stealth {
		op.Pause = max(op.Pause, publishedPause)
	}
	return &probe{marks: map[string]bool{}, ctx: ctx, base: u, op: op, published: !local, cli: &http.Client{
		Transport: tr, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

var errLimit = errors.New("limit")

func (s *probe) send(method, route string) (*response, error) {
	if s.n >= maxRequests || s.failures >= maxFailures {
		return nil, errLimit
	}
	if s.n > 0 && s.op.Pause > 0 {
		select {
		case <-s.ctx.Done():
		case <-time.After(s.op.Pause):
		}
	}
	s.n++
	u := *s.base
	u.Path, u.RawPath = route, ""
	req, err := http.NewRequestWithContext(s.ctx, method, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Hierax")
	res, err := s.cli.Do(req)
	if err != nil {
		if s.ctx.Err() != nil {
			return nil, s.ctx.Err()
		}
		s.failures++
		return nil, err
	}
	defer res.Body.Close()
	for name := range res.Header {
		s.marks[name] = true
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if res.StatusCode >= 500 {
		s.failures++
	} else {
		s.failures = 0
	}
	r := &response{state: res.StatusCode, kind: strings.TrimSpace(strings.Split(res.Header.Get("Content-Type"), ";")[0]), payload: b, headers: res.Header}
	for _, m := range strings.Split(strings.Join(res.Header.Values("Allow"), ","), ",") {
		if m = strings.ToUpper(strings.TrimSpace(m)); m != "" {
			r.allows = append(r.allows, m)
		}
	}
	if l, err := res.Location(); err == nil {
		l.RawQuery, l.Fragment, l.User = "", "", nil
		r.destination = l.String()
		if l.Host == s.base.Host {
			r.destination = l.Path
		}
	}
	return r, nil
}

func cls(route string) string {
	switch {
	case strings.HasPrefix(route, "/api/"), strings.HasPrefix(route, "/admin/"):
		return strings.SplitN(route, "/", 3)[1]
	case strings.HasPrefix(route, "/."):
		return "."
	case strings.HasSuffix(route, ".php"):
		return "php"
	}
	return ""
}

func fingerprintOf(r *response, route string) fingerprint {
	t := strings.ReplaceAll(string(r.payload), strings.TrimPrefix(route, "/"), "")
	t = tokens.ReplaceAllString(t, "")
	return fingerprint{cls(route), r.state, r.kind, sha256.Sum256([]byte(t + "\x00" + strings.ReplaceAll(r.destination, route, ""))), len(t)}
}

func (s *probe) madeUp(r *response, route string) bool {
	if r.state == 404 || r.state == 410 {
		return true
	}
	h := fingerprintOf(r, route)
	return slices.ContainsFunc(s.invents, func(x fingerprint) bool {
		if x.cls != h.cls || x.state != h.state || x.kind != h.kind {
			return false
		}
		d := x.span - h.span
		return x.rest == h.rest || (h.kind == "text/html" && x.span > 500 && max(d, -d)*100 <= x.span)
	})
}

const Unread = "it seems to be there; its content was not read"

func (s *probe) isThere(r *response, route string) bool {
	if r.kind == "text/html" {
		return false
	}
	other, err := s.send("HEAD", path.Join(path.Dir(route), random()+path.Ext(route)))
	return err == nil && (other.state != r.state || other.kind != r.kind)
}

func reading(e int) string {
	switch {
	case e == 0:
		return "not requested"
	case e < 300:
		return "answers"
	case e < 400:
		return "redirects"
	case e == 401 || e == 403:
		return "asks for permission; it probably exists"
	case e == 405:
		return "exists with another method"
	case e >= 500:
		return "fails when requested"
	}
	return "answers with an error"
}

func random() string { b := make([]byte, 9); rand.Read(b); return hex.EncodeToString(b) }

func Analyze(ctx context.Context, destination string, op Options) (*Result, error) {
	s, err := newProbe(ctx, destination, op)
	if err != nil {
		return nil, err
	}
	return s.analyze()
}

func (s *probe) analyze() (*Result, error) {
	defer s.cli.CloseIdleConnections()
	c := &crawl{probe: s, res: &Result{URL: s.base.String()}, start: cmp.Or(s.base.Path, "/"), routes: map[string]*Route{}}
	if err := c.run(); err != nil {
		return nil, err
	}
	return c.res, nil
}

func clean(r string) string {
	r, _, _ = strings.Cut(r, "?")
	r, _, _ = strings.Cut(r, "#")
	if !strings.HasPrefix(r, "/") || strings.HasPrefix(r, "//") || len(r) > 200 {
		return ""
	}
	r = path.Clean(r)
	if isStatic.MatchString(r) {
		return ""
	}
	return r
}
