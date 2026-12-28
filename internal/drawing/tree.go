package drawing

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"hierax/internal/calls"
)

const (
	insideShown   = 14
	treeLines     = 100
	foldersListed = 40
)

type owner struct {
	name, site string
	functions  []string
	onMap      bool
}

func (h *Facts) inventory() []owner {
	g, found := h.program, map[string]*owner{}
	for _, name := range slices.Sorted(maps.Keys(h.prints)) {
		p := h.prints[name]
		o := found[p.owner]
		if o == nil {
			o = &owner{name: p.owner, site: cmp.Or(g.sites[p.owner], p.site), onMap: h.classID(p.owner) != ""}
			found[p.owner] = o
		}
		o.functions = append(o.functions, strings.TrimPrefix(name, p.owner+".")+"  "+p.site)
	}
	r := []owner{}
	for _, o := range found {
		r = append(r, *o)
	}
	slices.SortFunc(r, func(a, b owner) int {
		return cmp.Or(cmp.Compare(fileOf(a.site), fileOf(b.site)), cmp.Compare(a.name, b.name))
	})
	return r
}

func (h *Facts) Tree(place string) (string, error) {
	if h.program == nil {
		return "", fmt.Errorf("the calls of this code are not followed: there are no classes to list")
	}
	all := h.inventory()
	if place != "" {
		var err error
		if all, err = find(all, place); err != nil {
			return "", err
		}
	}
	if len(all) == 1 {
		o := all[0]
		return fmt.Sprintf("%s  %s%s\n  %s\n", o.name, o.site, offMap(o), strings.Join(o.functions, "\n  ")), nil
	}
	folders := map[string][]owner{}
	for _, o := range all {
		folder := path.Dir(fileOf(o.site))
		folders[folder] = append(folders[folder], o)
	}
	open, collapsed := folders, lines(folders) > treeLines
	for deep := 12; collapsed && deep > 0; deep-- {
		open = map[string][]owner{}
		for folder, os := range folders {
			parts := strings.Split(folder, "/")
			short := strings.Join(parts[:min(deep, len(parts))], "/")
			open[short] = append(open[short], os...)
		}
		if len(open) <= foldersListed {
			break
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", cmp.Or(place, h.name), many(len(all), "class", "classes"))
	missing := false
	for _, folder := range slices.Sorted(maps.Keys(open)) {
		fmt.Fprintf(&b, "%s/  (%s)\n", folder, many(len(open[folder]), "class", "classes"))
		if collapsed {
			continue
		}
		files := map[string][]string{}
		for _, o := range open[folder] {
			missing = missing || !o.onMap
			file := path.Base(fileOf(o.site))
			files[file] = append(files[file], fmt.Sprintf("%s (%d)%s", o.name, len(o.functions), offMap(o)))
		}
		for _, file := range slices.Sorted(maps.Keys(files)) {
			fmt.Fprintf(&b, "  %s: %s\n", file, strings.Join(files[file], ", "))
		}
	}
	if collapsed {
		b.WriteString("Too long to open it all: ask for one of the folders.\n")
	}
	if missing {
		b.WriteString("* nothing that sets it in motion was found: it is not on the map\n")
	}
	return b.String(), nil
}

func lines(folders map[string][]owner) (n int) {
	for _, os := range folders {
		files := map[string]bool{}
		for _, o := range os {
			files[fileOf(o.site)] = true
		}
		n += 1 + len(files)
	}
	return n
}

func offMap(o owner) string { return map[bool]string{false: "*"}[o.onMap] }

func many(n int, one, several string) string {
	return fmt.Sprintf("%d %s", n, map[bool]string{true: one, false: several}[n == 1])
}

func find(all []owner, place string) ([]owner, error) {
	n := strings.Trim(plain(strings.ReplaceAll(place, `\`, "/")), "/")
	if n == "" || n == "." {
		return all, nil
	}
	var classes []owner
	within := map[string][]owner{}
	for _, o := range all {
		if plain(o.name) == n && !strings.HasSuffix(place, "/") {
			classes = append(classes, o)
		}
		for p := fileOf(o.site); p != "." && p != "/"; p = path.Dir(p) {
			if low := plain(p); low == n || strings.HasSuffix(low, "/"+n) {
				within[p] = append(within[p], o)
			}
		}
	}
	names := slices.Sorted(maps.Keys(within))
	for _, p := range names {
		if plain(p) == n {
			names = []string{p}
		}
	}
	switch {
	case len(classes) > 0:
		return classes, nil
	case len(names) == 1:
		return within[names[0]], nil
	case len(names) > 1:
		return nil, fmt.Errorf("«%s» can be several places: %s", place, firstOf(names, 8))
	}
	var similar []string
	for _, o := range all {
		if n != "" && strings.Contains(plain(o.name), n) {
			similar = append(similar, o.name)
		}
	}
	if len(similar) > 0 {
		return nil, fmt.Errorf("«%s» was not found. Similar: %s", place, firstOf(similar, 8))
	}
	return nil, fmt.Errorf("«%s» was not found: it can be a folder, a file, a class or a request", place)
}

func (h *Facts) Select(places ...string) (*Drawing, error) {
	if h.program == nil {
		return nil, fmt.Errorf("the calls of this code are not followed: there are no classes to draw")
	}
	var classes, starts []string
	all := h.inventory()
	for _, place := range places {
		if ids := h.request(place); len(ids) > 0 {
			starts = append(starts, ids...)
			classes = append(classes, h.reachedBy(ids)...)
			continue
		}
		found, err := find(all, place)
		if err != nil {
			return nil, err
		}
		here := []string{}
		for _, o := range found {
			if o.onMap {
				here = append(here, o.name)
			}
		}
		if len(here) == 0 {
			return nil, fmt.Errorf("«%s» is in the code (%s), but nothing that sets it in motion was found: it is not on the map", place, found[0].site)
		}
		related, _ := h.program.relations()
		slices.SortStableFunc(here, func(a, b string) int { return related[b] - related[a] })
		if len(places) == 1 && len(here) == 1 {
			here = append(here, h.around(here[0])...)
		}
		classes = append(classes, here...)
	}
	only := *h
	only.kept, only.fixed, only.only = nil, true, starts
	total := map[string]bool{}
	room := map[string]int{"screen": 3, "data": 5, "external": 2}
	for _, c := range classes {
		if total[c] || h.classID(c) == "" {
			continue
		}
		total[c] = true
		k := h.program.kinds[c]
		if left, limited := room[k]; limited && len(starts) > 0 {
			if left == 0 {
				continue
			}
			room[k]--
		}
		if len(only.kept) < insideShown {
			only.kept = append(only.kept, c)
		}
	}
	d := only.Sketch()
	d.Title, d.Note = firstOf(places, 3), ""
	if more := len(total) - len(only.kept); more > 0 {
		d.Note = many(more, "class", "classes") + " not drawn."
	}
	return d, nil
}

func (h *Facts) request(text string) (ids []string) {
	for _, id := range h.order {
		if t, is := h.program.startups[id]; is && t.Kind == "request" && strings.EqualFold(t.Text, text) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (h *Facts) around(class string) []string {
	times := map[string]int{}
	for _, f := range h.program.functions {
		for _, l := range f.CallsTo {
			for _, x := range [][2]*calls.Function{{f, l.To}, {l.To, f}} {
				if other := x[1].Owner; x[0].Owner == class && other != class && !l.SetsUp && h.classID(other) != "" {
					times[other]++
				}
			}
		}
	}
	return slices.SortedFunc(maps.Keys(times), func(a, b string) int { return cmp.Or(times[b]-times[a], cmp.Compare(a, b)) })
}
