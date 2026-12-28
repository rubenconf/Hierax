package containers

import (
	"net"
	"net/netip"
	"slices"
	"strings"
)

const About = "≈ "

func (s *System) Estimated() *System {
	r := *s
	r.Networks, r.Containers = slices.Clone(s.Networks), slices.Clone(s.Containers)
	var taken []netip.Prefix
	for _, n := range r.Networks {
		if p, is := n.prefix(); is {
			taken = append(taken, p)
		}
	}
	free := freeRanges(taken)
	for i := range r.Networks {
		n := &r.Networks[i]
		if n.Physical || n.Cluster {
			continue
		}
		if len(n.Ranges) == 0 && len(free) > 0 {
			n.Ranges, n.Guess, free = []string{free[0].String()}, true, free[1:]
		}
		p, is := n.prefix()
		if !is {
			continue
		}
		n.measure(p)
		r.example(*n, p)
	}
	return &r
}

func (n Network) prefix() (netip.Prefix, bool) {
	for _, r := range n.Ranges {
		if p, err := netip.ParsePrefix(r); err == nil && p.Addr().Is4() && p.Bits() > 0 && p.Bits() < 31 {
			return p.Masked(), true
		}
	}
	return netip.Prefix{}, false
}

func freeRanges(taken []netip.Prefix) (free []netip.Prefix) {
	add := func(second, third byte, bits int) {
		p := netip.PrefixFrom(netip.AddrFrom4([4]byte{map[bool]byte{true: 172, false: 192}[bits == 16], second, third}), bits)
		if !slices.ContainsFunc(taken, p.Overlaps) {
			free = append(free, p)
		}
	}
	for second := 18; second < 32; second++ {
		add(byte(second), 0, 16)
	}
	for third := 0; third < 256; third += 16 {
		add(168, byte(third), 20)
	}
	return free
}

func (n *Network) measure(p netip.Prefix) {
	n.Mask, n.Room = net.IP(net.CIDRMask(p.Bits(), 32)).String(), 1<<(32-p.Bits())-2
	if n.Gateway == "" {
		n.Gateway = p.Addr().Next().String()
	}
}

func (s *System) example(n Network, p netip.Prefix) {
	used := map[string]bool{n.Gateway: true}
	for _, c := range s.Containers {
		for _, f := range c.Fixed {
			used[f.Address] = used[f.Address] || f.Network == n.Name
		}
	}
	next := p.Addr().Next()
	if from, err := netip.ParsePrefix(n.from); err == nil && p.Contains(from.Addr()) {
		next = from.Masked().Addr()
	}
	for i := range s.Containers {
		c := &s.Containers[i]
		if !slices.Contains(c.Networks, n.Name) || slices.ContainsFunc(c.Fixed, func(f Fixed) bool { return f.Network == n.Name }) {
			continue
		}
		for used[next.String()] || next == p.Addr() {
			next = next.Next()
		}
		if !p.Contains(next.Next()) {
			return
		}
		used[next.String()] = true
		c.Fixed = append(slices.Clone(c.Fixed), Fixed{Network: n.Name, Address: next.String(), Guess: true})
	}
}

func (n Network) Said() []string {
	if !n.Guess {
		return n.Ranges
	}
	return []string{About + strings.Join(n.Ranges, ", ")}
}
