package docs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	directory = "https://api.apis.guru/v2/"
	npm       = "https://registry.npmjs.org/"
	pypi      = "https://pypi.org/pypi/"
	biggest   = 40 << 20
	pause     = 400 * time.Millisecond
)

var (
	usualPlaces = []string{"/openapi.json", "/swagger.json", "/openapi.yaml", "/v3/api-docs", "/swagger/v1/swagger.json", "/api-docs"}

	errNotListed = errors.New("its documentation is not in the public directory")
	errNotThere  = errors.New("it does not publish its documentation in the usual places")
	errNotPublic = errors.New("not a public address")
)

type Library struct {
	client               *http.Client
	directory, npm, pypi string
	scheme               string
	pause                time.Duration
}

func Public() *Library {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: onlyPublic}
	return &Library{directory: directory, npm: npm, pypi: pypi, scheme: "https", pause: pause,
		client: &http.Client{Timeout: time.Minute, Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second}}}
}

func onlyPublic(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil {
		return errNotPublic
	}
	if ip := at.Addr().Unmap(); !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return errNotPublic
	}
	return nil
}

func (l *Library) get(ctx context.Context, address string) ([]byte, error) {
	from, err := url.Parse(address)
	if err != nil || from.Scheme != l.scheme {
		return nil, errNotPublic
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	client := *l.client
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != from.Host || r.URL.Scheme != from.Scheme || len(via) > 3 {
			return errors.New("it sends to another address")
		}
		return nil
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s does not answer", from.Host)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", from.Host, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, biggest+1))
	if err == nil && len(b) > biggest {
		err = errors.New("its documentation is too big")
	}
	return b, err
}

func (l *Library) getJSON(ctx context.Context, address string, into any) error {
	b, err := l.get(ctx, address)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

type listed struct {
	Info struct {
		Origin []struct{ URL string } `json:"x-origin"`
	}
	Updated    time.Time
	SwaggerURL string
}

func (l *Library) OfAPI(ctx context.Context, host string) (*Sheet, error) {
	var all struct{ Data []string }
	if err := l.getJSON(ctx, l.directory+"providers.json", &all); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all.Data, func(d string) bool { return host == d || strings.HasSuffix(host, "."+d) })
	if i < 0 {
		return nil, errNotListed
	}
	var provider struct{ APIs map[string]listed }
	if err := l.getJSON(ctx, l.directory+url.PathEscape(all.Data[i])+".json", &provider); err != nil {
		return nil, err
	}
	found, is := oneOf(provider.APIs, all.Data[i], host)
	if !is {
		return nil, errNotListed
	}
	for _, o := range found.Info.Origin {
		if s := l.sheetAt(ctx, o.URL); s != nil {
			return s, nil
		}
	}
	s := l.sheetAt(ctx, found.SwaggerURL)
	if s == nil {
		return nil, errNotListed
	}
	s.Copied = found.Updated.Format(time.DateOnly)
	return s, nil
}

func oneOf(all map[string]listed, provider, host string) (listed, bool) {
	name, _, _ := strings.Cut(host, ".")
	for _, key := range []string{provider + ":" + name, provider} {
		if x, is := all[key]; is {
			return x, true
		}
	}
	for _, x := range all {
		return x, len(all) == 1
	}
	return listed{}, false
}

func (l *Library) sheetAt(ctx context.Context, address string) *Sheet {
	b, err := l.get(ctx, address)
	if err != nil {
		return nil
	}
	s := Read(string(b))
	if s != nil {
		s.From = address
	}
	return s
}

func (l *Library) Ask(ctx context.Context, host string) (*Sheet, error) {
	for i, place := range usualPlaces {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(l.pause):
			}
		}
		address := l.scheme + "://" + host + place
		if s := l.sheetAt(ctx, address); s != nil {
			return s, nil
		}
	}
	return nil, errNotThere
}
