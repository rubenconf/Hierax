package drawing

import (
	"cmp"
	"slices"
	"strings"

	"hierax/internal/containers"
)

type lane struct {
	nets  []string
	order float64
	rooms []int
}

func lanes(s *containers.System, nets [][]string) (r []lane) {
	number := map[string]int{}
	if s != nil {
		for i, n := range s.Networks {
			number[n.Name] = i
		}
	}
	for i, on := range nets {
		on = slices.Clone(on)
		slices.SortFunc(on, func(m, n string) int { return number[m] - number[n] })
		j := slices.IndexFunc(r, func(l lane) bool { return slices.Equal(l.nets, on) })
		if j < 0 {
			l := lane{nets: on, order: float64(len(number))}
			if len(on) > 0 {
				l.order = 0
			}
			for _, n := range on {
				l.order += float64(number[n]) / float64(len(on))
			}
			j, r = len(r), append(r, l)
		}
		r[j].rooms = append(r[j].rooms, i)
	}
	slices.SortStableFunc(r, func(x, y lane) int { return cmp.Compare(x.order, y.order) })
	return r
}

func groundOf(s *containers.System, nets []string, howMany int) Zone {
	z := Zone{Name: strings.Join(nets, " + "), Nets: []int{}, Says: []string{}}
	if z.Name == "default" {
		z.Name = "default network"
	}
	for i, n := range s.Networks {
		if !slices.Contains(nets, n.Name) {
			continue
		}
		z.Nets = append(z.Nets, i)
		z.Says, z.Ranges = append(z.Says, n.Said()...), append(z.Ranges, strings.Join(n.Said(), ", "))
		if n.Internal || n.Physical || n.External || n.Closed {
			said := map[bool]string{true: "no talking between them"}[n.Closed]
			z.Says = append(z.Says, cmp.Or(said, networkSaid(n)))
		}
	}
	z.Says = append(z.Says, plural(howMany, "container"))
	return z
}
