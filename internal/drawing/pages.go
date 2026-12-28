package drawing

import (
	"cmp"
	"fmt"
	"path"
	"slices"

	"hierax/internal/code"
)

const (
	pagesShown  = 8
	fieldsShown = 5
)

func (h *Facts) pageNode(file string) Node {
	fields := h.fieldsOf(file)
	parts := append([]string{}, fields[:min(len(fields), fieldsShown)]...)
	if len(fields) > fieldsShown {
		parts = append(parts[:fieldsShown-1], fmt.Sprintf("%d more", len(fields)-fieldsShown+1))
	}
	name := path.Base(file)
	if slices.ContainsFunc(h.pages, func(p code.Page) bool { return p.File == file }) {
		name = code.PageName(file)
	}
	return Node{ID: "from-" + file, Kind: "screen", Name: crop(name), What: file, Parts: parts, Refs: []string{}, Evidence: []Fact{{Text: file, Site: file}}, Weight: 1}
}

func (h *Facts) fieldsOf(file string) []string {
	if i := slices.IndexFunc(h.pages, func(p code.Page) bool { return p.File == file }); i >= 0 {
		return h.pages[i].Fields
	}
	return nil
}

func (h *Facts) written(rs []Request) int {
	if slices.ContainsFunc(rs, func(q Request) bool {
		return q.Method != "GET" && slices.ContainsFunc(q.From, func(f string) bool { return len(h.fieldsOf(f)) > 0 })
	}) {
		return 1
	}
	return 0
}

func (b *system) pages(all []Area) {
	asks := map[string]int{}
	for _, a := range all {
		for _, q := range a.Requests {
			for _, f := range q.From {
				if q.Method != "GET" && len(b.facts.fieldsOf(f)) > 0 {
					asks[f] += 100
				}
				asks[f]++
			}
		}
	}
	files, rooms := map[int][]string{}, []int{}
	for f := range asks {
		i := b.where(f)
		if files[i] == nil {
			rooms = append(rooms, i)
		}
		files[i] = append(files[i], f)
	}
	slices.Sort(rooms)
	for _, i := range rooms {
		slices.SortFunc(files[i], func(x, y string) int { return cmp.Or(asks[y]-asks[x], cmp.Compare(x, y)) })
		shown := files[i]
		if len(shown) > pagesShown {
			shown = shown[:pagesShown-1]
		}
		for _, f := range shown {
			b.page[f] = "from-" + f
			b.put(i, atScreens, b.facts.pageNode(f))
		}
		if rest := files[i][len(shown):]; len(rest) > 0 {
			n := Node{ID: fmt.Sprint("pages-", i), Kind: "screen", Name: fmt.Sprintf("%d more pages", len(rest)), Parts: []string{}, Refs: []string{}, Evidence: []Fact{}, Weight: 1}
			for _, f := range rest {
				b.page[f] = n.ID
				n.Evidence = append(n.Evidence, Fact{Text: path.Base(f), Site: f})
				n.Inside = append(n.Inside, b.facts.pageNode(f))
			}
			b.put(i, atScreens, n)
		}
	}
}
