package drawing

import (
	"slices"
	"strings"

	"hierax/internal/calls"
)

type wiring struct {
	piece   map[string]string
	flows   map[[2]string]*Flow
	order   [][2]string
	creates []creation
	visited map[*calls.Function]bool
}

type creation struct{ from, to, name, site string }

func (h *Facts) connect(d *Drawing) {
	g := h.program
	w := &wiring{piece: g.pieceOfClass(d.Nodes), flows: map[[2]string]*Flow{}, visited: map[*calls.Function]bool{}}
	h.keepJourneys(d, w.piece)
	for _, isStartup := range []bool{true, false} {
		for _, x := range h.order {
			if t, found := g.startups[x]; found && (t.Kind == "startup" || !isStartup) {
				w.enter(t.F)
			}
			if f := g.functions[x]; f != nil && !isStartup && g.loose(f) {
				w.enter(f)
			}
		}
	}
	w.recordCreations()
	d.Flows = []Flow{}
	for _, k := range w.order {
		f := w.flows[k]
		f.Carries = strings.Join(f.Evidence[:min(2, len(f.Evidence))], ", ")
		d.Flows = append(d.Flows, *f)
	}
	levels(d)
	d.Flows = append(d.Flows, g.shared(w.piece)...)
	d.Flows = append(d.Flows, w.jumps(d.Journeys)...)
}

func (g *program) pieceOfClass(nodes []Node) map[string]string {
	piece := map[string]string{}
	for _, n := range nodes {
		for _, r := range n.Refs {
			if c := g.classes[r]; c != "" && piece[c] == "" {
				piece[c] = n.ID
			}
		}
	}
	return piece
}

func (h *Facts) keepJourneys(d *Drawing, piece map[string]string) {
	kept := []Journey{}
	for _, r := range d.Journeys {
		d.Discarded += h.program.arrange(&r, func(class string) string { return piece[class] })
		if len(r.Steps) > 1 {
			r.Name, r.Summary, r.Starts = limit(r.Name, 60), limit(r.Summary, 500), h.list[r.When].Text
			kept = append(kept, r)
		}
	}
	d.Journeys = kept
}

func (w *wiring) enter(f *calls.Function) {
	if w.visited[f] {
		return
	}
	w.visited[f] = true
	for _, l := range f.CallsTo {
		from, to := w.piece[f.Owner], w.piece[l.To.Owner]
		if matters(l.To) && l.To.Creates() {
			w.creates = append(w.creates, creation{from, to, l.To.Short(), l.Site})
		} else if matters(l.To) {
			w.record(from, to, l.To.Short(), l.Site)
		}
		w.enter(l.To)
	}
}

func (w *wiring) record(from, to, name, site string) {
	if from == "" || to == "" || from == to {
		return
	}
	k := [2]string{from, to}
	if w.flows[k] == nil {
		w.flows[k] = &Flow{From: from, To: to, Seen: true, Evidence: []string{}}
		w.order = append(w.order, k)
	}
	if f := w.flows[k]; !slices.Contains(f.Evidence, name) {
		f.Evidence, f.Sites = append(f.Evidence, name), append(f.Sites, site)
	}
}

func (w *wiring) recordCreations() {
	isUsed := map[string]bool{}
	for _, k := range w.order {
		isUsed[k[1]] = true
	}
	for _, c := range w.creates {
		if !isUsed[c.to] {
			w.record(c.from, c.to, c.name, c.site)
		}
	}
}

func (w *wiring) jumps(journeys []Journey) (r []Flow) {
	for _, j := range journeys {
		for _, p := range j.Steps {
			k := [2]string{p.CameFrom, p.Node}
			if w.flows[k] != nil || p.CameFrom == "" || p.Node == "" || p.CameFrom == p.Node {
				continue
			}
			w.flows[k] = &Flow{From: p.CameFrom, To: p.Node, Seen: true, Skips: true, Secondary: true, Evidence: []string{}}
			r = append(r, *w.flows[k])
		}
	}
	return r
}
