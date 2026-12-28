package hosting

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Host struct {
	Name    string   `json:"name"`
	IPs     []string `json:"ips"`
	Private bool     `json:"private"`
	Parties []Party  `json:"parties"`
	Unknown string   `json:"unknown"`
}

type Party struct {
	Name  string `json:"name"`
	Front bool   `json:"front"`
	Lent  bool   `json:"lent"`
	Why   string `json:"why"`
}

type Names interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupAddr(ctx context.Context, ip string) ([]string, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

var services = []struct {
	name   string
	front  bool
	names  *regexp.Regexp
	header string
}{
	{"Cloudflare", true, regexp.MustCompile(`(?i)cloudflare`), "Cf-Ray"},
	{"CloudFront", true, regexp.MustCompile(`(?i)\.cloudfront\.net$`), "X-Amz-Cf-Id"},
	{"Fastly", true, regexp.MustCompile(`(?i)fastly`), "X-Fastly-Request-Id"},
	{"Akamai", true, regexp.MustCompile(`(?i)akamai|\.edgekey\.net$|\.edgesuite\.net$`), "X-Akamai-Request-Id"},
	{"Imperva", true, regexp.MustCompile(`(?i)incapsula|incapdns|imperva`), "X-Iinfo"},
	{"Sucuri", true, regexp.MustCompile(`(?i)sucuri`), "X-Sucuri-Id"},
	{"Bunny", true, regexp.MustCompile(`(?i)\.b-cdn\.net$|bunnyinfra|bunnyway`), "Cdn-Pullzone"},
	{"Azure Front Door", true, regexp.MustCompile(`(?i)\.azurefd\.net$|\.azureedge\.net$`), "X-Azure-Ref"},
	{"Vercel", false, regexp.MustCompile(`(?i)vercel`), "X-Vercel-Id"},
	{"Netlify", false, regexp.MustCompile(`(?i)netlify`), "X-Nf-Request-Id"},
	{"GitHub", false, regexp.MustCompile(`(?i)\.github\.(io|com)$|^github,`), "X-Github-Request-Id"},
	{"Google", false, regexp.MustCompile(`(?i)\.1e100\.net$|\.googlehosted\.com$|\.run\.app$`), ""},
	{"AWS load balancer", true, regexp.MustCompile(`(?i)\.elb\.([\w-]+\.)?amazonaws\.com$`), ""},
	{"AWS, API Gateway or Lambda", false, regexp.MustCompile(`(?i)\.(execute-api|lambda-url)\.`), "X-Amzn-Requestid"},
}

func Look(ctx context.Context, names Names, hosts []string) map[string]Host {
	r, turns := map[string]Host{}, make(chan struct{}, 8)
	var wait sync.WaitGroup
	var mu sync.Mutex
	for _, h := range hosts {
		wait.Add(1)
		go func() {
			defer wait.Done()
			turns <- struct{}{}
			defer func() { <-turns }()
			ctx, done := context.WithTimeout(ctx, 8*time.Second)
			defer done()
			x := look(ctx, names, h)
			mu.Lock()
			r[h] = x
			mu.Unlock()
		}()
	}
	wait.Wait()
	return r
}

func look(ctx context.Context, names Names, name string) Host {
	h := Host{Name: name, IPs: []string{}, Parties: []Party{}}
	ips, err := names.LookupHost(ctx, name)
	if err != nil || len(ips) == 0 {
		h.Unknown = "the name leads nowhere now"
		return h
	}
	slices.SortStableFunc(ips, func(x, y string) int { return strings.Count(x, ":") - strings.Count(y, ":") })
	h.IPs = ips
	first, err := netip.ParseAddr(ips[0])
	if err != nil {
		h.Unknown = "its address is not understood"
		return h
	}
	if h.Private = !public(first); h.Private {
		return h
	}
	alias, _ := names.LookupCNAME(ctx, name)
	backs, _ := names.LookupAddr(ctx, ips[0])
	owner := ownerOf(ctx, names, first)
	for i, clue := range append([]string{owner, alias}, backs...) {
		clue = strings.TrimSuffix(clue, ".")
		why := "its name leads to " + clue
		if i == 0 {
			why = "its address belongs to " + owner
		}
		for _, s := range services {
			if clue != "" && s.names.MatchString(clue) {
				h.Parties = append(h.Parties, Party{s.name, s.front, !s.front, why})
				return h
			}
		}
	}
	if owner == "" {
		h.Unknown = "whose its address is could not be found"
		return h
	}
	h.Parties = append(h.Parties, Party{Name: short(owner), Why: "its address belongs to " + owner})
	return h
}

func public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a)
}

func ownerOf(ctx context.Context, names Names, a netip.Addr) string {
	a = a.Unmap()
	zone, parts := ".origin.asn.cymru.com", []string{}
	if a.Is4() {
		for _, b := range a.As4() {
			parts = append(parts, fmt.Sprint(b))
		}
	} else {
		zone, parts = ".origin6.asn.cymru.com", strings.Split(strings.ReplaceAll(a.StringExpanded(), ":", ""), "")
	}
	slices.Reverse(parts)
	field := func(name string, n int) string {
		texts, err := names.LookupTXT(ctx, name)
		if err != nil || len(texts) == 0 {
			return ""
		}
		all := strings.Split(texts[0], "|")
		return strings.TrimSpace(all[min(n, len(all)-1)])
	}
	number, _, _ := strings.Cut(field(strings.Join(parts, ".")+zone, 0), " ")
	if number == "" {
		return ""
	}
	owner := field("AS"+number+".asn.cymru.com", 4)
	if _, name, ok := strings.Cut(owner, " - "); ok {
		owner = name
	}
	if i := strings.LastIndex(owner, ", "); i > 0 && len(owner)-i == 4 {
		owner = owner[:i]
	}
	return owner
}

var company = regexp.MustCompile(`(?i),? (inc|llc|ltd|limited|gmbh|s\.?a\.?u?|s\.?l\.?u?|corp|corporation|b\.?v|ag|sas|se|co)\.?$|\.com, inc\.$`)

func short(owner string) string { return company.ReplaceAllString(owner, "") }

func (h Host) Through(marks map[string]bool) Host {
	h.Parties = slices.Clone(h.Parties)
	for _, s := range services {
		if s.header == "" || !marks[s.header] || slices.ContainsFunc(h.Parties, func(p Party) bool { return p.Name == s.name }) {
			continue
		}
		h.Parties = append(h.Parties, Party{s.name, s.front, !s.front, "its answers carry " + s.header})
	}
	return h
}

func (h Host) Another() string {
	for _, p := range h.Parties {
		if p.Front || p.Lent {
			return p.Name
		}
	}
	return ""
}

func (h Host) Says() string {
	switch {
	case h.Private:
		return "on a private network"
	case len(h.Parties) == 0:
		return h.Unknown
	case h.Parties[0].Front:
		return "behind " + h.Parties[0].Name
	}
	return "on " + h.Parties[0].Name
}

var _ Names = (*net.Resolver)(nil)
