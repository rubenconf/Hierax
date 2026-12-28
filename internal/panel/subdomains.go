package panel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"hierax/internal/hosting"
)

func (p *Panel) FindSubdomains(ctx context.Context, server string) (string, error) {
	domain := hosting.Family(strings.TrimSpace(server))
	if domain == "" {
		return "", errors.New("an address has no subdomains: they hang from a name, like shop.com")
	}
	p.mu.Lock()
	turn, known := p.turn, []string{server}
	for _, o := range p.status.Others {
		known = append(known, o.Host)
	}
	p.mu.Unlock()
	d, err := hosting.Subdomains(ctx, p.registers, p.names, domain, known)
	if err != nil {
		return "", err
	}
	p.change(turn, func(e *status) {
		e.Domains = append(slices.DeleteFunc(slices.Clone(e.Domains), func(x hosting.Domain) bool { return x.Name == domain }), *d)
	})
	return subdomainsText(d), nil
}

func subdomainsText(d *hosting.Domain) string {
	var b strings.Builder
	fmt.Fprintf(&b, "NAMES UNDER %s, according to the public registers of certificates and the DNS: %d. None was visited\n", d.Name, len(d.Names))
	for _, x := range d.Names {
		says := map[string]string{"public": strings.Join(x.IPs, ", "), "private": "an address of a private network, told by the public DNS", "gone": "it leads nowhere now"}[x.Kind]
		fmt.Fprintf(&b, "- %s: %s\n", x.Name, says)
	}
	for _, n := range d.Notes {
		fmt.Fprintf(&b, "- %s\n", n)
	}
	b.WriteString("A name without a certificate of its own does not appear.\n")
	return b.String()
}
