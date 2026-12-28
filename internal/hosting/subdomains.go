package hosting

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
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Domain struct {
	Name  string   `json:"name"`
	Names []Sub    `json:"names"`
	Notes []string `json:"notes"`
}

type Sub struct {
	Name string   `json:"name"`
	IPs  []string `json:"ips"`
	Kind string   `json:"kind"`
}

var Registers = []string{"https://crt.sh/?output=json&q=%25.", "https://api.certspotter.com/v1/issuances?include_subdomains=true&expand=dns_names&domain="}

const (
	namesAsked  = 300
	registerMax = 24 << 20
)

var shared = regexp.MustCompile(`\.(supabase\.co|vercel\.app|netlify\.app|github\.io|pages\.dev|workers\.dev|herokuapp\.com|onrender\.com|fly\.dev|web\.app|firebaseapp\.com|azurewebsites\.net|amazonaws\.com|cloudfront\.net)$`)

var second = regexp.MustCompile(`\.(co|com|org|net|gob|gov|edu|ac)\.[a-z]{2}$`)

func Family(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	parts := strings.Split(host, ".")
	switch n := len(parts); {
	case net.ParseIP(host) != nil || n < 2 || slices.Contains(parts, ""):
		return ""
	case shared.MatchString(host):
		return host
	case n > 2 && second.MatchString(host):
		return strings.Join(parts[n-3:], ".")
	default:
		return strings.Join(parts[n-2:], ".")
	}
}

func Subdomains(ctx context.Context, registers []string, names Names, domain string, known []string) (*Domain, error) {
	type answer struct {
		text string
		err  error
	}
	answers := make([]answer, len(registers))
	var wait sync.WaitGroup
	for i, r := range registers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for range 2 {
				if answers[i].text, answers[i].err = read(ctx, r+url.QueryEscape(domain)); answers[i].err == nil {
					return
				}
			}
		}()
	}
	wait.Wait()
	d, failed := &Domain{Name: domain, Names: []Sub{}, Notes: []string{}}, 0
	found := strings.Join(known, " ")
	for i, a := range answers {
		if a.err != nil {
			failed++
			u, _ := url.Parse(registers[i])
			d.Notes = append(d.Notes, u.Hostname()+" did not answer: there can be more names.")
		}
		found += " " + a.text
	}
	if failed == len(registers) {
		return nil, errors.New("the registers of certificates did not answer. Try again in a while")
	}
	all, any := under(found, domain)
	if any {
		d.Notes = append(d.Notes, "A certificate for *."+domain+" covers any name, so there can be more.")
	}
	if len(all) > namesAsked {
		d.Notes = append(d.Notes, fmt.Sprintf("Only %d of the %d names were looked at.", namesAsked, len(all)))
		all = all[:namesAsked]
	}
	if ips, _ := names.LookupHost(ctx, fmt.Sprintf("none-%d.%s", time.Now().UnixNano(), domain)); len(ips) > 0 {
		d.Notes = append(d.Notes, "The DNS answers to any name here, so some of these may not exist.")
	}
	d.Names = resolve(ctx, names, all)
	return d, nil
}

func under(text, domain string) (all []string, any bool) {
	text = strings.ToLower(strings.ReplaceAll(text, `\n`, " "))
	other := func(c rune) bool { return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789-_.*", c) }
	for _, n := range strings.FieldsFunc(text, other) {
		n, star := strings.CutPrefix(n, "*.")
		any = any || star && n == domain
		if strings.HasSuffix(n, "."+domain) && !strings.HasPrefix(n, ".") && !strings.Contains(n, "*") {
			all = append(all, n)
		}
	}
	slices.Sort(all)
	return slices.Compact(all), any
}

func resolve(ctx context.Context, names Names, all []string) []Sub {
	r, turns := make([]Sub, len(all)), make(chan struct{}, 16)
	var wait sync.WaitGroup
	for i, n := range all {
		wait.Add(1)
		go func() {
			defer wait.Done()
			turns <- struct{}{}
			defer func() { <-turns }()
			ctx, done := context.WithTimeout(ctx, 6*time.Second)
			defer done()
			ips, _ := names.LookupHost(ctx, n)
			r[i] = Sub{Name: n, IPs: append([]string{}, ips...), Kind: "gone"}
			if len(ips) > 0 {
				r[i].Kind = "private"
			}
			if slices.ContainsFunc(ips, func(ip string) bool { a, err := netip.ParseAddr(ip); return err == nil && public(a) }) {
				r[i].Kind = "public"
			}
		}()
	}
	wait.Wait()
	order := []string{"public", "private", "gone"}
	slices.SortStableFunc(r, func(x, y Sub) int { return slices.Index(order, x.Kind) - slices.Index(order, y.Kind) })
	return r
}

func read(ctx context.Context, address string) (string, error) {
	ctx, done := context.WithTimeout(ctx, 35*time.Second)
	defer done()
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Hierax")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, registerMax))
	if err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK || !json.Valid(b) && len(b) < registerMax {
		return "", fmt.Errorf("it answered %d", res.StatusCode)
	}
	return string(b), nil
}
