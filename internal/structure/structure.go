package structure

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

type File struct{ Path, Text string }

type Structure struct {
	Style    string   `json:"style"`
	Layers   []Layer  `json:"layers"`
	Links    []Link   `json:"links"`
	Against  []Break  `json:"against"`
	Features []string `json:"features"`
	Files    int      `json:"files"`
	Placed   int      `json:"placed"`
}

type Layer struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Files   []string `json:"files"`
	Folders []string `json:"folders"`
}

type Link struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Times   int    `json:"times"`
	Site    string `json:"site"`
	Against bool   `json:"against"`
}

type Break struct {
	From string `json:"from"`
	To   string `json:"to"`
	Site string `json:"site"`
}

const (
	enough = 2
	clear  = 30
)

var isAdapter = regexp.MustCompile(`(?i)(^|/)adapters?/|\wAdapter\.\w+$`)

func Read(files []File) *Structure {
	if len(files) == 0 {
		return nil
	}
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	s := &Structure{Layers: []Layer{}, Links: []Link{}, Against: []Break{}, Features: []string{}, Files: len(files)}
	of, count := place(files)
	for _, l := range layers {
		x := Layer{ID: l.id, Name: l.name, Files: []string{}, Folders: []string{}}
		for _, f := range files {
			if of[f.Path] == l.id {
				x.Files = append(x.Files, f.Path)
				if d := path.Dir(f.Path); !slices.Contains(x.Folders, d) {
					x.Folders = append(x.Folders, d)
				}
			}
		}
		if len(x.Files) > 0 {
			s.Layers, s.Placed = append(s.Layers, x), s.Placed+len(x.Files)
		}
	}
	against := map[string][]string{}
	if i := slices.IndexFunc(styles, func(x style) bool {
		return !slices.ContainsFunc(x.needs, func(l string) bool { return count[l] < enough })
	}); i >= 0 && s.Placed*100 >= clear*len(files) {
		s.Style, against = styles[i].name, styles[i].against
	}
	s.connect(files, of, against)
	s.features(of)
	return s
}

func place(files []File) (of map[string]string, count map[string]int) {
	of, count = map[string]string{}, map[string]int{}
	for _, core := range []bool{false, true} {
		if core && count["port"] < enough && (count["usecase"] < enough || count["store"] < enough) {
			break
		}
		clear := map[string]int{}
		for _, f := range files {
			l := layerOf(f.Path, core)
			if ext := path.Ext(f.Path); l == "entry" && (ext == ".tsx" || ext == ".jsx") {
				l = "view"
			}
			of[f.Path] = l
			clear[l]++
			if isAdapter.MatchString(f.Path) {
				clear["adapters"]++
			}
		}
		count = clear
	}
	return of, count
}

func (s *Structure) connect(files []File, of map[string]string, against map[string][]string) {
	x := newIndex(files)
	for _, f := range files {
		e := imported[path.Ext(f.Path)]
		if e == nil {
			continue
		}
		for _, m := range e.FindAllStringSubmatchIndex(f.Text, -1) {
			name, site := f.Text[m[2]:m[3]], fmt.Sprint(f.Path, ":", 1+strings.Count(f.Text[:m[2]], "\n"))
			to := x.find(f, name)
			if to == "" {
				continue
			}
			a, b := of[f.Path], of[to]
			if a == "" || b == "" || a == b {
				continue
			}
			wrong := slices.Contains(against[a], b)
			if wrong {
				s.Against = append(s.Against, Break{f.Path, to, site})
			}
			i := slices.IndexFunc(s.Links, func(l Link) bool { return l.From == a && l.To == b })
			if i < 0 {
				i = len(s.Links)
				s.Links = append(s.Links, Link{From: a, To: b, Site: site, Against: wrong})
			}
			s.Links[i].Times++
		}
	}
}

func (s *Structure) features(of map[string]string) {
	found := map[string]map[string]map[string]bool{}
	for f, l := range of {
		parts := strings.Split(f, "/")
		for i := 1; i < len(parts)-1 && l != ""; i++ {
			if layerOf(parts[i]+"/x", false) == "" {
				continue
			}
			above, name := strings.Join(parts[:i-1], "/"), parts[i-1]
			if found[above] == nil {
				found[above] = map[string]map[string]bool{}
			}
			if found[above][name] == nil {
				found[above][name] = map[string]bool{}
			}
			found[above][name][l] = true
			break
		}
	}
	for _, in := range found {
		var names []string
		for name, ls := range in {
			if len(ls) >= 2 {
				names = append(names, name)
			}
		}
		if len(names) >= 3 && len(names) > len(s.Features) {
			slices.Sort(names)
			s.Features = names
		}
	}
}
