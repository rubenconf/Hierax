package drawing

import (
	"slices"

	"hierax/internal/calls"
)

func (g *program) shared(piece map[string]string) (r []Flow) {
	for _, q := range g.queues {
		from, to := piece[q.From.Owner], piece[q.To.Owner]
		if from == "" || to == "" || from == to {
			continue
		}
		i := slices.IndexFunc(r, func(f Flow) bool { return f.From == from && f.To == to })
		if i < 0 {
			i = len(r)
			r = append(r, Flow{From: from, To: to, Carries: q.Name, Shared: true, Evidence: []string{}})
		}
		f := &r[i]
		f.Seen = f.Seen || !q.Unsure
		for _, x := range []struct {
			f    *calls.Function
			does string
			site string
		}{{q.From, "puts in ", q.Puts}, {q.To, "takes from ", q.Takes}} {
			if s := x.f.Name + "() " + x.does + q.Name; !slices.Contains(f.Evidence, s) {
				f.Evidence, f.Sites = append(f.Evidence, s), append(f.Sites, x.site)
			}
		}
	}
	return r
}
