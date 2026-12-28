package network

import "net/netip"

func kindOf(ip string) string {
	a, err := netip.ParseAddr(ip)
	switch {
	case err != nil:
		return ""
	case a.IsLoopback():
		return "this"
	case a.IsLinkLocalUnicast():
		return "link"
	case a.IsPrivate() || shared.Contains(a):
		return "private"
	case a.IsUnspecified() || a.IsMulticast():
		return ""
	}
	return "public"
}

var shared = netip.MustParsePrefix("100.64.0.0/10")
