package web

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type Entrance struct {
	Port       string   `json:"port"`
	Scheme     string   `json:"scheme"`
	Open       bool     `json:"open"`
	State      int      `json:"state"`
	Goes       string   `json:"goes"`
	Encryption string   `json:"encryption"`
	Issuer     string   `json:"issuer"`
	Until      string   `json:"until"`
	Days       int      `json:"days"`
	Invalid    string   `json:"invalid"`
	Says       []string `json:"says"`
}

func (s *probe) entrances() (r []Entrance) {
	port := cmp.Or(s.base.Port(), map[string]string{"http": "80", "https": "443"}[s.base.Scheme])
	all := [][2]string{{s.base.Scheme, port}}
	if s.published {
		all = append(all, [2]string{"http", "80"}, [2]string{"https", "443"})
	}
	for _, x := range all {
		if !slices.ContainsFunc(r, func(e Entrance) bool { return e.Port == x[1] }) {
			r = append(r, s.entrance(x[0], x[1]))
		}
	}
	slices.SortFunc(r, func(x, y Entrance) int { return cmp.Or(len(x.Port)-len(y.Port), strings.Compare(x.Port, y.Port)) })
	return r
}

func (s *probe) entrance(scheme, port string) Entrance {
	e := Entrance{Port: port, Scheme: scheme, Says: []string{}}
	ctx, done := context.WithTimeout(s.ctx, 10*time.Second)
	defer done()
	u := url.URL{Scheme: scheme, Host: net.JoinHostPort(s.base.Hostname(), port), Path: "/"}
	req, err := http.NewRequestWithContext(ctx, "HEAD", u.String(), nil)
	if err != nil {
		return e
	}
	req.Header.Set("User-Agent", "Hierax")
	if s.op.Pause > 0 {
		time.Sleep(s.op.Pause)
	}
	s.n++
	res, err := s.cli.Do(req)
	if err != nil {
		var bad *tls.CertificateVerificationError
		var connecting *net.OpError
		if errors.As(err, &bad) {
			e.Open, e.Invalid = true, whyNot(bad.Err)
			if len(bad.UnverifiedCertificates) > 0 {
				e.certificate(bad.UnverifiedCertificates[0])
			}
		} else {
			e.Open = ctx.Err() == nil && !(errors.As(err, &connecting) && connecting.Op == "dial")
		}
		return e
	}
	res.Body.Close()
	e.Open, e.State = true, res.StatusCode
	if l, err := res.Location(); err == nil {
		e.Goes = l.Scheme + "://" + l.Host
	}
	for _, name := range []string{"Server", "X-Powered-By"} {
		if v := res.Header.Get(name); v != "" && len(v) < 80 {
			e.Says = append(e.Says, v)
		}
	}
	if res.TLS != nil {
		e.Encryption = tls.VersionName(res.TLS.Version)
		e.certificate(res.TLS.PeerCertificates[0])
	}
	return e
}

func (e *Entrance) certificate(c *x509.Certificate) {
	e.Issuer = c.Issuer.CommonName
	if len(c.Issuer.Organization) > 0 {
		e.Issuer = c.Issuer.Organization[0]
	}
	e.Until, e.Days = c.NotAfter.Format(time.DateOnly), int(time.Until(c.NotAfter).Hours()/24)
}

func whyNot(err error) string {
	var name x509.HostnameError
	var signs x509.UnknownAuthorityError
	var other x509.CertificateInvalidError
	switch {
	case errors.As(err, &name):
		return "it is for another name"
	case errors.As(err, &signs):
		return "who signs it is not known"
	case errors.As(err, &other) && other.Reason == x509.Expired:
		return "it is out of date"
	}
	return "it is not valid"
}

func (e Entrance) Encrypts() bool {
	return e.Scheme == "https" || strings.HasPrefix(e.Goes, "https://")
}
