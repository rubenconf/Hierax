package network

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Written struct {
	Port, Site, Line string
	Times            int
}

var (
	saysPort = regexp.MustCompile(`(^|[^A-Za-z])[Pp]orts?([^a-z]|$)|[a-z]Ports?([^a-z]|$)|(^|[^A-Z])PORTS?([^A-Z]|$)`)
	aNumber  = regexp.MustCompile(`(?:^|[^\w.])(\d{4,5})(?:[^\w.]|$)`)
	inHost   = regexp.MustCompile(`["'][\w.\[\]:*-]*:(\d{4,5})["'/]`)
)

func PortsWritten(files []File) (r []Written) {
	for _, f := range files {
		above := false
		for i, l := range lines(f) {
			if commented.MatchString(l) || len(l) > 300 {
				continue
			}
			says := saysPort.MatchString(l)
			var found [][]string
			if says || above {
				found = aNumber.FindAllStringSubmatch(l, -1)
			}
			above = says && len(found) == 0
			for _, m := range append(found, inHost.FindAllStringSubmatch(l, -1)...) {
				if n, _ := strconv.Atoi(m[1]); n < 1024 || n > 65534 || n%1024 == 0 || n%1000 == 0 && !says {
					continue
				}
				at := slices.IndexFunc(r, func(w Written) bool { return w.Port == m[1] })
				if at < 0 {
					r, at = append(r, Written{Port: m[1], Site: site(f, i+1), Line: strings.TrimSpace(l)}), len(r)
				}
				r[at].Times++
			}
		}
	}
	slices.SortStableFunc(r, func(a, b Written) int { return b.Times - a.Times })
	return r
}
