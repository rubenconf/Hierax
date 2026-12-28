package advisories

import (
	"cmp"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var severities = []string{"critical", "high", "moderate", "low", ""}

func (a *advisory) severity() string {
	switch s := strings.ToLower(a.Database.Severity); s {
	case "critical", "high", "moderate", "low":
		return s
	case "medium":
		return "moderate"
	}
	for _, s := range a.Severity {
		if s.Type != "CVSS_V3" {
			continue
		}
		switch n := score(s.Score); {
		case n >= 9:
			return "critical"
		case n >= 7:
			return "high"
		case n >= 4:
			return "moderate"
		case n > 0:
			return "low"
		}
	}
	return ""
}

func score(vector string) float64 {
	v := map[string]string{}
	for _, x := range strings.Split(vector, "/") {
		k, value, _ := strings.Cut(x, ":")
		v[k] = value
	}
	weights := map[string]float64{
		"AV:N": .85, "AV:A": .62, "AV:L": .55, "AV:P": .2, "AC:L": .77, "AC:H": .44, "UI:N": .85, "UI:R": .62,
		"PR:N": .85, "PR:L": .62, "PR:H": .27, "C:H": .56, "C:L": .22, "I:H": .56, "I:L": .22, "A:H": .56, "A:L": .22,
	}
	w := func(k string) float64 { return weights[k+":"+v[k]] }
	changed, privileges := v["S"] == "C", w("PR")
	if changed && v["PR"] == "L" {
		privileges = .68
	} else if changed && v["PR"] == "H" {
		privileges = .5
	}
	base := 1 - (1-w("C"))*(1-w("I"))*(1-w("A"))
	impact, factor := 6.42*base, 1.0
	if changed {
		impact, factor = 7.52*(base-.029)-3.25*math.Pow(base-.02, 15), 1.08
	}
	if impact <= 0 {
		return 0
	}
	total := min(factor*(impact+8.22*w("AV")*w("AC")*privileges*w("UI")), 10)
	return math.Ceil(math.Round(total*100000)/10000) / 10
}

var numbers = regexp.MustCompile(`\d+`)

func compare(a, b string) int {
	x, y := numbers.FindAllString(a, -1), numbers.FindAllString(b, -1)
	for i := range max(len(x), len(y)) {
		n := func(s []string) (n int) {
			if i < len(s) {
				n, _ = strconv.Atoi(s[i])
			}
			return n
		}
		if c := cmp.Compare(n(x), n(y)); c != 0 {
			return c
		}
	}
	return 0
}
